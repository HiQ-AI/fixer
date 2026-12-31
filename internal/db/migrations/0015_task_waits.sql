CREATE TABLE task_waits (
  id INTEGER PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  on_member_id INTEGER REFERENCES members(id),
  what TEXT NOT NULL,
  blocking INTEGER NOT NULL DEFAULT 0,
  chase_from TEXT,
  chase_notified_at TEXT,
  asked_by_id INTEGER NOT NULL REFERENCES members(id),
  created_at TEXT NOT NULL,
  resolved_at TEXT,
  resolved_by_id INTEGER REFERENCES members(id),
  resolution TEXT NOT NULL DEFAULT ''
);
CREATE INDEX task_waits_open_task ON task_waits(task_id) WHERE resolved_at IS NULL;
CREATE INDEX task_waits_open_member ON task_waits(on_member_id) WHERE resolved_at IS NULL;

-- Backfill existing single-slot waiting tasks as blocking=1 so state/stats stay compatible.
INSERT INTO task_waits (task_id, on_member_id, what, blocking, chase_from, chase_notified_at, asked_by_id, created_at)
SELECT t.id, t.waiting_on_id,
       CASE WHEN trim(t.waiting_for) <> '' THEN t.waiting_for ELSE '等待回复' END,
       1,
       COALESCE(t.chase_from, t.updated_at),
       t.chase_notified_at,
       cs.assignee_id,
       COALESCE(
         (SELECT MAX(r.at) FROM records r WHERE r.subject = 'task' AND r.subject_id = t.id AND r.kind = 'waiting'),
         t.updated_at
       )
FROM tasks t
JOIN stages cs ON cs.task_id = t.id AND cs.idx = t.stage
WHERE t.state = 'waiting';
