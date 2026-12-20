import json
import unittest

from docs_revision import resolve, SDK_REVISIONS, SCHEDULED_RELEASE


class HandbookRevisionTest(unittest.TestCase):
    def test_schedule_ignores_external_refs(self):
        env = dict(GITHUB_EVENT_NAME="schedule", DOCS_REF="master", MANUAL_REF="topic")
        self.assertEqual(resolve(env), SDK_REVISIONS[SCHEDULED_RELEASE])
        self.assertRegex(resolve(env), r"^[0-9a-f]{40}$")

    def test_tag_must_match_reviewed_mapping(self):
        for tag, sha in SDK_REVISIONS.items():
            env = dict(GITHUB_EVENT_NAME="push", GITHUB_REF_NAME=tag)
            self.assertEqual(resolve(dict(env, RELEASE_REFS=json.dumps({tag: sha}))), sha)
            for refs in ({}, {tag: "master"}, {tag: "0" * 40}):
                with self.assertRaises(ValueError):
                    resolve(dict(env, RELEASE_REFS=json.dumps(refs)))
        with self.assertRaises(ValueError):
            resolve(dict(env, GITHUB_REF_NAME="v9", RELEASE_REFS=json.dumps({"v9": sha})))

    def test_hosted_events(self):
        self.assertEqual(resolve(dict(GITHUB_EVENT_NAME="workflow_dispatch",
                                      MANUAL_REF="topic", DOCS_REF="")), "topic")
        self.assertEqual(resolve(dict(GITHUB_EVENT_NAME="pull_request",
                                      MANUAL_REF="", DOCS_REF="")), "master")
        with self.assertRaises(ValueError):
            resolve(dict(GITHUB_EVENT_NAME="repository_dispatch", DISPATCH_SHA="topic"))


if __name__ == "__main__":
    unittest.main()
