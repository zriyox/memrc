-- Keys. A value is only ever stored encrypted, and bound to its secret and
-- parameter, so a row copied elsewhere can't be opened.

CREATE TABLE secret (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  project_id TEXT REFERENCES project(id),
  rev        INTEGER NOT NULL DEFAULT 1,          -- goes up each time a value is replaced
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE secret_param (
  secret_id   TEXT NOT NULL REFERENCES secret(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,                      -- SSH_PASSWORD, or "value" if nobody knows
  plain       TEXT,                               -- for things that aren't secret
  cipher      BLOB,
  same_secret TEXT,                               -- another parameter with the same value
  same_name   TEXT,
  fingerprint BLOB,
  PRIMARY KEY (secret_id, name),
  FOREIGN KEY (same_secret, same_name) REFERENCES secret_param(secret_id, name),
  CHECK ((plain IS NOT NULL) + (cipher IS NOT NULL) + (same_secret IS NOT NULL) = 1),
  CHECK ((cipher IS NULL) = (fingerprint IS NULL))
) STRICT;
CREATE UNIQUE INDEX one_key_once ON secret_param (fingerprint) WHERE fingerprint IS NOT NULL;

CREATE TABLE secret_use (
  secret_id TEXT NOT NULL REFERENCES secret(id) ON DELETE CASCADE,
  rev       INTEGER NOT NULL,
  agent     TEXT NOT NULL,
  note      TEXT NOT NULL CHECK (length(note) BETWEEN 1 AND 80),
  times     INTEGER NOT NULL DEFAULT 1,
  last_at   INTEGER NOT NULL,
  PRIMARY KEY (secret_id, rev, agent, note)       -- the same thing twice is one line
) STRICT;

CREATE TABLE secret_old (                         -- replaced values, kept a week
  secret_id   TEXT NOT NULL REFERENCES secret(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  rev         INTEGER NOT NULL,
  cipher      BLOB NOT NULL,
  fingerprint BLOB NOT NULL,
  gone_at     INTEGER NOT NULL,
  PRIMARY KEY (secret_id, name, rev)
) STRICT;

CREATE TABLE secret_file (                        -- files that replacement changed
  secret_id TEXT NOT NULL REFERENCES secret(id) ON DELETE CASCADE,
  name      TEXT NOT NULL,
  rev       INTEGER NOT NULL,
  path      TEXT NOT NULL,
  PRIMARY KEY (secret_id, name, rev, path)
) STRICT;

CREATE TABLE secret_guess (                       -- maybe a key; kept a day
  id          INTEGER PRIMARY KEY AUTOINCREMENT,  -- shown as k1, never reused
  cipher      BLOB NOT NULL,
  fingerprint BLOB NOT NULL UNIQUE,
  agent       TEXT NOT NULL,
  gone_at     INTEGER NOT NULL
) STRICT;

CREATE TABLE scan_mark (path TEXT PRIMARY KEY, done INTEGER NOT NULL) STRICT;
