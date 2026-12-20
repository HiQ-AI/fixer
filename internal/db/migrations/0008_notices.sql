CREATE TABLE notices (
  id INTEGER PRIMARY KEY,
  member_id INTEGER NOT NULL REFERENCES members(id),
  kind TEXT NOT NULL,
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  from_name TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE INDEX notices_member ON notices(member_id, id);
