"""Offline regression tests for repository-only WinGet notifications."""
from datetime import timedelta
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/release"))
import winget_watch as watch


class WatchTests(unittest.TestCase):
    def setUp(self):
        self.start = watch.timestamp("2026-12-18T11:20:06+08:00")
        self.due = self.start + timedelta(hours=24)
        self.rows = [dict(number=n, version=f"1.1.{n}", since=self.start, state="open",
                          draft=False, human=[], labels={"Needs-CLA"}, checks={"license/cla": "success"})
                     for n in (1, 2)]

    def test_boundary(self):
        self.assertFalse(watch.pending(self.rows, self.start, self.due - timedelta(seconds=1)))
        self.assertEqual(watch.pending(self.rows, self.start, self.due), [1, 2])

    def test_reply_across_prs(self):
        self.rows[0]["human"].append({"body": "Checking #2 as well"})
        self.assertFalse(watch.pending(self.rows, self.start, self.due))
        self.rows[0]["human"][0]["body"] = "Checking #20"
        self.assertEqual(watch.pending(self.rows, self.start, self.due), [2])

    def test_resolved(self):
        self.rows[0]["state"] = "merged"
        self.rows[1]["labels"].add("Moderator-Approved")
        self.assertFalse(watch.pending(self.rows, self.start, self.due))

    def test_bot_pagination_and_review(self):
        anchor = dict(id=10, user=dict(login="owner", type="User"), created_at=self.start.isoformat())
        bot = dict(id=11, user=dict(login="a[bot]", type="Bot"), created_at=self.due.isoformat())
        review = dict(user=dict(login="moderator", type="User"), submitted_at=self.due.isoformat())
        pr = dict(user=dict(login="owner"), head=dict(sha="a"*40), labels=[], merged_at=None,
                  state="open", draft=False)
        run = dict(id=1, app=dict(slug="wingetvalidator-prod"), name="08. Installation Validation",
                   conclusion="neutral")
        with patch.object(watch, "version_from_pr", return_value="1.1.1"), \
             patch.object(watch, "pages", side_effect=[[anchor, bot], [], [review]]), \
             patch.object(watch, "api", side_effect=[pr, {"check_runs": [dict(id=0)]*100}, {"check_runs": [run]}]):
            row = watch.read_pr(dict(pr=1, version="1.1.1", comment=10), "owner")
        self.assertEqual(row["human"], [review])
        self.assertIn("neutral", row["checks"].values())

    def test_local_only_and_idempotent(self):
        config = dict(owner="owner", start=self.start.isoformat(), targets=[dict(pr=i) for i in (1, 2)])
        issues, comments = [], []
        base = watch.REPO + "/issues"

        def write(path, **data):
            if path == base:
                issues.append(dict(data, number=8, user=dict(login=watch.BOT), state="open", html_url="local"))
                return issues[0]
            if path == base + "/8/comments":
                comments.append(dict(data, user=dict(login=watch.BOT)))
                return comments[-1]
            self.assertEqual(path, base + "/8")
            issues[0].update(data)

        with patch.object(watch, "api", write), patch.object(watch, "summary"), \
             patch.object(watch, "pages", lambda path, **kw: issues if path == base else comments), \
             patch.object(watch, "read_pr", lambda t, owner: self.rows[t["pr"]-1]), \
             patch.object(watch, "timestamp", return_value=self.start), patch.object(watch, "datetime") as clock:
            clock.now.return_value = self.start
            watch.watch(config)
            watch.watch(config)
            self.assertFalse(comments)
            clock.now.return_value = self.due
            watch.watch(config)
            watch.watch(config)
            self.assertEqual(len(comments), 1)
            self.assertIn("@owner", comments[0]["body"])
            self.assertIn("24 小时", comments[0]["body"])
            self.rows[0]["state"] = "merged"
            self.rows[1]["state"] = "closed"
            watch.watch(config)
            watch.watch(config)
            self.assertEqual(len(comments), 2)
            self.assertEqual(issues[0]["state"], "closed")


if __name__ == "__main__":
    unittest.main()
