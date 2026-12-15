"""Runs one paid turn on the trial host. The controller sends the step on
standard input and owns the scoring; nothing here knows the expected answer."""
import json
from pathlib import Path
import sqlite3
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
from events import NOTICES
from handoff import isolated_pair
from probe import execute

FIELDS = ("summary", "body", "quote")


def turn(stdout: str) -> dict:
    """What the agent did, read leniently: a failed command is a result, not a broken run."""
    thread, usage, answer, commands, errors = None, None, "", [], []
    for line in stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            continue
        item = event.get("item") or {}
        if event.get("type") == "thread.started":
            thread = event.get("thread_id")
        elif event.get("type") == "turn.completed":
            usage = event.get("usage")
        elif event.get("type") in ("error", "turn.failed"):
            errors.append(str(event.get("message") or event.get("error"))[:300])
        elif event.get("type") == "item.completed" and item.get("type") == "command_execution":
            commands.append(dict(command=item.get("command"), exit_code=item.get("exit_code"),
                                 output=str(item.get("aggregated_output"))[:3000]))
        elif event.get("type") == "item.completed" and item.get("type") == "agent_message":
            answer = str(item.get("text")).strip()
        elif item.get("type") == "error" and item.get("message") not in NOTICES:
            errors.append(str(item.get("message"))[:300])
    return dict(thread_id=thread, usage=usage, answer=answer, commands=commands, errors=errors)


def run_step(binary: Path, skill: Path, arm: str, port: int, row: dict) -> dict:
    def prepare(trial):
        folder = trial.session()
        for item in row["seed"]:
            args = ["memrc", "add", "--new", "--kind", item["kind"], "--title=" + item["title"]]
            args += ["--" + field + "=" + item[field] for field in FIELDS if item[field]]
            trial.run(folder, *args, *(["--global"] if item["global"] else []))
        if len(trial.state()["memories"]) != len(row["seed"]):
            raise ValueError("Incomplete seed")

    def observe(trial):
        before = trial.state()
        result = execute(trial, port, row["prompt"], timeout=170)
        after = trial.state()
        trial.check_install()
        return dict(id=row["id"], arm=arm, agent_exit=result.returncode, before=before["memories"],
                    after=after["memories"], reads=after["reads"], **turn(result.stdout))

    return isolated_pair(binary, skill, arm, prepare, observe)[1]


if __name__ == "__main__":
    try:
        binary, skill, arm, port = sys.argv[1:]
        print(json.dumps(run_step(Path(binary), Path(skill), arm, int(port), json.loads(sys.stdin.read())),
                         ensure_ascii=False))
    except (OSError, ValueError, KeyError, TypeError, sqlite3.Error, subprocess.SubprocessError) as error:
        print(json.dumps(dict(error="live_step_failed", detail=type(error).__name__ + ": " + str(error)[:200])))
        sys.exit(1)
