from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from budget import Batch


SCRIPT = Path(__file__).with_name("budget.py")
USAGE = dict(input_tokens=11000, cached_input_tokens=8000, cache_write_input_tokens=0,
             output_tokens=100, reasoning_output_tokens=20)


class BudgetTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve())
        self.addCleanup(folder.cleanup)
        self.ledger = Path(folder.name) / "usage.jsonl"

    def test_reserve_before_send_and_reconcile_only_once(self):
        batch = Batch(self.ledger, tokens=24100, requests=2)
        batch.reserve(12000, 1000)
        self.assertEqual(json.loads(self.ledger.read_text())["reserved"], 13000)
        batch.settle(USAGE)
        batch.reserve(12000, 1000)
        batch.settle(USAGE)
        report = batch.finish({key: value * 2 for key, value in USAGE.items()})
        self.assertEqual((report["tokens"], report["requests"]), (22200, 2))
        self.assertEqual(report["usage"]["cached_input_tokens"], 16000)
        with self.assertRaises(ValueError):
            batch.reserve(1, 1)

    def test_missing_limit_and_overflow_prevent_dispatch(self):
        for tokens in (None, False, 0, -1):
            with self.assertRaises(ValueError):
                Batch(self.ledger, tokens=tokens, requests=2)
        batch = Batch(self.ledger, tokens=20000, requests=2)
        batch.reserve(12000, 1000)
        batch.settle(USAGE)
        with self.assertRaisesRegex(ValueError, "budget"):
            batch.reserve(8000, 901)
        with self.assertRaises(ValueError):
            batch.reserve(1, 1)

    def test_rejected_request_leaves_an_audit_record(self):
        batch = Batch(self.ledger, tokens=20000, requests=2)
        with self.assertRaises(ValueError):
            batch.reserve(12000, None)
        self.assertEqual(json.loads(self.ledger.read_text()), {"sequence": 0, "stopped": "missing limits"})
        with self.assertRaises(ValueError):
            batch.reserve(12000, 1000)

    def test_turn_boundary_does_not_reset_the_batch_budget(self):
        writer = dict(USAGE, input_tokens=35374, cached_input_tokens=31872, output_tokens=290,
                      reasoning_output_tokens=0)
        reader = dict(writer, input_tokens=23359, cached_input_tokens=15104, output_tokens=163)
        batch = Batch(self.ledger, tokens=59186, requests=3)
        for usage in (writer, reader):
            batch.reserve(usage["input_tokens"], usage["output_tokens"])
            batch.settle(usage)
            report = batch.finish(usage, final=False)
        self.assertEqual(report["tokens"], 59186)
        self.assertEqual(report["usage"]["cached_input_tokens"], 46976)
        with self.assertRaisesRegex(ValueError, "budget"):
            batch.reserve(1, 1)

    def test_incomplete_or_replaced_ledger_cannot_fund_another_request(self):
        for index, replace in enumerate((False, True)):
            ledger = self.ledger.with_suffix(f".{index}")
            batch = Batch(ledger, tokens=60000, requests=4)
            batch.reserve(12000, 1000)
            batch.settle(USAGE)
            if replace:
                ledger.rename(self.ledger.with_suffix(".old"))
            ledger.write_bytes(b"")
            with self.assertRaisesRegex(ValueError, "ledger"):
                batch.reserve(12000, 1000)

    def test_unresolved_charge_survives_restart_and_blocks_concurrent_requests(self):
        batch = Batch(self.ledger, tokens=60000, requests=4)
        with ThreadPoolExecutor(max_workers=2) as pool:
            attempts = [pool.submit(batch.reserve, 12000, 1000) for _ in range(2)]
        self.assertEqual(sum(attempt.exception() is None for attempt in attempts), 1)
        with self.assertRaises(FileExistsError):
            Batch(self.ledger, tokens=60000, requests=4)
        self.assertIn("reserved", self.ledger.read_text())

    def test_missing_usage_or_exceeded_reservation_stops_batch(self):
        for index, usage in enumerate(({}, dict(USAGE, input_tokens=12001), dict(USAGE, output_tokens=1001))):
            batch = Batch(self.ledger.with_suffix(f".{index}"), tokens=60000, requests=4)
            batch.reserve(12000, 1000)
            with self.assertRaises(ValueError):
                batch.settle(usage)
            with self.assertRaises(ValueError):
                batch.reserve(12000, 1000)
            with self.assertRaises(ValueError):
                batch.settle(USAGE)

    def test_replay_rejects_incomplete_or_inconsistent_accounting(self):
        request = dict(input_limit=12000, output_limit=1000, usage=USAGE)
        valid = dict(tokens=13000, requests=1, entries=[request], agent_usage=USAGE)
        cases = [valid, dict(valid, entries=[]), dict(valid, entries=[request, request], tokens=60000),
                 dict(valid, entries=[dict(request, output_limit=None)]),
                 dict(valid, agent_usage=dict(USAGE, cached_input_tokens=1)),
                 dict(valid, agent_usage=dict(USAGE, output_tokens=99))]
        for index, payload in enumerate(cases):
            with self.subTest(index=index):
                result = subprocess.run([sys.executable, "-I", "-B", SCRIPT], input=json.dumps(payload),
                                        capture_output=True, text=True)
                self.assertEqual(result.returncode, 0 if index == 0 else 1, result.stderr)
                report = json.loads(result.stdout)
                self.assertEqual("error" in report, index != 0)
                self.assertEqual(report["upstream_requests"], 0)
