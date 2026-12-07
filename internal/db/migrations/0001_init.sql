-- Times are Unix milliseconds unless a comment says otherwise.

CREATE TABLE project (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  root       TEXT,                         -- main checkout; NULL until we see the folder
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE project_alias (
  alias      TEXT PRIMARY KEY,             -- path:/x/y  remote:github.com/a/b  claude:folder-name
  project_id TEXT NOT NULL REFERENCES project(id)
) STRICT;

CREATE TABLE memory (
  id         TEXT PRIMARY KEY,             -- UUIDv7
  num        INTEGER NOT NULL UNIQUE,      -- shown as m12, never reused
  project_id TEXT REFERENCES project(id),  -- NULL means global
  kind       TEXT NOT NULL CHECK (kind IN ('feedback','project','reference','user')),
  title      TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 80),
  summary    TEXT NOT NULL DEFAULT '',
  body       TEXT NOT NULL DEFAULT '',
  quote      TEXT,
  state      TEXT NOT NULL DEFAULT 'live' CHECK (state IN ('live','demand','archived')),
  pinned     INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0,1)),
  agent      TEXT,
  thread_id  TEXT,
  hash       TEXT NOT NULL,                -- title and body
  uses       INTEGER NOT NULL DEFAULT 0,
  used_at    INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX memory_once  ON memory (ifnull(project_id,''), hash) WHERE state <> 'archived';
CREATE INDEX        memory_scope ON memory (project_id, state);

CREATE TABLE event (
  id        INTEGER PRIMARY KEY,
  at        INTEGER NOT NULL,
  kind      TEXT NOT NULL CHECK (kind IN ('add','update','archive','restore','scope','pin','import','undo',
                                          'demand','key_add','key_replace','key_delete')),
  memory_id TEXT REFERENCES memory(id),    -- NULL for imports
  actor     TEXT NOT NULL,                 -- you, claude, codex
  before    TEXT,                          -- JSON; NULL when something was created
  after     TEXT,
  note      TEXT,
  undo_of   INTEGER UNIQUE REFERENCES event(id)
) STRICT;
CREATE INDEX event_memory ON event (memory_id, id);

-- Claude's memory files as we last saw them. mtime is in nanoseconds.
CREATE TABLE claude_file (
  path      TEXT PRIMARY KEY,
  memory_id TEXT NOT NULL UNIQUE REFERENCES memory(id),
  mtime     INTEGER NOT NULL,
  size      INTEGER NOT NULL,
  hash      TEXT NOT NULL
) STRICT;
CREATE TABLE claude_index (path TEXT PRIMARY KEY, mtime INTEGER NOT NULL, size INTEGER NOT NULL) STRICT;

CREATE TABLE use_day (day TEXT PRIMARY KEY, n INTEGER NOT NULL) STRICT;

CREATE TABLE agent (
  id    TEXT PRIMARY KEY,
  state TEXT NOT NULL DEFAULT 'off' CHECK (state IN ('off','waiting','on','error'))
) STRICT;

CREATE TABLE setting (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
