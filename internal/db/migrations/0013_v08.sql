-- Rebuild tasks table to add 'cancelled' terminal state, description body, and cancelled_at timestamp.
CREATE TABLE tasks_new (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  template TEXT NOT NULL DEFAULT '',
  requester_id INTEGER NOT NULL REFERENCES members(id),
  parent_id INTEGER REFERENCES tasks(id),
  from_id INTEGER REFERENCES tasks(id),
  stage INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'waiting', 'done', 'cancelled')),
  waiting_on_id INTEGER REFERENCES members(id),
  waiting_for TEXT NOT NULL DEFAULT '',
  chase_from TEXT,
  claimed_as TEXT NOT NULL DEFAULT '',
  due_at TEXT,
  result TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  done_at TEXT,
  chase_notified_at TEXT,
  escalate_notified_at TEXT,
  wait_escalated_at TEXT,
  confidential INTEGER NOT NULL DEFAULT 0,
  progress INTEGER,
  returned_at TEXT,
  cancelled_at TEXT
);

INSERT INTO tasks_new (
  id, project_id, title, description, template, requester_id, parent_id, from_id, stage, state,
  waiting_on_id, waiting_for, chase_from, claimed_as, due_at, result, created_at, updated_at,
  done_at, chase_notified_at, escalate_notified_at, wait_escalated_at, confidential, progress, returned_at, cancelled_at
)
SELECT
  id, project_id, title, '', template, requester_id, parent_id, from_id, stage, state,
  waiting_on_id, waiting_for, chase_from, claimed_as, due_at, result, created_at, updated_at,
  done_at, chase_notified_at, escalate_notified_at, wait_escalated_at, confidential, progress, returned_at, NULL
FROM tasks;

DROP TABLE tasks;
ALTER TABLE tasks_new RENAME TO tasks;

CREATE INDEX tasks_project ON tasks(project_id);
CREATE INDEX tasks_requester ON tasks(requester_id);
CREATE INDEX tasks_state ON tasks(state);
CREATE INDEX tasks_parent ON tasks(parent_id);
CREATE INDEX tasks_from ON tasks(from_id);

ALTER TABLE notices ADD COLUMN read_at TEXT;
ALTER TABLE tokens ADD COLUMN expires_at TEXT;

CREATE TABLE idempotency_keys (
  key TEXT PRIMARY KEY,
  member_id INTEGER NOT NULL REFERENCES members(id),
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  created_at TEXT NOT NULL
);
