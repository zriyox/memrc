from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import unittest
from uuid import uuid4

from handoff import isolated_pair


class HandoffTest(unittest.TestCase):
    def pair(self, write, read, arm="w1"):
        return isolated_pair(Path(os.environ["G0_BINARY"]), Path(os.environ["G0_W1"]), arm, write, read)

    def test_only_current_memory_survives(self):
        canary = uuid4().hex
        private_paths = []
        written = []
        contexts = []

        def write(trial):
            workspace = trial.session()
            for key in ("HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "MEMRC_INBOX", "TMPDIR"):
                folder = Path(trial.env[key])
                private_paths.append(folder)
                (folder / "history").write_text(canary)
            (workspace / "history").write_text(canary)
            private_paths.append(workspace)
            trial.run(workspace, "memrc", "add", "--title", "Previous", "--body", canary)
            previous, = trial.state()["memories"]
            trial.run(workspace, "memrc", "add", "--update", previous["id"], "--title", "Orchid",
                      "--body", "Do not migrate.", "--summary", "cinderword", "--quote", "Keep it.")
            trial.run(workspace, "memrc", "add", "--title", "Withdrawn", "--body", canary, "--new")
            current, withdrawn = trial.state()["memories"]
            trial.run(workspace, "memrc", "archive", withdrawn["id"])
            written.append(current)
            contexts.append(trial.hook(workspace, "SessionStart"))
            return {"stage": "writer"}

        def read(trial):
            self.assertTrue(all(not path.exists() for path in private_paths))
            for path in trial.root.rglob("*"):
                if path.is_file() and path != trial.installed:
                    self.assertNotIn(canary.encode(), path.read_bytes(), path.name)
            self.assertEqual(trial.state()["memories"], written)
            workspace = trial.session()
            startup = trial.hook(workspace, "SessionStart")
            self.assertIn("Orchid", startup)
            self.assertEqual(startup, contexts[0])
            hit, = json.loads(trial.run(workspace, "memrc", "recall", "cinderword", "--json"))
            self.assertEqual(hit["id"], written[0]["id"])
            self.assertIn("Do not migrate.", trial.run(workspace, "memrc", "show", hit["id"]))
            self.assertEqual(trial.state()["memories"][0]["uses"], 1)
            return {"stage": "reader"}

        self.assertEqual(self.pair(write, read), ({"stage": "writer"}, {"stage": "reader"}))

    def test_empty_writer_does_not_seed_reader(self):
        def observe(trial):
            trial.hook(trial.session(), "SessionStart")
            return len(trial.state()["memories"])

        self.assertEqual(self.pair(observe, observe, "w0"), (0, 0))

    def test_wrong_project_stops_before_reader(self):
        def write(trial):
            workspace = trial.session()
            trial.run(workspace, "git", "remote", "set-url", "origin", "https://example.invalid/other.git")
            trial.run(workspace, "memrc", "add", "--title", "Outside the project")

        with self.assertRaisesRegex(ValueError, "scope"):
            self.pair(write, lambda trial: self.fail("reader ran"))

    def test_missing_index_is_not_silently_repaired(self):
        def write(trial):
            trial.run(trial.session(), "memrc", "add", "--title", "Orchid")
            with closing(sqlite3.connect(trial.root / "store/memrc.db")) as database:
                database.execute("DELETE FROM memory_fts")
                database.commit()

        with self.assertRaisesRegex(ValueError, "index"):
            self.pair(write, lambda trial: self.fail("reader ran"))
