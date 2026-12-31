import json
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/release"))
import winget_admin as admin


class AdminTests(unittest.TestCase):
    def setUp(self):
        self.pr = dict(state="open", draft=False, labels=[{"name": admin.ERROR}],
                       user={"login": "ruanshudong"}, changed_files=3,
                       head={"sha": "abc", "repo": {"full_name": "ruanshudong/winget-pkgs"}})
        self.jobs = [dict(id=i, name=f"verify-winget / install (windows-test, {arch})",
                          conclusion="success") for i, arch in enumerate(("x64", "arm64"))]

    def test_only_open_errors(self):
        self.assertTrue(admin.eligible(self.pr))
        for changes in [dict(state="closed"), dict(draft=True), dict(user={"login": "other"}),
                        dict(labels=[{"name": "Needs-CLA"}]), dict(changed_files=4),
                        dict(labels=self.pr["labels"] + [{"name": "Validation-Completed"}])]:
            self.assertFalse(admin.eligible(dict(self.pr, **changes)))

    def test_registered_versions(self):
        with patch.object(admin, "records", return_value=[(1, "1.1.5", 1), (2, "1.1.6", 2),
                                                          (3, "1.1.10", 3), (4, "2.0.0", 4)]), \
                patch.object(admin, "last_status", return_value={}), \
                patch.object(admin, "api", return_value=self.pr), \
                patch.object(admin, "version_from_pr", side_effect=["1.1.6", "1.1.10", "1.1.6"]), \
                patch.object(admin, "handled", return_value=False):
            self.assertEqual(list(admin.candidates()), [("1.1.6", 2, "abc"), ("1.1.10", 3, "abc")])

    def test_requires_both_platforms(self):
        self.jobs[1]["conclusion"] = "failure"
        with patch.object(admin, "api", side_effect=[
                {"workflow_runs": [{"path": ".github/workflows/channels.yml", "id": 1}]},
                {"jobs": self.jobs}]), self.assertRaises(RuntimeError):
            admin.evidence("1.1.6")

    def test_recheck_and_deduplicate(self):
        comments = []
        with patch.object(admin, "api", return_value=self.pr), \
                patch.object(admin, "pages", return_value=comments), \
                patch.object(admin, "evidence", return_value={"x64": "x", "arm64": "y"}), \
                patch.dict("os.environ", WINGET_TOKEN="mock"), patch.object(admin, "summary"), \
                patch("subprocess.check_output", return_value='{"html_url":"mock"}') as post:
            admin.request("1.1.6", 522691, "changed")
            post.assert_not_called()
            admin.request("1.1.6", 522691, "abc")
            body = json.loads(post.call_args.kwargs["input"])["body"]
            for value in ["@denelon", admin.REFERENCE, "tarsc.exe --version", admin.MARKER]:
                self.assertIn(value, body)
            for text in [body, "@wingetbot installationmetadata exe add tarsc.exe --version"]:
                comments[:] = [dict(body=text, user={"login": "denelon"})]
                admin.request("1.1.6", 522691, "abc")
            post.assert_called_once()
