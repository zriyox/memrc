-- Teams this computer is part of. Nothing here is about the user's own memories:
-- what isn't in team_memory never leaves.

CREATE TABLE team (
  id        TEXT PRIMARY KEY,               -- made from the server's public key
  url       TEXT NOT NULL,
  cert      TEXT NOT NULL DEFAULT '',       -- what a public server is recognized by
  key       BLOB NOT NULL,                  -- the server's public key
  token     BLOB NOT NULL,                  -- encrypted
  identity  BLOB,                           -- what others lock things for us with; encrypted
  member_id TEXT NOT NULL,                  -- who we are there
  seq       INTEGER NOT NULL DEFAULT 0,     -- how far we got in what's for every project
  down_till INTEGER NOT NULL DEFAULT 0,     -- it didn't answer; leave it alone until then
  joined_at INTEGER NOT NULL
) STRICT;

CREATE TABLE team_member (
  team_id TEXT NOT NULL REFERENCES team(id) ON DELETE CASCADE,
  id      TEXT NOT NULL,
  name    TEXT NOT NULL,
  note    TEXT NOT NULL DEFAULT '',
  admin   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (team_id, id)
) STRICT;

-- Which of our projects are shared. Each belongs to one team at most.
CREATE TABLE team_repo (
  project_id TEXT PRIMARY KEY REFERENCES project(id),
  team_id    TEXT NOT NULL REFERENCES team(id) ON DELETE CASCADE,
  repo       TEXT NOT NULL,                 -- what the server calls it
  proof      TEXT NOT NULL,                 -- shows we have the code
  name       TEXT NOT NULL,                 -- owner/repo
  seq        INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE team_memory (
  item_id   TEXT PRIMARY KEY,               -- what the server calls it
  memory_id TEXT NOT NULL UNIQUE REFERENCES memory(id),
  team_id   TEXT NOT NULL REFERENCES team(id) ON DELETE CASCADE,
  repo      TEXT NOT NULL,                  -- empty means every project of the team
  rev       INTEGER NOT NULL DEFAULT 0,     -- 0: the server hasn't got it yet
  author    TEXT NOT NULL,                  -- who changed it last
  sent      TEXT NOT NULL DEFAULT '',       -- a hash of what the server has
  at        INTEGER NOT NULL DEFAULT 0      -- when the memory was last changed, as far as that goes
) STRICT;
CREATE INDEX team_memory_team ON team_memory (team_id);

-- Everything else a team shares: keys, documents, what became of keys. Keys stay
-- as locked as they are on the server.
CREATE TABLE team_item (
  id      TEXT PRIMARY KEY,
  team_id TEXT NOT NULL REFERENCES team(id) ON DELETE CASCADE,
  repo    TEXT NOT NULL,
  kind    TEXT NOT NULL,
  rev     INTEGER NOT NULL,
  author  TEXT NOT NULL,
  at      INTEGER NOT NULL,
  gone    INTEGER NOT NULL DEFAULT 0,
  data    TEXT NOT NULL,
  pending INTEGER NOT NULL DEFAULT 0        -- ours, and the server hasn't got it yet
) STRICT;
CREATE INDEX team_item_kind ON team_item (team_id, repo, kind);

-- What we wrote when someone else was faster.
CREATE TABLE team_conflict (
  memory_id TEXT PRIMARY KEY REFERENCES memory(id),
  mine      TEXT NOT NULL,                  -- JSON
  at        INTEGER NOT NULL
) STRICT;

-- How much news each session has been told.
CREATE TABLE team_seen (session TEXT PRIMARY KEY, event_id INTEGER NOT NULL, at INTEGER NOT NULL) STRICT;

-- The code a memory is about, as it was then.
CREATE TABLE memory_mark (
  memory_id TEXT PRIMARY KEY REFERENCES memory(id),
  mark      TEXT NOT NULL                   -- JSON
) STRICT;
