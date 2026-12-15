import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().with_name("trial.py")


class TrialTest(unittest.TestCase):
    def test_both_skills_in_fresh_stores(self):
        for arm in ("w0", "w1"):
            with self.subTest(arm=arm):
                result = subprocess.run([sys.executable, "-I", "-B", SCRIPT, os.environ["G0_BINARY"],
                                         os.environ["G0_W1"], arm], text=True, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
                report = json.loads(result.stdout)
                self.assertEqual(report["arm"], arm)
                self.assertNotEqual(report["writer"], report["reader"])
                self.assertEqual(report["rows"], [0, 1, 1])
                self.assertEqual(report["uses"], [0, 0, 1])
                self.assertEqual(report["hooks"], ["SessionStart", "UserPromptSubmit"])
                self.assertEqual(report["reminders"], {"1": False, "26": True})
                self.assertEqual(report["agent_turns"], 0)

    def test_bad_inputs_are_not_run(self):
        with tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve()) as home:
            marker = Path(home) / "ran"
            altered = Path(home) / "binary"
            altered.write_text(f"#!/bin/sh\ntouch {marker}\n")
            altered.chmod(0o700)
            for binary, skill, arm, failure in [(altered, os.environ["G0_W1"], "w0", "binary"),
                                               (os.environ["G0_BINARY"], altered, "w1", "w1"),
                                               (os.environ["G0_BINARY"], os.environ["G0_W1"], "../w1", "arm")]:
                result = subprocess.run([sys.executable, "-I", "-B", SCRIPT, binary, skill, arm],
                                        text=True, capture_output=True)
                self.assertEqual(result.returncode, 1, result.stderr)
                report = json.loads(result.stdout)
                self.assertEqual(report["error"], "preflight_failed")
                self.assertEqual(report["detail"], failure)
                self.assertFalse(marker.exists())
