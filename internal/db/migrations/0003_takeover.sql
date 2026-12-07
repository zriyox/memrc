-- What memrc changed in an agent's settings, so it can be put back.

CREATE TABLE takeover_file (
  agent  TEXT NOT NULL REFERENCES agent(id),
  path   TEXT NOT NULL,
  backup TEXT,                             -- NULL when the file didn't exist
  before TEXT NOT NULL,                    -- fingerprints; empty means no file
  after  TEXT NOT NULL,
  PRIMARY KEY (agent, path)
) STRICT;

CREATE TABLE takeover_change (
  id     INTEGER PRIMARY KEY,
  agent  TEXT NOT NULL REFERENCES agent(id),
  file   TEXT NOT NULL,
  kind   TEXT NOT NULL CHECK (kind IN ('hook','json','toml','file')),
  key    TEXT NOT NULL,
  before TEXT,                             -- NULL when there was nothing
  after  TEXT NOT NULL,
  at     INTEGER NOT NULL
) STRICT;
