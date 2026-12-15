import hashlib
import json
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from contextlib import closing


SCRIPT = Path(__file__).resolve().with_name("snapshot.py")


class SnapshotTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        temporary = tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve())
        cls.addClassCleanup(temporary.cleanup)
        cls.base = Path(temporary.name)
        cls.binary = cls.base / "memrc"
        subprocess.run(["go", "build", "-o", cls.binary, "./cmd/memrc"],
                       cwd=SCRIPT.parents[2], check=True)

    def setUp(self):
        self.trial = self.id().split(".")[-1].replace("_", "")
        self.root = self.base / self.trial
        self.root.mkdir(mode=0o700)
        self.env = {"PATH": "/usr/bin:/bin", "MEMRC_AGENT": "codex"}
        for name in ("HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "MEMRC_HOME", "MEMRC_INBOX", "TMPDIR"):
            folder = self.root / ("store" if name == "MEMRC_HOME" else name.lower())
            folder.mkdir(mode=0o700)
            self.env[name] = str(folder)
        self.database = self.root / "store/memrc.db"

    def memrc(self, *args):
        return subprocess.run([self.binary, *args], cwd=self.root, env=self.env,
                              check=True, capture_output=True, text=True).stdout

    def inspect(self, trial=None, *, base=None, fails=False):
        result = subprocess.run([sys.executable, "-I", "-B", SCRIPT, base or self.base,
                                 self.trial if trial is None else trial],
                                cwd=self.root, env=self.env, capture_output=True, text=True)
        self.assertEqual(result.returncode != 0, fails, result.stderr)
        payload = json.loads(result.stdout)
        self.assertEqual("error" in payload, fails)
        return payload

    def test_observation_does_not_count_as_reading(self):
        self.memrc("add", "--global", "--title", "Orchid", "--summary", "Use JSONB",
                   "--body", "Leave the legacy store alone.", "--quote", "Keep it.")
        before = hashlib.sha256(self.database.read_bytes()).digest()
        first = self.inspect()
        record, = first["memories"]
        self.assertEqual((record["summary"], record["quote"], record["uses"]),
                         ("Use JSONB", "Keep it.", 0))
        self.assertEqual(first["reads"], [])
        self.assertEqual(first["days"], [])
        for _ in range(99):
            self.assertEqual(self.inspect(), first)
        self.assertEqual(hashlib.sha256(self.database.read_bytes()).digest(), before)
        self.memrc("show", record["id"])
        after = self.inspect()
        self.assertEqual(after["memories"][0]["uses"], 1)
        self.assertEqual([(row["agent"], row["times"]) for row in after["reads"]], [("codex", 1)])
        self.assertEqual([row["n"] for row in after["days"]], [1])
        self.assertEqual(self.inspect(), after)

    def test_empty_database_is_not_an_error(self):
        self.memrc("list", "--all", "--json")
        self.assertEqual(self.inspect()["memories"], [])

    def test_missing_or_invalid_database_is_not_empty(self):
        self.inspect(fails=True)
        self.assertFalse(self.database.exists())
        with closing(sqlite3.connect(self.database)) as database:
            database.execute("CREATE TABLE unrelated (value TEXT)")
        self.inspect(fails=True)

    def test_rejects_unapproved_paths(self):
        self.memrc("list", "--all", "--json")
        for trial in ("", "../" + self.base.name + "/" + self.trial, str(self.root)):
            with self.subTest(trial=trial):
                self.inspect(trial, fails=True)
        (self.base / "alias").symlink_to(self.root, target_is_directory=True)
        self.inspect("alias", fails=True)
        target = self.database.rename(self.root / "other.db")
        self.database.hardlink_to(target)
        self.inspect(fails=True)
        self.database.unlink()
        self.database.symlink_to(target)
        self.inspect(fails=True)

    def test_rejects_indirect_root_and_shared_write_access(self):
        self.memrc("list", "--all", "--json")
        self.inspect(base=self.root / "..", fails=True)
        for path in (self.base, self.root, self.database.parent, self.database):
            with self.subTest(path=path):
                original = path.stat().st_mode & 0o777
                try:
                    path.chmod(original | 0o020)
                    self.inspect(fails=True)
                finally:
                    path.chmod(original)
        self.assertEqual(self.inspect()["memories"], [])
