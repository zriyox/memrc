import json
import os
from pathlib import Path
import subprocess
import sys
import unittest

from trial import Trial


class CandidateTest(unittest.TestCase):
    def setUp(self):
        self.binary = Path(os.environ["G1_BINARY"])
        self.skill = Path(os.environ["G1_SKILL"])
        self.old_binary = Path(os.environ["G0_BINARY"])
        self.old_skill = Path(os.environ["G0_W1"])

    def test_candidate_is_distinct_from_both_baselines(self):
        result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("trial.py"),
                                 self.binary, self.skill, "g1"], capture_output=True, text=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["arm"], "g1")
        self.assertEqual(report["uses"], [0, 0, 1])
        self.assertEqual(report["reminders"], {"1": False, "26": True})
        self.assertEqual(report["agent_turns"], 0)

    def test_mixed_inputs_fail_before_installation(self):
        for binary, skill, arm, error in (
            (self.old_binary, self.skill, "g1", "g1_binary"),
            (self.binary, self.old_skill, "g1", "g1"),
            (self.binary, self.old_skill, "w0", "binary"),
            (self.old_binary, self.skill, "w1", "w1"),
        ):
            with self.subTest(arm=arm, error=error), self.assertRaisesRegex(ValueError, f"^{error}$"):
                Trial(binary, skill, arm)

    def test_installed_files_are_checked_again_before_use(self):
        with Trial(self.binary, self.skill, "g1") as trial:
            installed = trial.root / "codex/skills/memrc/SKILL.md"
            installed.write_bytes(self.old_skill.read_bytes())
            with self.assertRaisesRegex(ValueError, "^g1$"):
                trial.check_install()
            installed.write_bytes(self.skill.read_bytes())
            trial.installed.write_bytes(self.old_binary.read_bytes())
            with self.assertRaisesRegex(ValueError, "^g1_binary$"):
                trial.check_install()
