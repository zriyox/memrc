-- A project that was folded into another stays as a tombstone, so the move can
-- be undone and older versions still find the row.

ALTER TABLE project ADD COLUMN merged_into TEXT REFERENCES project(id);

CREATE TABLE project_merge (
  id        INTEGER PRIMARY KEY,
  from_id   TEXT NOT NULL REFERENCES project(id),
  into_id   TEXT NOT NULL REFERENCES project(id),
  at        INTEGER NOT NULL,
  actor     TEXT NOT NULL,
  undone_at INTEGER,
  undone_by TEXT NOT NULL DEFAULT '',
  data      TEXT NOT NULL
) STRICT;
CREATE INDEX project_merge_from ON project_merge (from_id, id DESC);
