import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().with_name("baseline.py")


class BaselineTest(unittest.TestCase):
    def setUp(self):
        self.inputs = [Path(os.environ[name]) for name in
                       ("G0_BINARY", "G0_LOCOMO", "G0_TOKENIZER", "G0_W1")]
        root = tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve())
        self.addCleanup(root.cleanup)
        self.root = Path(root.name)

    def verify(self, inputs, valid):
        result = subprocess.run([sys.executable, "-I", "-B", SCRIPT, *inputs],
                                env={"PATH": os.environ["PATH"], "HOME": str(self.root)},
                                cwd=self.root, text=True, capture_output=True)
        self.assertEqual(result.returncode, 0 if valid else 1, result.stderr)
        return json.loads(result.stdout)

    def test_pinned_experiment(self):
        report = self.verify(self.inputs, True)
        self.assertEqual(report["samples"], {"conversations": 10, "ordinary": 1540, "abstention": 446})
        self.assertNotEqual(report["sha256"]["w0"], report["sha256"]["w1"])
        self.assertEqual(report["tokenizer"]["probe_tokens"], 15)
        self.assertEqual(report["prompts"]["reader"], report["prompts"]["blank"])
        self.assertEqual(len(set(report["prompts"].values())), 5)
        self.assertNotIn("JSONB", json.dumps(report))

    def test_identifies_each_changed_input(self):
        changed = self.root / "changed"
        for index, path in enumerate(self.inputs):
            with self.subTest(index=index):
                inputs = self.inputs.copy()
                changed.write_bytes(path.read_bytes() + b"\n")
                inputs[index] = changed
                error = self.verify(inputs, False)
                self.assertEqual(error["error"], "baseline_mismatch")
                self.assertEqual(error["detail"], ["binary", "locomo", "tokenizer", "w1"][index])
