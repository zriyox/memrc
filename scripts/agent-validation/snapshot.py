import json
import os
from pathlib import Path
import re
import sqlite3
import stat
import sys
from contextlib import closing


def snapshot(base: Path, trial: str, *, history=False) -> dict:
    if (base.parent != Path("/tmp").resolve()
            or not re.fullmatch(r"memrc-accept\.[a-zA-Z0-9_-]+", base.name)
            or not re.fullmatch(r"[a-z0-9]+", trial)):
        raise ValueError("Invalid trial")
    store = base / trial / "store"
    for folder in (base, base / trial, store):
        info = folder.lstat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o022:
            raise ValueError("Unsafe trial directory")
    database = store / "memrc.db"
    info = database.lstat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid()
            or info.st_nlink != 1 or info.st_mode & 0o022):
        raise ValueError("Unsafe trial database")

    with closing(sqlite3.connect(database.as_uri() + "?mode=ro", uri=True)) as connection:
        connection.row_factory = sqlite3.Row
        connection.execute("PRAGMA query_only = ON")
        connection.execute("BEGIN")
        pinned = "pinned," if history else ""
        queries = {
            "memories": f"""
                SELECT 'm' || num AS id, project_id, kind, title, summary, body, {pinned}
                       quote, state, uses, used_at FROM memory ORDER BY num
            """,
            "reads": """
                SELECT 'm' || memory.num AS id, agent_use.agent, agent_use.project,
                       agent_use.day, agent_use.times, agent_use.at
                FROM memory_use AS agent_use JOIN memory ON memory.id = agent_use.memory_id
                ORDER BY memory.num, agent_use.agent, agent_use.project, agent_use.day
            """,
            "days": "SELECT day, n FROM use_day ORDER BY day",
        }
        if history:
            queries["events"] = """
                SELECT event.id AS sequence, 'm' || memory.num AS id, event.kind,
                       event.actor, event.before, event.after
                FROM event LEFT JOIN memory ON memory.id = event.memory_id ORDER BY event.id
            """
        return {name: [dict(row) for row in connection.execute(query)]
                for name, query in queries.items()}


if __name__ == "__main__":
    try:
        if len(sys.argv) != 3:
            raise ValueError("Expected a test root and trial")
        print(json.dumps(snapshot(Path(sys.argv[1]), sys.argv[2]), ensure_ascii=False))
    except (OSError, ValueError, sqlite3.Error) as error:
        print(json.dumps({"error": type(error).__name__}))
        sys.exit(1)
