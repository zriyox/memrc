-- Times are Unix milliseconds.

CREATE TABLE meta (key TEXT PRIMARY KEY, value BLOB NOT NULL) STRICT;

CREATE TABLE member (
  id        TEXT PRIMARY KEY,
  name      TEXT NOT NULL,                  -- from their git commits
  note      TEXT NOT NULL DEFAULT '',       -- what the team calls them
  token     BLOB NOT NULL UNIQUE,           -- a hash; the computer has the token itself
  admin     INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0,1)),
  removed   INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0,1)),
  locked    INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0,1)), -- until they know the new password
  joined_at INTEGER NOT NULL,
  seen_at   INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX member_admin ON member (admin) WHERE admin = 1;

-- Repositories the team shares. Only a hash of what it takes to see one is here.
CREATE TABLE repo (
  id       TEXT PRIMARY KEY,
  proof    BLOB NOT NULL,
  name     TEXT NOT NULL,                   -- owner/repo
  bound    INTEGER NOT NULL DEFAULT 1 CHECK (bound IN (0,1)),
  bound_by TEXT NOT NULL REFERENCES member(id),
  at       INTEGER NOT NULL
) STRICT;

CREATE TABLE org (name TEXT PRIMARY KEY, bound_by TEXT NOT NULL REFERENCES member(id), at INTEGER NOT NULL) STRICT;

-- seq counts the changes in one repository. It isn't shared between them: gaps
-- would tell people about repositories they can't see.
CREATE TABLE item (
  id     TEXT PRIMARY KEY,
  repo   TEXT NOT NULL,                     -- empty means every project
  kind   TEXT NOT NULL,
  rev    INTEGER NOT NULL,
  seq    INTEGER NOT NULL,
  author TEXT NOT NULL REFERENCES member(id),
  at     INTEGER NOT NULL,
  gone   INTEGER NOT NULL DEFAULT 0 CHECK (gone IN (0,1)),
  data   TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX item_seq ON item (repo, seq);

-- What items used to say. Nothing people saved is ever deleted.
CREATE TABLE history (
  item_id TEXT NOT NULL REFERENCES item(id),
  rev     INTEGER NOT NULL,
  author  TEXT NOT NULL,
  at      INTEGER NOT NULL,
  gone    INTEGER NOT NULL,
  data    TEXT NOT NULL,
  PRIMARY KEY (item_id, rev)
) STRICT;
