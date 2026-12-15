from collections import Counter
import json
import os
import re
import stat

from events import audit
from snapshot import snapshot


def checkpoint(trial) -> dict:
    state = snapshot(trial.root.parent, trial.root.name, history=True)
    folder = trial.root / "store/log"
    info = folder.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise ValueError("Unsafe log directory")
    descriptor = os.open(folder / "memrc.log", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(descriptor, "rb") as stream:
        info = os.fstat(stream.fileno())
        if (not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid()
                or info.st_mode & 0o077 or info.st_nlink != 1):
            raise ValueError("Unsafe log")
        log = stream.read(1_048_577)
    if not log.endswith(b"\n") or len(log) > 1_048_576:
        raise ValueError("Incomplete log")
    if any((trial.root / "inbox").iterdir()):
        raise ValueError("Pending inbox")
    return dict(state, log=log, identity=(info.st_dev, info.st_ino))


def actions_since(before, after):
    if before["identity"] != after["identity"] or not after["log"].startswith(before["log"]):
        raise ValueError("CLI log changed")
    actions = []
    for line in after["log"][len(before["log"]):].decode().splitlines():
        parts = line.split("\t")
        if len(parts) != 4 or not re.fullmatch(r"\d+ms", parts[2]):
            raise ValueError("Malformed CLI log")
        _, command, _, result = parts
        if command == "memrc hook recall" and result.startswith("said "):
            continue
        if result != "ok" or command not in {
            "memrc hook", "memrc recall", "memrc show", "memrc add", "memrc archive", "memrc list"
        }:
            raise ValueError("Failed or unexpected CLI action")
        if command != "memrc hook":
            actions.append(command.removeprefix("memrc "))
    return actions


def versions(state):
    records = {}
    for row in state["memories"]:
        fields = {key: row[key] for key in ("title", "kind", "state", "summary", "body", "quote") if row[key]}
        if row["project_id"]:
            fields["project"] = row["project_id"]
        if row["pinned"]:
            fields["pinned"] = True
        records[row["id"]] = fields
    return records


def changes_since(before, after, actions):
    offset = len(before["events"])
    if after["events"][:offset] != before["events"]:
        raise ValueError("Changed history")
    expected = versions(before)
    available = Counter(actions)
    changes = []
    for event in after["events"][offset:]:
        ref, kind = event["id"], event["kind"]
        if not ref or event["actor"] != "codex" or kind not in {"add", "update", "archive"}:
            raise ValueError("Unexpected mutation")
        action = "archive" if kind == "archive" else "add"
        available[action] -= 1
        previous = json.loads(event["before"]) if event["before"] is not None else None
        if (available[action] < 0 or (kind == "add") != (ref not in expected)
                or previous != expected.get(ref)):
            raise ValueError("Unmatched change")
        expected[ref] = json.loads(event["after"])
        changes.append(dict(id=ref, kind=kind))
    if expected != versions(after):
        raise ValueError("Unrecorded mutation")
    return changes


def reads_since(before, after, actions):
    def difference(key, fields, count):
        def values(state):
            return Counter({tuple(row[field] for field in fields): row[count] for row in state[key]})
        counts = values(after)
        counts.subtract(values(before))
        if any(value < 0 for value in counts.values()):
            raise ValueError("Read counter decreased")
        return +counts

    reads, days = Counter(), Counter()
    for (ref, agent, project, day), count in difference("reads", ("id", "agent", "project", "day"), "times").items():
        if agent != "codex" or project != "orchid":
            raise ValueError("Foreign read")
        reads[ref] += count
        days[day] += count
    uses = difference("memories", ("id",), "uses")
    daily = difference("days", ("day",), "n")
    if reads != {ref: count for (ref,), count in uses.items()} or days != {day: count for (day,), count in daily.items()}:
        raise ValueError("Read ledger mismatch")
    if sum(reads.values()) < actions.count("show") or (reads and not {"show", "recall"}.intersection(actions)):
        raise ValueError("Unmatched read")
    return dict(reads)


def delta(before: dict, after: dict) -> dict:
    actions = actions_since(before, after)
    return dict(actions=actions, changes=changes_since(before, after, actions),
                reads=reads_since(before, after, actions))


def reconcile(before, after, stream, exit_code, *, shell_calls, summary_calls) -> dict:
    record = audit(stream, exit_code)
    if type(shell_calls) is not int or shell_calls != len(record["commands"]):
        raise ValueError("Missing tool evidence")
    if type(summary_calls) is not int or summary_calls != 0:
        raise ValueError("Missing or nonzero summary count")
    observed = delta(before, after)
    if observed["actions"] and not shell_calls:
        raise ValueError("Unreported CLI activity")
    return dict(record, **observed, shell_calls=shell_calls, summary_calls=summary_calls)
