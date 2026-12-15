import json
from pathlib import Path
import subprocess
import sys
import unittest


class G1Test(unittest.TestCase):
    def test_missing_skipped_duplicate_and_failed_tests_cannot_pass(self):
        from g1 import verify
        expected = {"example/memory": ["TestStore"]}
        case = dict(Action="pass", Package="example/memory", Test="TestStore")
        package = dict(Action="pass", Package="example/memory")
        start = [dict(package, Action="start"), dict(case, Action="run")]
        self.assertEqual(verify(start + [case, package], expected), ["example/memory.TestStore"])
        with self.assertRaises(ValueError):
            verify([case, package], expected)
        for records in ([package], [case], [case, case, package], [dict(case, Action="skip"), package],
                        [dict(case, Package="example/other"), package], [case, dict(package, Action="fail")],
                        [dict(case, Test="TestStore/update", Action="skip"), case, package]):
            with self.subTest(records=records), self.assertRaises(ValueError):
                verify(start + records, expected)

    def test_empty_results_exit_nonzero(self):
        result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("g1.py"), "--verify"],
                                text=True, input="", capture_output=True)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertEqual(json.loads(result.stdout)["error"], "incomplete_offline_suite")
