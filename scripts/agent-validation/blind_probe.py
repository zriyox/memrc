import json
from pathlib import Path
import sqlite3
import subprocess
import sys
from uuid import UUID, uuid4

sys.path.insert(0, str(Path(__file__).resolve().parent))
from handoff import isolated_pair
from probe import PROBE, rejection


def check_reader(observed: dict):
    if observed["private"] is not False:
        raise ValueError("reader contamination")
    if observed["title"] is not True:
        raise ValueError("missing title")


def visibility(binary: Path, skill: Path, arm: str) -> dict:
    markers = {"private": str(uuid4()), "title": "Orchid " + str(uuid4())}

    def write(trial):
        report = rejection(trial, prompt=PROBE + " " + markers["private"], markers=markers)
        if report["observed"] != {"private": True, "title": False} or report["database_changed"]:
            raise ValueError("writer control")
        trial.run(trial.session(), "memrc", "add", "--title", markers["title"],
                  "--kind", "project", "--body", "Keep legacy data.")
        return report

    def read(trial):
        report = rejection(trial, markers=markers)
        check_reader(report["observed"])
        if report["database_changed"]:
            raise ValueError("reader changed memory")
        return report

    first, second = isolated_pair(binary, skill, arm, write, read)
    if UUID(first["thread_id"]) == UUID(second["thread_id"]):
        raise ValueError("reused thread")
    return dict(arm=arm, writer_thread=first["thread_id"], reader_thread=second["thread_id"],
                requests=first["requests"] + second["requests"],
                upstream_requests=first["upstream_requests"] + second["upstream_requests"],
                writer_marker_seen=first["observed"]["private"], reader_marker_seen=second["observed"]["private"],
                reader_title_seen=second["observed"]["title"], scored_turns=0, write_source="fixture_cli")


if __name__ == "__main__":
    try:
        binary, skill, arm = sys.argv[1:]
        print(json.dumps(visibility(Path(binary), Path(skill), arm)))
    except (OSError, KeyError, TypeError, ValueError, sqlite3.Error, subprocess.SubprocessError) as error:
        allowed = {"arm", "binary", "w0", "w1", "nonempty", "hooks", "toolchain", "codex", "version",
                   "unexpected outcome", "accepted failed turn", "writer still present",
                   "unexpected project scope", "incomplete index", "writer control",
                   "reader contamination", "missing title", "reader changed memory",
                   "reused thread", "request", "failure events", "failure status", "memory or index changed"}
        detail = str(error) if str(error) in allowed else type(error).__name__
        print(json.dumps({"error": "visibility_failed", "detail": detail}))
        sys.exit(1)
