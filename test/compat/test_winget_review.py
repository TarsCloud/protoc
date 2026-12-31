"""Run with no credentials. All GitHub and WinGet operations are simulated."""
from datetime import datetime, timedelta, timezone
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/release"))
import winget_review as tracker
import winget_sync


class ForkSyncTests(unittest.TestCase):
    def test_workflow_scope(self):
        for header, expected in [
            ("X-OAuth-Scopes: public_repo, workflow", "has workflow"),
            ("x-oauth-scopes: public_repo", "lacks workflow"),
            ("", "did not report"),
        ]:
            with self.subTest(header=header), patch("subprocess.check_output", return_value=header), \
                    patch("builtins.print") as message:
                winget_sync.check_workflow_scope()
                self.assertIn(expected, message.call_args.args[0])

    def test_current(self):
        with patch.object(winget_sync, "head", return_value="same"), patch("subprocess.run") as update:
            winget_sync.sync()
            update.assert_not_called()

    def test_fast_forward_and_recheck(self):
        with patch.object(winget_sync, "head", side_effect=["new", "old", "new", "new"]), \
                patch("subprocess.run") as update, patch("time.sleep"):
            winget_sync.sync()
            update.assert_called_once()
            args = update.call_args.args[0]
            self.assertIn("repos/ruanshudong/winget-pkgs/git/refs/heads/master", args)
            self.assertIn("sha=new", args)
            self.assertIn("force=false", args)
            self.assertTrue(update.call_args.kwargs["check"])

    def test_rejected_update_stops_submission(self):
        with patch.object(winget_sync, "head", side_effect=["new", "old"]), \
                patch("subprocess.run", side_effect=subprocess.CalledProcessError(1, "gh")) as update:
            with self.assertRaises(subprocess.CalledProcessError):
                winget_sync.sync()
            update.assert_called_once()


class ReviewTests(unittest.TestCase):
    def setUp(self):
        self.deps = []
        self.states = {}
        self.issues = []
        self.pr = {"merged_at": None, "state": "open", "labels": []}
        self.version = "2.0.0"
        self.files = [{"filename": "manifests/t/TarsCloud/Tarsc/2.0.0/TarsCloud.Tarsc.installer.yaml",
                       "status": "added"}]
        self.calls = []
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.output = Path(tmp.name) / "out"
        for mock in (patch.object(tracker, "api", self.api), patch.object(tracker, "summary"),
                     patch.dict(os.environ, {"GITHUB_OUTPUT": str(self.output)})):
            mock.start()
            self.addCleanup(mock.stop)
        local = patch.object(subprocess, "run")
        self.command = local.start()
        self.addCleanup(local.stop)

    def api(self, path, **body):
        self.calls.append((path, body))
        base = path.split("?")[0]
        if base == f"repos/{tracker.UPSTREAM}/commits/{'a' * 40}/check-runs":
            self.assertTrue(path.endswith("?check_name=license%2Fcla"))
            return {"check_runs": self.runs}
        if base == tracker.PULLS + "/123/files":
            return self.files
        if base == tracker.PULLS + "/123":
            return self.pr
        if base == tracker.REPO + "/deployments":
            if body:
                self.assertEqual(body["required_contexts"], [])
                self.assertFalse(body["auto_merge"])
                self.deps.append(dict(body, id=1, creator={"login": tracker.BOT}))
                return self.deps[-1]
            return self.deps
        if base == tracker.REPO + "/deployments/1/statuses":
            if body:
                self.assertFalse(body["auto_inactive"])
                self.states = body
                return body
            return [self.states] if self.states else []
        if base == tracker.REPO + "/issues":
            if body:
                self.issues.append(dict(body, state="open", user={"login": tracker.BOT},
                                        number=88, html_url="https://example.org/88"))
                return self.issues[-1]
            return self.issues
        if base == tracker.REPO + "/issues/88":
            self.assertEqual(body.pop("_method"), "PATCH")
            self.issues[-1].update(body)
            return self.issues[-1]
        raise AssertionError((path, body))

    def start(self):
        tracker.register(123, self.version)
        self.assertEqual(self.states["log_url"], tracker.url(123))

    def labels(self, *values):
        self.pr["labels"] = [{"name": x} for x in values]

    def merged(self, hours):
        self.pr.update(state="closed", merged_at=(datetime.now(timezone.utc) -
                       timedelta(hours=hours)).isoformat())
        tracker.poll()

    def test_cla_check_without_label(self):
        self.start()
        self.pr["head"] = {"sha": "a" * 40}
        self.runs = [{"app": {"slug": "microsoft-github-policy-service"}, "conclusion": None,
                    "output": {"title": "Contributor License Agreement is not agreed yet."}}]
        tracker.poll()
        self.assertEqual(self.states["state"], "error")
        self.assertIn("Needs-CLA", self.issues[0]["body"])
        self.runs[0]["conclusion"] = "success"
        tracker.poll()
        self.assertEqual(self.states["state"], "pending")

    def test_stale_label_and_review_transitions(self):
        self.start()
        self.pr["head"] = {"sha": "a" * 40}
        self.labels("Needs-CLA")
        self.runs = [{"app": {"slug": "microsoft-github-policy-service"}, "conclusion": "success"}]
        tracker.poll()
        self.assertFalse(self.issues)
        self.assertEqual(self.states["state"], "pending")
        self.assertIn("awaiting label removal", self.states["description"])
        self.labels("Needs-CLA", "Azure-Pipeline-Passed", "Validation-Executable-Error")
        tracker.poll()
        self.assertEqual(self.states["state"], "error")
        self.assertIn("tarsc.exe", self.issues[0]["body"])
        self.assertIn("CLA 已通过", self.issues[0]["body"])
        self.labels("Needs-CLA")
        tracker.poll()
        self.assertIn("等待审核", self.issues[0]["title"])
        self.assertNotIn("tarsc.exe", self.issues[0]["body"])
        self.assertIn("无需重复签署", self.issues[0]["body"])
        self.calls.clear()
        tracker.poll()
        self.assertFalse(any(data for _, data in self.calls))
        self.labels("Validation-Completed")
        tracker.poll()
        self.assertIn("等待微软人工审核", self.issues[0]["body"])
        self.assertNotIn("Needs-CLA", self.issues[0]["body"])
        self.labels("Validation-Completed", "Moderator-Approved")
        tracker.poll()
        self.assertIn("等待合并", self.issues[0]["body"])
        self.labels("Needs-Author-Feedback")
        tracker.poll()
        self.assertIn("需要处理", self.issues[0]["title"])
        self.assertEqual(len(self.issues), 1)

    def test_unconfirmed_label_and_latest_trusted_check(self):
        self.start()
        self.pr["head"] = {"sha": "a" * 40}
        self.labels("Needs-CLA")
        self.runs = [{"app": {"slug": "other"}, "id": 10, "conclusion": "success"}]
        tracker.poll()
        self.assertEqual(self.states["description"], "Awaiting CLA check")
        self.assertFalse(self.issues)
        app = {"slug": "microsoft-github-policy-service"}
        self.runs.extend([{"id": 2, "app": app, "conclusion": None,
                           "output": {"title": "Contributor License Agreement is not agreed yet."}},
                          {"id": 1, "app": app, "conclusion": "success"}])
        tracker.poll()
        self.assertEqual(self.states["state"], "error")
        self.assertIn("完成贡献者协议", self.issues[0]["body"])
        self.runs.append({"id": 3, "app": app, "conclusion": "success"})
        tracker.poll()
        self.assertEqual(self.states["state"], "pending")
        self.assertNotIn("完成贡献者协议", self.issues[0]["body"])

    def test_idle(self):
        tracker.poll()
        self.assertEqual(self.output.read_text(), "catalog=false\n")
        self.assertEqual(len(self.calls), 1)
        self.command.assert_not_called()

    def test_register_is_idempotent(self):
        self.start()
        self.start()
        self.assertEqual(len(self.deps), 1)
        self.assertEqual(self.deps[0]["ref"], "v2.0.0")
        self.assertEqual(self.deps[0]["payload"], {"pr": 123, "version": "2.0.0"})

    def test_unrelated_or_wrong_version(self):
        with self.assertRaises(ValueError):
            tracker.register(123, "2.0.1")
        self.files[0]["filename"] = "manifests/o/other/project.yaml"
        with self.assertRaises(ValueError):
            tracker.register(123)
        self.assertFalse(self.deps)

    def test_manual_review_is_not_a_failure(self):
        self.start()
        for name in ["Needs-Attention", "Needs-Manual-Review", "Validation-Completed",
                     "Azure-Pipeline-Passed", "Waived-Validation-Error"]:
            self.labels(name)
            tracker.poll()
        self.assertEqual(self.states["state"], "pending")
        self.assertFalse(self.issues)
        self.command.assert_not_called()

    def test_update_same_issue_then_close_only_after_verified(self):
        self.start()
        self.labels("Error-Hash-Mismatch", "Needs-Author-Feedback")
        tracker.poll()
        self.assertIn("SHA-256", self.issues[0]["body"])
        self.assertIn("10 天", self.issues[0]["body"])
        self.calls.clear()
        tracker.poll()
        self.assertFalse(any(data for _, data in self.calls))
        self.labels("Blocking-Issue", "Needs-CLA")
        tracker.poll()
        self.assertIn("Needs-CLA", self.issues[0]["body"])
        self.assertEqual(len(self.issues), 1)
        self.merged(1)
        self.assertIn("catalog=true", self.output.read_text())
        self.assertEqual(self.states["state"], "in_progress")
        self.command.return_value.returncode = 1
        tracker.poll(catalog=True)
        self.assertEqual(self.issues[0]["state"], "open")
        self.command.return_value.returncode = 0
        tracker.poll(catalog=True)
        self.assertEqual(self.command.call_args.args[0][2:9],
                         ["--id", "TarsCloud.Tarsc", "--exact", "--version", "2.0.0", "--source", "winget"])
        self.assertEqual(self.issues[0]["state"], "closed")
        self.assertEqual(self.states["state"], "success")
        self.calls.clear()
        tracker.poll()
        self.assertFalse(any(path.startswith(tracker.PULLS) for path, _ in self.calls))
        self.assertEqual(self.command.call_count, 2)

    def test_catalog_grace_period(self):
        self.start()
        self.command.return_value.returncode = 1
        self.merged(2)
        tracker.poll(catalog=True)
        self.assertFalse(self.issues)
        self.merged(25)
        tracker.poll(catalog=True)
        tracker.poll(catalog=True)
        self.assertEqual(len(self.issues), 1)
        self.assertIn("24 小时", self.issues[0]["body"])
        self.assertEqual(self.states["state"], "in_progress")

    def test_closed_without_merge_and_manual_resume(self):
        self.start()
        self.pr["state"] = "closed"
        tracker.poll()
        self.assertEqual(self.states["state"], "inactive")
        self.assertIn("关闭", self.issues[0]["body"])
        self.pr["state"] = "open"
        tracker.register(123)
        tracker.poll()
        self.assertEqual(self.states["state"], "pending")

    def test_failure_does_not_modify_non_bot_issues(self):
        self.issues.append({"number": 1, "user": {"login": "stranger"},
                            "body": "<!-- winget-review:tarsc:2.0.0 -->"})
        tracker.issue(self.version, "submission error")
        self.assertEqual(len(self.issues), 2)
        self.assertEqual(self.issues[1]["number"], 88)

    @patch.dict(os.environ, {"GITHUB_RUN_ID": "42"})
    def test_missing_link_and_failed_registration(self):
        tracker.submitted("2.0.1", None)
        self.assertIn("actions/runs/42", self.issues[0]["body"])
        with self.assertRaises(ValueError):
            tracker.submitted("2.0.1", 123)
        self.assertEqual(len(self.issues), 1)
        self.assertIn(tracker.url(123), self.issues[0]["body"])
        self.assertFalse(self.deps)

    def test_api_error_is_retried_without_false_rejection(self):
        self.start()
        original = self.api
        def fail(path, **body):
            if path.startswith(tracker.PULLS):
                raise RuntimeError("503")
            return original(path, **body)
        with patch.object(tracker, "api", fail):
            with self.assertRaisesRegex(RuntimeError, "503"):
                tracker.poll()
        self.assertFalse(self.issues)
        self.assertEqual(self.states["state"], "pending")
        tracker.poll()


if __name__ == "__main__":
    unittest.main()
