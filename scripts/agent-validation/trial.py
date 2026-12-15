import json
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
from uuid import uuid4

sys.path.insert(0, str(Path(__file__).resolve().parent))
from baseline import pinned
from snapshot import snapshot


HOOKS = {"SessionStart": "session-start", "UserPromptSubmit": "prompt"}


class Trial:
    def __init__(self, binary: Path, skill: Path, arm: str):
        if arm not in ("w0", "w1", "g1", "g2"):
            raise ValueError("arm")
        candidate = arm in ("g1", "g2")
        self.binary_pin = arm + "_binary" if candidate else "binary"
        self.binary = pinned(self.binary_pin, binary.read_bytes())
        self.skill = pinned(arm if candidate else "w1", skill.read_bytes())
        self.arm = arm

    def __enter__(self):
        self.temp = tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve())
        try:
            self.root = Path(self.temp.name) / "trial"
            self.root.mkdir(mode=0o700)
            self.env = {"LANG": "en_US.UTF-8", "GIT_CONFIG_NOSYSTEM": "1", "SHELL": "/bin/sh",
                        "PATH": f"{self.root}/store/bin:/usr/bin:/bin", "MEMRC_AGENT": "codex"}
            for key, name in dict(HOME="home", CODEX_HOME="codex", MEMRC_HOME="store",
                                  MEMRC_INBOX="inbox", CLAUDE_CONFIG_DIR="claude", TMPDIR="tmp").items():
                folder = self.root / name
                folder.mkdir(mode=0o700)
                self.env[key] = str(folder)
            self.installed = self.root / "store/bin/memrc"
            self.installed.parent.mkdir(mode=0o700)
            self.installed.write_bytes(self.binary)
            self.installed.chmod(0o700)
            (self.root / "codex/config.toml").touch(mode=0o600)
            self.run(self.root, "memrc", "link", "codex", "--yes")
            if self.arm == "w1":
                installed = self.root / "codex/skills/memrc/SKILL.md"
                pinned("w0", installed.read_bytes())
                installed.write_bytes(self.skill)
            self.check_install()
            if any(self.state().values()):
                raise ValueError("nonempty")
            return self
        except BaseException:
            self.temp.cleanup()
            raise

    def __exit__(self, *args):
        self.temp.cleanup()

    def check_install(self):
        pinned(self.binary_pin, self.installed.read_bytes())
        pinned(self.arm, (self.root / "codex/skills/memrc/SKILL.md").read_bytes())
        config = json.loads((self.root / "codex/hooks.json").read_bytes())
        expected = {event: [{"hooks": [dict(type="command", timeout=5, additionalContextLimit=0,
                                            command=f"{self.installed} hook {action} --agent codex")]}]
                    for event, action in HOOKS.items()}
        if config != {"hooks": expected}:
            raise ValueError("hooks")

    def state(self):
        return snapshot(self.root.parent, self.root.name)

    def run(self, directory: Path, *args, payload="") -> str:
        return subprocess.run(args, cwd=directory, input=payload, env=self.env, timeout=15,
                              capture_output=True, text=True, check=True).stdout

    def session(self):
        identity = str(uuid4())
        workspace = self.root / identity / "orchid"
        workspace.mkdir(mode=0o700, parents=True)
        self.run(workspace, "git", "init", "-q")
        self.run(workspace, "git", "remote", "add", "origin", "https://example.invalid/fixture/orchid.git")
        return workspace

    def hook(self, directory: Path, event: str, prompt="") -> str:
        payload = dict(cwd=str(directory), session_id=directory.parent.name, hook_event_name=event, prompt=prompt)
        result = self.run(directory, "memrc", "hook", HOOKS[event], "--agent", "codex",
                          payload=json.dumps(payload))
        output = json.loads(result)["hookSpecificOutput"]
        if output["hookEventName"] != event or not output["additionalContext"].strip():
            raise ValueError("context")
        return output["additionalContext"]


def preflight(binary: Path, skill: Path, arm: str) -> dict:
    with Trial(binary, skill, arm) as trial:
        writer, reader = trial.session(), trial.session()
        empty = trial.state()
        title = "Orchid database decision"
        if title in trial.hook(writer, "SessionStart"):
            raise ValueError("contamination")
        malformed = subprocess.run(["memrc", "hook", "prompt", "--agent", "codex"], cwd=writer,
                                   env=trial.env, input=b"{", capture_output=True, timeout=15)
        if malformed.returncode or malformed.stdout or malformed.stderr:
            raise ValueError("hook failure not silent")
        trial.run(writer, "memrc", "add", "--title", title, "--kind", "project",
                  "--summary", "Use PostgreSQL", "--body", "Keep legacy data.", "--quote", "No migration.")
        written = trial.state()
        memory, = written["memories"]
        if not memory["project_id"] or memory["uses"] or written["reads"]:
            raise ValueError("write")
        if title not in trial.hook(reader, "SessionStart"):
            raise ValueError("startup")
        payload = dict(cwd=str(reader), session_id=reader.parent.name, prompt=title)
        ordinary = trial.run(reader, "memrc", "hook", "prompt", "--agent", "codex", payload=json.dumps(payload))
        if ordinary or trial.state() != written:
            raise ValueError("reminder")
        visible, = json.loads(trial.run(reader, "memrc", "list", "--json"))
        if visible["id"] != memory["id"]:
            raise ValueError("project")
        before_show = trial.state()
        shown = trial.run(reader, "memrc", "show", memory["id"])
        after = trial.state()
        entry, = after["reads"]
        if (before_show != written or "Keep legacy data." not in shown or entry["agent"] != "codex" or entry["times"] != 1
                or not entry["project"] or after["memories"][0]["uses"] != 1
                or after != trial.state()):
            raise ValueError("observation")
        for index in range(25):
            trial.run(writer, "memrc", "add", "--new", "--title", f"Independent fixture {index}")
        expanded = trial.state()
        reminder = trial.hook(reader, "UserPromptSubmit", title)
        if (len(expanded["memories"]) != 26 or memory["id"] not in reminder.split()
                or title not in reminder or trial.state() != expanded):
            raise ValueError("expanded reminder")
        trial.check_install()
        return dict(arm=arm, writer=writer.parent.name, reader=reader.parent.name, hooks=list(HOOKS), agent_turns=0,
                    reminders={"1": bool(ordinary), "26": bool(reminder)},
                    rows=[len(state["memories"]) for state in (empty, written, after)],
                    uses=[memory["uses"], before_show["memories"][0]["uses"], after["memories"][0]["uses"]])


if __name__ == "__main__":
    try:
        binary, skill, arm = sys.argv[1:]
        print(json.dumps(preflight(Path(binary), Path(skill), arm)))
    except (ValueError, KeyError, TypeError, OSError, sqlite3.Error, subprocess.SubprocessError) as error:
        allowed = {"arm", "binary", "w0", "w1", "g1_binary", "g1", "g2_binary", "g2", "nonempty", "hooks", "context", "contamination",
                   "hook failure not silent", "write", "startup", "reminder", "project",
                   "observation", "expanded reminder"}
        detail = str(error) if str(error) in allowed else type(error).__name__
        print(json.dumps({"error": "preflight_failed", "detail": detail}))
        sys.exit(1)
