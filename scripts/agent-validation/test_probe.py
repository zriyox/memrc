import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class ProbeTest(unittest.TestCase):
    def test_status_alone_is_not_failure_evidence(self):
        from probe import failure_events
        message = "unexpected status 403 Forbidden: denied"
        events = [{"type": "thread.started", "thread_id": "test"},
                  {"type": "turn.started"}, {"type": "error", "message": message},
                  {"type": "turn.failed", "error": {"message": message}}]
        self.assertEqual(failure_events(events)[-1], "turn.failed")
        for index in range(len(events)):
            with self.subTest(index=index), self.assertRaises(ValueError):
                failure_events(events[:index] + events[index + 1:])
        events[-1]["error"]["message"] = "unrelated failure"
        with self.assertRaises(ValueError):
            failure_events(events)

    def test_offline_provider_rejection_is_not_a_success(self):
        from budget import Batch
        script = Path(__file__).resolve().with_name("probe.py")
        for arm in ("w0", "w1"):
            with self.subTest(arm=arm):
                result = subprocess.run([sys.executable, "-B", "-I", script, os.environ["G0_BINARY"],
                                         os.environ["G0_W1"], arm], capture_output=True, text=True,
                                        timeout=45)
                self.assertEqual(result.returncode, 1, result.stderr)
                report = json.loads(result.stdout)
                self.assertEqual(report["error"], "provider_rejected")
                self.assertEqual(report["requests"], 1)
                self.assertEqual(report["upstream_requests"], 0)
                self.assertEqual(report["agent_exit"], 1)
                self.assertTrue(report["startup_in_request"])
                self.assertEqual(report["events"][-1], "turn.failed")
                self.assertNotIn("turn.completed", report["events"])
                self.assertNotIn("total_tokens", report)
                self.assertFalse(report["usage_present"])
                self.assertFalse(report["database_changed"])
                self.assertGreater(report["body_bytes"], 0)
                with tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve()) as folder:
                    batch = Batch(Path(folder) / "offline.jsonl", tokens=2, requests=1)
                    with self.assertRaisesRegex(ValueError, "missing request limits"):
                        batch.reserve(1, report["request_output_cap"])
                    self.assertEqual(batch.count, 0)
