CREATE TABLE members (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('human', 'agent')),
  name TEXT NOT NULL UNIQUE,
  owner_id INTEGER REFERENCES members(id),
  is_admin INTEGER NOT NULL DEFAULT 0,
  dingtalk_userid TEXT UNIQUE,
  oidc_sub TEXT UNIQUE,
  email TEXT NOT NULL DEFAULT '',
  disabled INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE TABLE tokens (
  id INTEGER PRIMARY KEY,
  member_id INTEGER NOT NULL REFERENCES members(id),
  hash TEXT NOT NULL UNIQUE,
  label TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  last_used_at TEXT
);

CREATE TABLE sessions (
  hash TEXT PRIMARY KEY,
  member_id INTEGER NOT NULL REFERENCES members(id),
  expires_at TEXT NOT NULL
);

CREATE TABLE projects (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  category TEXT NOT NULL DEFAULT '',
  owner_id INTEGER NOT NULL REFERENCES members(id),
  goal TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE templates (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  category TEXT NOT NULL DEFAULT '',
  stages TEXT NOT NULL,
  created_by INTEGER NOT NULL REFERENCES members(id),
  created_at TEXT NOT NULL,
  UNIQUE (name, category)
);

CREATE TABLE tasks (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id),
  title TEXT NOT NULL,
  template TEXT NOT NULL DEFAULT '',
  requester_id INTEGER NOT NULL REFERENCES members(id),
  parent_id INTEGER REFERENCES tasks(id),
  from_id INTEGER REFERENCES tasks(id),
  stage INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'waiting', 'done')),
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
  escalate_notified_at TEXT
);
CREATE INDEX tasks_project ON tasks(project_id);
CREATE INDEX tasks_requester ON tasks(requester_id);
CREATE INDEX tasks_state ON tasks(state);
CREATE INDEX tasks_parent ON tasks(parent_id);
CREATE INDEX tasks_from ON tasks(from_id);

CREATE TABLE stages (
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  idx INTEGER NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  assignee_id INTEGER NOT NULL REFERENCES members(id),
  result TEXT NOT NULL DEFAULT '',
  entered_at TEXT,
  spent_seconds INTEGER NOT NULL DEFAULT 0,
  sent_back INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (task_id, idx)
);
CREATE INDEX stages_assignee ON stages(assignee_id);

CREATE TABLE criteria (
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  idx INTEGER NOT NULL,
  text TEXT NOT NULL,
  checked_by INTEGER REFERENCES members(id),
  checked_at TEXT,
  PRIMARY KEY (task_id, idx)
);

CREATE TABLE deps (
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  depends_on_id INTEGER NOT NULL REFERENCES tasks(id),
  PRIMARY KEY (task_id, depends_on_id)
);
CREATE INDEX deps_depends_on ON deps(depends_on_id);

CREATE TABLE records (
  id INTEGER PRIMARY KEY,
  subject TEXT NOT NULL CHECK (subject IN ('task', 'project', 'template', 'member', 'config')),
  subject_id INTEGER NOT NULL,
  actor_id INTEGER NOT NULL REFERENCES members(id),
  subagent TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  from_stage INTEGER,
  to_stage INTEGER,
  content TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE INDEX records_subject ON records(subject, subject_id, at);
