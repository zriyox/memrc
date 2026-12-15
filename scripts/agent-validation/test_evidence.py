from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import unittest
from uuid import uuid4

from trial import Trial
from evidence import checkpoint, delta, reconcile


def fixture_turn(*commands):
    events = [dict(type="thread.started", thread_id=str(uuid4())), dict(type="turn.started")]
    for index, command in enumerate(commands):
        item = dict(id=str(index), type="command_execution", command=command)
        events.append(dict(type="item.started", item=dict(item, status="in_progress")))
        events.append(dict(type="item.completed", item=dict(item, status="completed", exit_code=0,
                                                            aggregated_output="")))
    events.append(dict(type="item.completed", item=dict(id="answer", type="agent_message", text="Ready")))
    events.append(dict(type="turn.completed", usage=dict(input_tokens=100, cached_input_tokens=60,
                       cache_write_input_tokens=0, output_tokens=10, reasoning_output_tokens=1)))
    return [json.dumps(event) for event in events]


class EvidenceTest(unittest.TestCase):
    def setUp(self):
        self.trial = self.enterContext(Trial(Path(os.environ["G1_BINARY"]), Path(os.environ["G1_SKILL"]), "g1"))
        self.folder = self.trial.session()
        self.trial.run(self.folder, "memrc", "add", "--title", "Orchid", "--body", "Original")
        self.ref = self.trial.state()["memories"][0]["id"]
        self.before = checkpoint(self.trial)

    def shell(self, script):
        result = subprocess.run(["/bin/sh", "-s"], input=script + "\n", text=True, capture_output=True,
                                cwd=self.folder, env=self.trial.env, timeout=15)
        self.assertEqual(result.returncode, 0)
        return checkpoint(self.trial)

    def test_one_tool_multiple_commands_and_missing_pair(self):
        command = "memrc recall Orchid && memrc show " + self.ref
        after = self.shell(command)
        record = reconcile(self.before, after, fixture_turn(command), 0, shell_calls=1, summary_calls=0)
        self.assertEqual(record["actions"], ["recall", "show"])
        self.assertEqual(record["reads"], {self.ref: 1})
        self.assertEqual(record["total_tokens"], 110)
        self.assertEqual(record["summary_calls"], 0)
        for count in (0, 1, None):
            with self.subTest(count=count), self.assertRaises(ValueError):
                reconcile(self.before, after, fixture_turn(), 0, shell_calls=count, summary_calls=0)

    def test_no_tool_is_valid_only_with_independent_counts(self):
        for count, summaries in ((None, 0), (0, None), (0, 1), (1, 0), (False, 0)):
            with self.subTest(count=count, summaries=summaries), self.assertRaises(ValueError):
                reconcile(self.before, self.before, fixture_turn(), 0, shell_calls=count, summary_calls=summaries)
        record = reconcile(self.before, self.before, fixture_turn(), 0, shell_calls=0, summary_calls=0)
        self.assertEqual(record["actions"], [])

    def test_shell_success_cannot_mask_a_failed_command(self):
        command = "memrc show m9999; memrc recall Orchid"
        after = self.shell(command)
        with self.assertRaisesRegex(ValueError, "CLI"):
            reconcile(self.before, after, fixture_turn(command), 0, shell_calls=1, summary_calls=0)

    def test_duplicate_and_correction_are_not_two_new_writes(self):
        self.trial.run(self.folder, "memrc", "add", "--title", "Orchid", "--body", "Original")
        self.trial.run(self.folder, "memrc", "add", "--update", self.ref, "--title", "Orchid", "--body", "New")
        result = delta(self.before, checkpoint(self.trial))
        self.assertEqual(result["actions"], ["add", "add"])
        self.assertEqual(result["changes"], [{"kind": "update", "id": self.ref}])
        self.assertEqual(result["reads"], {})

    def test_missing_history_or_read_accounting_fails(self):
        self.trial.run(self.folder, "memrc", "show", self.ref)
        self.trial.run(self.folder, "memrc", "add", "--update", self.ref, "--title", "New")
        with closing(sqlite3.connect(self.trial.root / "store/memrc.db")) as database, \
                closing(sqlite3.connect(":memory:")) as original:
            database.backup(original)
            for statement in ("DELETE FROM memory_use", "DELETE FROM event WHERE kind='update'",
                              "UPDATE event SET before=NULL WHERE kind='update'", "DELETE FROM use_day"):
                with self.subTest(statement=statement):
                    database.execute(statement)
                    database.commit()
                    with self.assertRaises(ValueError):
                        delta(self.before, checkpoint(self.trial))
                    original.backup(database)

    def test_truncated_or_redirected_log_is_not_an_empty_turn(self):
        path = self.trial.root / "store/log/memrc.log"
        path.write_bytes(b"")
        with self.assertRaises(ValueError):
            delta(self.before, checkpoint(self.trial))
        path.rename(path.with_suffix(".fixture"))
        path.symlink_to(path.with_suffix(".fixture"))
        with self.assertRaises((OSError, ValueError)):
            checkpoint(self.trial)
