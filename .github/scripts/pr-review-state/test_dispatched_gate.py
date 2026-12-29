import json
import subprocess
import sys
import unittest
from unittest.mock import patch

import dispatched_gate
import greptile_feedback as feedback


class DispatchTests(unittest.TestCase):
    def setUp(self):
        self.head = "b" * 40
        self.run = dict(id=5, head_sha=self.head, event="workflow_dispatch",
                        path=".github/workflows/greptile-policy-gate.yml",
                        status="completed", conclusion="success")
        self.job = dict(id=6, name="Greptile policy gate", conclusion="success")
        self.log = f"2026-12-15T20:00:00Z Evaluating PR #22 at {self.head}\n"
        self.blobs = ["same", "same"]

    def fetch(self, path):
        if "/runs?" in path:
            return json.dumps({"workflow_runs": [self.run]})
        if "/contents/" in path:
            return json.dumps({"sha": self.blobs.pop()})
        if path.endswith("/jobs"):
            return json.dumps({"jobs": [self.job]})
        if path.endswith("/logs"):
            return self.log
        self.fail(path)

    def verified(self):
        with patch.object(dispatched_gate, "fetch", self.fetch):
            return dispatched_gate.verified_dispatch("owner/repo", 22, self.head, "a" * 40)

    def test_matches_job_for_current_pr(self):
        self.assertEqual(self.verified(), 5)

    def test_wrong_pr_or_sha_in_job_output(self):
        self.log = self.log.replace("#22", "#221")
        self.assertIsNone(self.verified())
        self.blobs = ["same", "same"]
        self.log = self.log.replace("#221", "#22").replace(self.head, "c" * 40)
        self.assertIsNone(self.verified())

    def test_modified_workflow(self):
        self.blobs = ["base", "modified"]
        self.assertIsNone(self.verified())

    def test_failed_job(self):
        self.job["conclusion"] = "failure"
        self.assertIsNone(self.verified())

    def test_stale_failed_or_pending_run(self):
        for field, value in [("head_sha", "older"), ("conclusion", "failure"), ("status", "queued")]:
            with self.subTest(field=field), patch.dict(self.run, {field: value}):
                self.assertIsNone(self.verified())

    def test_missing_run_or_wrong_workflow(self):
        with patch.object(dispatched_gate, "fetch", return_value='{"workflow_runs": []}'):
            self.assertIsNone(dispatched_gate.verified_dispatch("owner/repo", 22, self.head, "a" * 40))
        self.run["path"] = ".github/workflows/other.yml"
        self.assertIsNone(self.verified())


class ReadinessTests(unittest.TestCase):
    def check(self, gate, dispatch):
        head = "b" * 40
        pr = {
            "url": "https://github.com/owner/repo/pull/22",
            "headRefOid": head,
            "baseRefOid": "a" * 40,
            "reviewThreads": {"nodes": []},
            "comments": {"nodes": [{
                "author": {"login": "greptile-apps"},
                "body": f'Last reviewed commit: ["change"](https://github.com/owner/repo/commit/{head})',
            }]},
        }
        checks = [{"name": "Greptile Review", "bucket": "pass"}]
        if gate:
            checks.append({"name": "Greptile policy gate", "bucket": gate})
        with patch.object(sys, "argv", ["helper", "22", "--repo", "owner/repo"]), \
                patch.object(feedback, "fetch_pr", return_value=pr), \
                patch.object(feedback, "fetch_checks", return_value=checks), \
                patch.object(dispatched_gate, "verified_dispatch", side_effect=[dispatch]) as verify, \
                patch("builtins.print"):
            result = feedback.main()
            self.assertEqual(verify.call_count, int(gate is None))
            return result

    def test_visible_checks_are_authoritative(self):
        self.assertEqual(self.check("pass", None), 0)
        for gate in ("fail", "pending", "cancel", "skipping"):
            self.assertEqual(self.check(gate, 5), 1)

    def test_missing_gate_requires_verified_run(self):
        self.assertEqual(self.check(None, 5), 0)
        self.assertEqual(self.check(None, None), 1)
        self.assertEqual(self.check(None, subprocess.CalledProcessError(1, "gh")), 1)
