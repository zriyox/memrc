-- Who read which memory, and where. One line a day for each.

CREATE TABLE memory_use (
  memory_id TEXT NOT NULL REFERENCES memory(id) ON DELETE CASCADE,
  agent     TEXT NOT NULL,                        -- empty if nobody knows
  project   TEXT NOT NULL,                        -- its name, empty outside of one
  day       TEXT NOT NULL,
  times     INTEGER NOT NULL DEFAULT 1,
  at        INTEGER NOT NULL,                     -- the last time
  PRIMARY KEY (memory_id, agent, project, day)
) STRICT;
CREATE INDEX memory_use_at ON memory_use (at);
INSERT INTO memory_use (memory_id, agent, project, day, times, at)
  SELECT id, '', '', strftime('%Y-%m-%d', used_at / 1000, 'unixepoch', 'localtime'), uses, used_at
  FROM memory WHERE uses > 0 AND used_at IS NOT NULL;
