from contextlib import closing
from pathlib import Path
import sqlite3

from trial import Trial


PROJECT = "remote:example.invalid/fixture/orchid"
FIELDS = ("id, num, project_id, kind, title, summary, body, quote, state, pinned, "
          "agent, hash, uses, used_at, created_at, updated_at")


def current(trial: Trial) -> tuple:
    trial.state()
    location = (trial.root / "store/memrc.db").as_uri()
    with closing(sqlite3.connect(location + "?mode=ro", uri=True)) as database:
        database.execute("CREATE VIRTUAL TABLE temp.terms USING fts5vocab(main, memory_fts, instance)")
        database.execute("PRAGMA query_only = ON")
        database.execute("BEGIN")
        project = database.execute("""
            SELECT p.id, p.name, p.created_at FROM project p JOIN project_alias a
            ON p.id = a.project_id WHERE a.alias = ?
        """, (PROJECT,)).fetchone()
        memories = database.execute(
            f"SELECT {FIELDS} FROM memory WHERE state <> 'archived' ORDER BY num"
        ).fetchall()
        if any(row[2] is not None and (not project or row[2] != project[0]) for row in memories):
            raise ValueError("unexpected project scope")
        indexed = database.execute("""
            SELECT rowid FROM memory_fts WHERE rowid IN
            (SELECT num FROM memory WHERE state <> 'archived') ORDER BY rowid
        """).fetchall()
        if indexed != [(row[1],) for row in memories]:
            raise ValueError("incomplete index")
        terms = database.execute("""
            SELECT doc, col, offset, term FROM temp.terms JOIN memory ON doc = memory.num
            WHERE memory.state <> 'archived' ORDER BY doc, col, offset, term
        """).fetchall()
        return project, memories, terms


def isolated_pair(binary: Path, skill: Path, arm: str, write, read) -> tuple:
    with Trial(binary, skill, arm) as writer:
        first = write(writer)
        writer.check_install()
        project, memories, terms = current(writer)
        previous = writer.root.parent
    if previous.exists():
        raise ValueError("writer still present")
    with Trial(binary, skill, arm) as reader:
        location = (reader.root / "store/memrc.db").as_uri()
        with closing(sqlite3.connect(location + "?mode=rw", uri=True)) as database:
            database.execute("PRAGMA foreign_keys = ON")
            with database:
                if project:
                    database.execute("INSERT INTO project(id, name, created_at) VALUES (?, ?, ?)", project)
                    database.execute("INSERT INTO project_alias VALUES (?, ?)", (PROJECT, project[0]))
                slots = ",".join("?" for field in FIELDS.split(","))
                database.executemany(f"INSERT INTO memory({FIELDS}) VALUES ({slots})", memories)
        reader.run(reader.root, "memrc", "list", "--all", "--json")
        if current(reader) != (project, memories, terms):
            raise ValueError("memory or index changed")
        return first, read(reader)
