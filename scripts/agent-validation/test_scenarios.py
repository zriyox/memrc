import json
from pathlib import Path
import subprocess
import sys
import unittest
from uuid import uuid4

from baseline import ARTIFACTS, prompts
from scenarios import plan, verify_probes


class ScenariosTest(unittest.TestCase):
    def setUp(self):
        self.steps = plan()

    def test_original_inputs_and_all_scenario_variants(self):
        original = prompts()
        original.pop("probe")
        self.assertEqual({step["id"]: step["prompt"] for step in self.steps[:5]}, original)
        self.assertEqual(len({step["id"] for step in self.steps}), 23)
        self.assertEqual([sum(step["id"].startswith(f"S{index:02}.") for step in self.steps)
                          for index in range(1, 8)], [2, 2, 2, 2, 2, 6, 2])
        cold = [step for step in self.steps if step["id"].startswith("S04.")]
        self.assertEqual([step["size"] for step in cold], [1, 26])
        self.assertEqual(cold[0]["prompt"], cold[1]["prompt"])
        self.assertEqual([step["source"] for step in self.steps[:5]], [None, "writer", None, None, "writer"])
        self.assertEqual([step["source"] for step in self.steps if step["id"].startswith("S06.")],
                         [None, "S06.write", "S06.repeat", "S06.correct", None, "S06.dispute"])

    def rows(self):
        def visible(step):
            return {f"{index}.{field}": field == "title"
                    for index, memory in enumerate(step["seed"])
                    for field, value in zip(("title", "summary", "body", "quote"), memory, strict=True)
                    if value and value not in step["prompt"]}

        return [dict(id=step["id"], arm="g1", prompt_sha256=step["prompt_sha256"],
                     observed=visible(step), body_bytes=1000, request_output_cap=None,
                     thread_id=str(uuid4()), requests=1, upstream_requests=0, scored_turns=0,
                     agent_exit=1, error="provider_rejected", startup_in_request=True, usage_present=False,
                     database_changed=False, size=step["size"], seed_sha256=step["seed_sha256"],
                     binary_sha256=ARTIFACTS["g1_binary"], skill_sha256=ARTIFACTS["g1"],
                     actions=[], changes=[], reads={}, events=["thread.started", "turn.started", "error", "turn.failed"])
                for step in self.steps]

    def test_incomplete_or_contradictory_request_evidence_is_rejected(self):
        rows = self.rows()
        reader = rows[1]
        markers = reader["observed"]
        for patch in ({"observed": {}}, {"observed": dict(markers, **{"0.title": False})},
                      {"observed": dict(markers, **{"0.quote": True})},
                      {"observed": dict(markers, **{"0.body": 0})}, {"body_bytes": 0},
                      {"request_output_cap": False}):
            with self.subTest(patch=patch), self.assertRaises(ValueError):
                verify_probes([rows[0], dict(reader, **patch), *rows[2:]], "g1")
        for key in ("observed", "body_bytes", "request_output_cap"):
            with self.subTest(key=key), self.assertRaises(ValueError):
                verify_probes([{name: value for name, value in rows[0].items() if name != key}, *rows[1:]], "g1")

    def test_probe_coverage_never_counts_as_model_success(self):
        rows = self.rows()
        report = verify_probes(rows, "g1")
        self.assertEqual(report["scored_turns"], 0)
        self.assertEqual(report["live_gate"], "not_run")
        for field, value in (("arm", "w1"), ("prompt_sha256", "changed"), ("agent_exit", 0),
                             ("usage_present", True), ("thread_id", rows[0]["thread_id"]),
                             ("scored_turns", 1), ("size", 99), ("requests", True),
                             ("database_changed", True), ("upstream_requests", 1),
                             ("events", []), ("startup_in_request", False), ("actions", ["add"]),
                             ("events", ["turn.started", "error", "turn.failed"]), ("seed_sha256", "changed"),
                             ("binary_sha256", ARTIFACTS["binary"]), ("skill_sha256", ARTIFACTS["w1"])):
            with self.subTest(field=field), self.assertRaises(ValueError):
                verify_probes([*rows[:-1], dict(rows[-1], **{field: value})], "g1")

    def test_missing_or_duplicate_probe_exits_nonzero(self):
        rows = self.rows()
        for invalid in (rows[:-1], rows + rows[-1:], [*rows[:-1], rows[0]], [{}, *rows[1:]]):
            result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("scenarios.py"),
                                     "--verify-probes", "g1"], text=True, capture_output=True,
                                    input="".join(json.dumps(row) + "\n" for row in invalid), timeout=10)
            self.assertEqual(result.returncode, 1)
            self.assertEqual(json.loads(result.stdout)["error"], "invalid_scenario_run")

    def test_offline_inputs_exclude_judging_and_controller_metadata(self):
        result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("scenarios.py"),
                                 "--probe-inputs"], text=True, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 0, result.stderr)
        rows = [json.loads(line) for line in result.stdout.splitlines()]
        self.assertEqual(rows, [{key: step[key] for key in ("id", "prompt", "seed")} for step in self.steps])

    def test_bad_probe_input_exits_without_echoing_content(self):
        for payload in ("", "not-json", '{"id":"writer","prompt":"private","seed":[],"gold":"private"}'):
            result = subprocess.run([sys.executable, "-I", "-B", Path(__file__).with_name("probe_steps.py"),
                                     "unused", "unused", "g1"], text=True, capture_output=True,
                                    input=payload, timeout=10)
            self.assertEqual(result.returncode, 1)
            self.assertEqual(json.loads(result.stdout), {"error": "invalid_offline_probe"})
            self.assertNotIn("private", result.stdout + result.stderr)
