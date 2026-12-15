import json
import os
from pathlib import Path
import subprocess
import sys
import unittest


class BlindProbeTest(unittest.TestCase):
    def test_input_with_quotes_and_line_breaks(self):
        from probe import rejection
        from trial import Trial
        marker = '"Orchid"\npath\\fixture'
        with Trial(Path(os.environ["G0_BINARY"]), Path(os.environ["G0_W1"]), "w0") as trial:
            result = rejection(trial, prompt=marker, markers={"quoted": marker})
            self.assertTrue(result["observed"]["quoted"])

    def test_cross_session_visibility_and_negative_control(self):
        for arm in ("w0", "w1"):
            with self.subTest(arm=arm):
                result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("blind_probe.py"),
                                         os.environ["G0_BINARY"], os.environ["G0_W1"], arm],
                                        text=True, capture_output=True, timeout=90)
                self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
                report = json.loads(result.stdout)
                self.assertEqual(report["arm"], arm)
                self.assertNotEqual(report["writer_thread"], report["reader_thread"])
                self.assertEqual(report["requests"], 2)
                self.assertEqual(report["upstream_requests"], 0)
                self.assertTrue(report["writer_marker_seen"])
                self.assertTrue(report["reader_title_seen"])
                self.assertFalse(report["reader_marker_seen"])
                self.assertEqual(report["scored_turns"], 0)

    def test_contaminated_input_fails_without_echoing_the_marker(self):
        from blind_probe import check_reader
        with self.assertRaisesRegex(ValueError, "contamination"):
            check_reader({"title": True, "private": True})
        with self.assertRaisesRegex(ValueError, "missing"):
            check_reader({"title": False, "private": False})
        with self.assertRaises((KeyError, ValueError)):
            check_reader({"title": True})
