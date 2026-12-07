-- Two more kinds of changes: a named set of hooks, and a few lines in a file
-- that's otherwise the user's.

CREATE TABLE takeover_change_new (
  id     INTEGER PRIMARY KEY,
  agent  TEXT NOT NULL REFERENCES agent(id),
  file   TEXT NOT NULL,
  kind   TEXT NOT NULL CHECK (kind IN ('hook','hooks','json','toml','file','note')),
  key    TEXT NOT NULL,
  before TEXT,                             -- NULL when there was nothing
  after  TEXT NOT NULL,
  at     INTEGER NOT NULL
) STRICT;
INSERT INTO takeover_change_new SELECT id, agent, file, kind, key, before, after, at FROM takeover_change;
DROP TABLE takeover_change;
ALTER TABLE takeover_change_new RENAME TO takeover_change;
