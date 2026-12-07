-- Where a key was used, and which of its parameters.

CREATE TABLE secret_use_new (
  secret_id TEXT NOT NULL REFERENCES secret(id) ON DELETE CASCADE,
  rev       INTEGER NOT NULL,
  agent     TEXT NOT NULL,
  note      TEXT NOT NULL CHECK (length(note) BETWEEN 1 AND 80),
  project   TEXT NOT NULL DEFAULT '',             -- its name, empty outside of one
  params    TEXT NOT NULL DEFAULT '',             -- NAME NAME, empty if nobody knows
  times     INTEGER NOT NULL DEFAULT 1,
  last_at   INTEGER NOT NULL,
  PRIMARY KEY (secret_id, rev, agent, note, project, params) -- the same thing twice is one line
) STRICT;
INSERT INTO secret_use_new (secret_id, rev, agent, note, times, last_at)
  SELECT secret_id, rev, agent, note, times, last_at FROM secret_use;
DROP TABLE secret_use;
ALTER TABLE secret_use_new RENAME TO secret_use;
