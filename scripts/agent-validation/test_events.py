import json
from pathlib import Path
import subprocess
import sys
import unittest


SCRIPT = Path(__file__).with_name("events.py")


class EventsTest(unittest.TestCase):
    def setUp(self):
        self.usage = dict(input_tokens=35374, cached_input_tokens=31872,
                          cache_write_input_tokens=0, output_tokens=290, reasoning_output_tokens=0)
        tool = dict(id="item_1", type="command_execution", command="memrc recall orchid")
        self.events = [
            dict(type="thread.started", thread_id="01a269ab-3dcc-75a3-96e8-e41e1ed64c8b"),
            dict(type="turn.started"),
            dict(type="item.started", item=dict(tool, status="in_progress")),
            dict(type="item.completed", item=dict(tool, status="completed", exit_code=0,
                                                 aggregated_output="Orchid")),
            dict(type="item.completed", item=dict(id="item_2", type="agent_message", text="Orchid")),
            dict(type="turn.completed", usage=self.usage),
        ]

    def check_stream(self, events, code=0, valid=False):
        stream = "".join(json.dumps(event) + "\n" for event in events)
        result = subprocess.run([sys.executable, "-I", "-B", SCRIPT, str(code)], input=stream,
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0 if valid else 1, result.stderr)
        payload = json.loads(result.stdout)
        self.assertEqual("error" in payload, not valid)
        if not valid:
            self.assertNotIn("Orchid", result.stdout + result.stderr)
        return payload

    def test_usage_includes_cache_only_once_and_preserves_tool_evidence(self):
        record = self.check_stream(self.events, valid=True)
        self.assertEqual(record["usage"], self.usage)
        self.assertEqual(record["total_tokens"], 35664)
        self.assertEqual(record["commands"], [self.events[3]["item"]])
        self.assertEqual(record["answer"], "Orchid")
        self.assertEqual(record["thread_id"], self.events[0]["thread_id"])

    def test_missing_duplicate_out_of_order_or_failed_events(self):
        for index in range(len(self.events)):
            with self.subTest(index=index):
                self.check_stream(self.events[:index] + self.events[index + 1:])
                self.check_stream(self.events[:index + 1] + self.events[index:])
        self.check_stream(self.events, code=1)
        self.check_stream(self.events[:2] + [{"type": "error"}] + self.events[2:])
        self.check_stream(self.events[:2] + [{"type": "turn.failed"}] + self.events[2:])
        self.check_stream(self.events[:2] + [None] + self.events[2:])
        self.check_stream(self.events[:2] + self.events[3:4] + self.events[2:3] + self.events[4:])
        self.events[3]["item"]["exit_code"] = 1
        self.check_stream(self.events)

    def test_incomplete_or_impossible_usage(self):
        for key in self.usage:
            usage = self.usage.copy()
            del usage[key]
            self.check_stream(self.events[:-1] + [dict(type="turn.completed", usage=usage)])
        for key, value in [("input_tokens", False), ("input_tokens", -1), ("output_tokens", 0),
                           ("cached_input_tokens", 35375), ("cache_write_input_tokens", 35375),
                           ("reasoning_output_tokens", 291)]:
            usage = dict(self.usage, **{key: value})
            self.check_stream(self.events[:-1] + [dict(type="turn.completed", usage=usage)])

    def test_only_a_message_after_the_last_tool_can_be_the_answer(self):
        thread, turn, start, end, message, usage = self.events
        self.check_stream([thread, turn, start, message, end, usage])
        second = [dict(event, item=dict(event["item"], id="parallel")) for event in (start, end)]
        partial = [thread, turn, start, second[0], end, message, second[1]]
        self.check_stream([*partial, usage])
        final = dict(message, item=dict(message["item"], id="final", text="Verified"))
        record = self.check_stream([*partial, final, usage], valid=True)
        self.assertEqual(record["answer"], "Verified")
        self.assertEqual(len(record["commands"]), 2)

    def test_no_tool_turn_and_known_notice_only(self):
        notice = dict(id="item_0", type="error", message="Model metadata for `gpt-6.2-sol` not "
                      "found. Defaulting to fallback metadata; this can degrade performance and cause issues.")
        events = [self.events[0], dict(type="item.completed", item=notice),
                  self.events[1], *self.events[-2:]]
        record = self.check_stream(events, valid=True)
        self.assertEqual(record["commands"], [])
        self.assertEqual(len(record["notices"]), 1)
        notice["message"] += " Orchid"
        self.check_stream(events)
