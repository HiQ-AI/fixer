package core

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const taskSelect = `SELECT t.id, t.project_id, p.name, t.title, t.description, t.template, t.requester_id, r.name, t.parent_id, t.from_id, t.stage, t.state,
  t.waiting_on_id, COALESCE(w.name, ''), t.waiting_for, t.chase_from, t.next_check_at, t.claimed_as, t.due_at, t.result, t.confidential, t.progress, t.created_at, t.updated_at, t.done_at, t.returned_at, t.cancelled_at,
  (SELECT COUNT(*) FROM tasks c WHERE c.parent_id = t.id AND c.state = 'done'),
  (SELECT COUNT(*) FROM tasks c WHERE c.parent_id = t.id AND c.returned_at IS NOT NULL),
  (SELECT COUNT(*) FROM tasks c WHERE c.parent_id = t.id AND c.state IN ('open', 'waiting') AND c.returned_at IS NULL),
  (SELECT COUNT(*) FROM tasks c WHERE c.parent_id = t.id AND c.state <> 'cancelled')
FROM tasks t
JOIN projects p ON p.id = t.project_id
JOIN members r ON r.id = t.requester_id
JOIN stages cs ON cs.task_id = t.id AND cs.idx = t.stage
LEFT JOIN members w ON w.id = t.waiting_on_id
WHERE `

func (s *Service) loadTasks(ctx context.Context, q querier, where string, args ...any) ([]Task, error) {
	rows, err := q.QueryContext(ctx, taskSelect+where, args...)
	if err != nil {
		return nil, err
	}
	tasks := []Task{}
	index := map[int64]int{}
	for rows.Next() {
		var t Task
		var waitingOn, parent, from, progress sql.NullInt64
		var chaseFrom, nextCheck, due, done, returned, cancelled sql.NullString
		var created, updated string
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Project, &t.Title, &t.Description, &t.Template, &t.RequesterID, &t.Requester, &parent, &from, &t.Stage, &t.State,
			&waitingOn, &t.WaitingOn, &t.WaitingFor, &chaseFrom, &nextCheck, &t.ClaimedAs, &due, &t.Result, &t.Confidential, &progress, &created, &updated, &done, &returned, &cancelled,
			&t.ChildrenDone, &t.ChildrenReturned, &t.ChildrenOpen, &t.ChildrenTotal); err != nil {
			rows.Close()
			return nil, err
		}
		t.Ref = s.Ref(t.ID)
		if waitingOn.Valid {
			t.WaitingOnID = &waitingOn.Int64
		}
		if progress.Valid {
			p := int(progress.Int64)
			t.Progress = &p
		}
		if parent.Valid {
			t.ParentID = &parent.Int64
			t.ParentRef = s.Ref(parent.Int64)
		}
		if from.Valid {
			t.FromID = &from.Int64
			t.FromRef = s.Ref(from.Int64)
		}
		t.ChaseFrom = parseNullTS(chaseFrom)
		if t.State == "waiting" && t.ChaseFrom != nil {
			at := t.ChaseFrom.Add(ChaseAfter)
			t.ChaseAt = &at
		}
		if t.State == "open" {
			t.NextCheckAt = parseNullTS(nextCheck)
		}
		t.DueAt = parseNullTS(due)
		t.DoneAt = parseNullTS(done)
		t.ReturnedAt = parseNullTS(returned)
		t.CancelledAt = parseNullTS(cancelled)
		t.CreatedAt = parseTS(created)
		t.UpdatedAt = parseTS(updated)
		t.DependsOn = []string{}
		t.Criteria = []Criterion{}
		index[t.ID] = len(tasks)
		tasks = append(tasks, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return tasks, nil
	}
	ids := make([]string, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, strconv.FormatInt(t.ID, 10))
	}
	in := strings.Join(ids, ",")
	err = eachRow(ctx, q, `SELECT s.task_id, s.idx, s.name, s.assignee_id, m.name, m.kind, s.result, s.entered_at, s.spent_seconds, s.sent_back
FROM stages s JOIN members m ON m.id = s.assignee_id WHERE s.task_id IN (`+in+`) ORDER BY s.task_id, s.idx`, func(rows *sql.Rows) error {
		var taskID int64
		var st Stage
		var entered sql.NullString
		if err := rows.Scan(&taskID, &st.Idx, &st.Name, &st.AssigneeID, &st.Assignee, &st.AssigneeKind, &st.Result, &entered, &st.SpentSeconds, &st.SentBack); err != nil {
			return err
		}
		st.EnteredAt = parseNullTS(entered)
		t := &tasks[index[taskID]]
		t.Stages = append(t.Stages, st)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = eachRow(ctx, q, `SELECT d.task_id, d.depends_on_id, dt.state FROM deps d JOIN tasks dt ON dt.id = d.depends_on_id WHERE d.task_id IN (`+in+`) ORDER BY d.depends_on_id`, func(rows *sql.Rows) error {
		var taskID, dep int64
		var state string
		if err := rows.Scan(&taskID, &dep, &state); err != nil {
			return err
		}
		t := &tasks[index[taskID]]
		t.DependsOn = append(t.DependsOn, s.Ref(dep))
		if state != "done" && state != "cancelled" {
			t.Blocked = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = eachRow(ctx, q, `SELECT c.task_id, c.idx, c.text, COALESCE(m.name, ''), c.checked_at FROM criteria c LEFT JOIN members m ON m.id = c.checked_by WHERE c.task_id IN (`+in+`) ORDER BY c.task_id, c.idx`, func(rows *sql.Rows) error {
		var taskID int64
		var c Criterion
		var at sql.NullString
		if err := rows.Scan(&taskID, &c.Idx, &c.Text, &c.CheckedBy, &at); err != nil {
			return err
		}
		c.CheckedAt = parseNullTS(at)
		c.Checked = c.CheckedAt != nil
		t := &tasks[index[taskID]]
		t.Criteria = append(t.Criteria, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.loadOpenWaits(ctx, q, ids, index, tasks); err != nil {
		return nil, err
	}
	for i := range tasks {
		t := &tasks[i]
		cur := t.Stages[t.Stage]
		t.StageName = cur.Name
		t.AssigneeID = cur.AssigneeID
		t.Assignee = cur.Assignee
	}
	return tasks, nil
}

func eachRow(ctx context.Context, q querier, query string, fn func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Service) getTask(ctx context.Context, q querier, id int64) (Task, error) {
	ts, err := s.loadTasks(ctx, q, `t.id = ?`, id)
	if err != nil {
		return Task{}, err
	}
	if len(ts) == 0 {
		return Task{}, NotFound("任务不存在：%s", s.Ref(id))
	}
	return ts[0], nil
}

func (s *Service) parseDue(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", v, s.Loc); err == nil {
		end := t.Add(24*time.Hour - time.Second)
		return &end, nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", v, s.Loc); err == nil {
		return &t, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t, nil
	}
	return nil, BadRequest("invalid_due", "截止时间格式无效：%s（用 2006-01-02 或 2006-01-02 15:04）", v)
}

type StageInput struct {
	Name string `json:"name"`
	Who  string `json:"who"`
}

type NewTaskInput struct {
	Project        string            `json:"project"`
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	To             string            `json:"to"`
	Stages         []StageInput      `json:"stages"`
	Template       string            `json:"template"`
	Who            map[string]string `json:"who"`
	After          []string          `json:"after"`
	Parent         string            `json:"parent"`
	From           string            `json:"from"`
	AC             []string          `json:"ac"`
	Due            string            `json:"due"`
	Confidential   bool              `json:"confidential"`
	IdempotencyKey string            `json:"-"`
}

func (s *Service) NewTask(ctx context.Context, a Actor, in NewTaskInput) (Task, []Notice, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return Task{}, nil, BadRequest("invalid_title", "标题不能为空")
	}
	due, err := s.parseDue(in.Due)
	if err != nil {
		return Task{}, nil, err
	}
	modes := 0
	for _, set := range []bool{in.To != "", len(in.Stages) > 0, in.Template != ""} {
		if set {
			modes++
		}
	}
	if modes > 1 {
		return Task{}, nil, BadRequest("invalid_stages", "--to、--stages、--template 只能用一个")
	}
	if in.Template == "" && len(in.Who) > 0 {
		return Task{}, nil, BadRequest("invalid_stages", "--who 需要配合 --template")
	}
	after, err := s.parseRefs(in.After)
	if err != nil {
		return Task{}, nil, err
	}
	var parentID, fromID *int64
	for _, x := range []struct {
		ref string
		dst **int64
	}{{in.Parent, &parentID}, {in.From, &fromID}} {
		if x.ref == "" {
			continue
		}
		id, err := s.ParseRef(x.ref)
		if err != nil {
			return Task{}, nil, err
		}
		*x.dst = &id
	}
	acs := cleanCriteria(in.AC)
	var task Task
	var notices []Notice
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if idemKey != "" {
			var existingID, ownerID int64
			err := tx.QueryRowContext(ctx, `SELECT task_id, member_id FROM idempotency_keys WHERE key = ?`, idemKey).Scan(&existingID, &ownerID)
			if err == nil {
				if ownerID != a.ID {
					return Conflict("idempotency_conflict", "Idempotency-Key 已被其他成员使用")
				}
				task, err = s.getTask(ctx, tx, existingID)
				return err
			}
			if !isNoRows(err) {
				return err
			}
		}
		p, err := projectByRef(ctx, tx, in.Project)
		if err != nil {
			return err
		}
		stages, err := resolveStages(ctx, tx, a, in, p)
		if err != nil {
			return err
		}
		assignees := make([]Member, len(stages))
		for i, st := range stages {
			m, err := assignableMemberByName(ctx, tx, st.Who)
			if err != nil {
				return err
			}
			assignees[i] = m
		}
		linked := append([]int64{}, after...)
		if parentID != nil {
			linked = append(linked, *parentID)
		}
		if fromID != nil {
			linked = append(linked, *fromID)
		}
		for _, id := range linked {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE id = ?`, id).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return NotFound("任务不存在：%s", s.Ref(id))
			}
		}
		n := ts(now())
		res, err := tx.ExecContext(ctx, `INSERT INTO tasks (project_id, title, description, template, requester_id, parent_id, from_id, stage, state, due_at, confidential, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, 0, 'open', ?, ?, ?, ?)`,
			p.ID, in.Title, strings.TrimSpace(in.Description), in.Template, a.ID, parentID, fromID, nullTS(due), in.Confidential, n, n)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if idemKey != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency_keys (key, member_id, task_id, created_at) VALUES (?, ?, ?, ?)`, idemKey, a.ID, id, n); err != nil {
				return err
			}
		}
		var trail []string
		for i, st := range stages {
			var entered any
			if i == 0 {
				entered = n
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO stages (task_id, idx, name, assignee_id, entered_at) VALUES (?, ?, ?, ?, ?)`, id, i, st.Name, assignees[i].ID, entered); err != nil {
				return err
			}
			if st.Name != "" {
				trail = append(trail, st.Name+":"+assignees[i].Name)
			} else {
				trail = append(trail, assignees[i].Name)
			}
		}
		if err := insertCriteria(ctx, tx, id, acs); err != nil {
			return err
		}
		for _, dep := range after {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO deps (task_id, depends_on_id) VALUES (?, ?)`, id, dep); err != nil {
				return err
			}
		}
		parts := []string{in.Title, strings.Join(trail, " → ")}
		if len(after) > 0 {
			parts = append(parts, "依赖 "+s.refs(after))
		}
		if parentID != nil {
			parts = append(parts, "父任务 "+s.Ref(*parentID))
		}
		if fromID != nil {
			parts = append(parts, "发现于 "+s.Ref(*fromID))
		}
		if len(acs) > 0 {
			parts = append(parts, "验收条件 "+strconv.Itoa(len(acs))+" 条")
		}
		if due != nil {
			parts = append(parts, "截止 "+due.In(s.Loc).Format("2006-01-02 15:04"))
		}
		if in.Confidential {
			parts = append(parts, "保密")
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: id, kind: "created", to: intp(0), content: strings.Join(parts, "｜")}); err != nil {
			return err
		}
		task, err = s.getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		if parentID != nil && len(assignees) > 0 {
			ws, werr := s.parentDuplicateWarnings(ctx, tx, a, *parentID, id, assignees[0])
			if werr != nil {
				return werr
			}
			task.Warnings = ws
		}
		if !task.Blocked {
			notices = turnNotice(task, assignees[0], a, "")
		}
		if err := saveNotices(ctx, tx, notices); err != nil {
			return err
		}
		return nil
	})
	return task, notices, err
}

func resolveStages(ctx context.Context, tx *sql.Tx, a Actor, in NewTaskInput, p Project) ([]StageInput, error) {
	switch {
	case in.Template != "":
		tpl, err := templateFor(ctx, tx, in.Template, p.Category)
		if err != nil {
			return nil, err
		}
		var stages []StageInput
		var missing []string
		for _, name := range tpl.Stages {
			who := in.Who[name]
			if who == "" {
				missing = append(missing, name)
			}
			stages = append(stages, StageInput{Name: name, Who: who})
		}
		for name := range in.Who {
			if !contains(tpl.Stages, name) {
				return nil, BadRequest("invalid_stages", "模板 %s 没有环节：%s", tpl.Name, name)
			}
		}
		if len(missing) > 0 {
			return nil, BadRequest("missing_assignee", "这些环节没有负责人：%s", strings.Join(missing, "、"))
		}
		return stages, nil
	case len(in.Stages) > 0:
		names := make([]string, len(in.Stages))
		var missing []string
		for i, st := range in.Stages {
			names[i] = st.Name
			if st.Who == "" {
				missing = append(missing, st.Name)
			}
		}
		if err := checkStageNames(names); err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			return nil, BadRequest("missing_assignee", "这些环节没有负责人：%s", strings.Join(missing, "、"))
		}
		return in.Stages, nil
	default:
		who := in.To
		if who == "" {
			who = a.Name
		}
		return []StageInput{{Name: "", Who: who}}, nil
	}
}

func (s *Service) refs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = s.Ref(id)
	}
	return strings.Join(parts, " ")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func turnNotice(t Task, to Member, from Actor, body string) []Notice {
	if to.ID == from.ID || to.Disabled {
		return nil
	}
	kind := "turn"
	if strings.Contains(t.StageName, "验收") {
		kind = "accept"
	}
	return []Notice{{To: to, Kind: kind, TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: from.Name, Body: body, Confidential: t.Confidential}}
}

func (s *Service) mutate(ctx context.Context, a Actor, id int64, fn func(tx *sql.Tx, t *Task) ([]Notice, error)) (Task, []Notice, error) {
	var task Task
	var notices []Notice
	err := s.tx(ctx, func(tx *sql.Tx) error {
		t, err := s.getTask(ctx, tx, id)
		if err != nil {
			return err
		}
		notices, err = fn(tx, &t)
		if err != nil {
			return err
		}
		if err := saveNotices(ctx, tx, notices); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at = ? WHERE id = ?`, ts(now()), id); err != nil {
			return err
		}
		task, err = s.getTask(ctx, tx, id)
		return err
	})
	return task, notices, err
}

func (s *Service) control(ctx context.Context, a Actor, id int64, fn func(tx *sql.Tx, t *Task) ([]Notice, error)) (Task, []Notice, error) {
	return s.mutate(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := requireControl(ctx, tx, a, t); err != nil {
			return nil, err
		}
		return fn(tx, t)
	})
}

func requireControl(ctx context.Context, q querier, a Actor, t *Task) error {
	if a.IsAdmin || a.ID == t.AssigneeID || a.ID == t.RequesterID {
		return nil
	}
	contacts := []string{t.Assignee + "（负责人）"}
	if t.RequesterID != t.AssigneeID {
		contacts = append(contacts, t.Requester+"（发起人）")
	}
	for _, id := range []int64{t.AssigneeID, t.RequesterID} {
		m, err := memberOf(ctx, q, id)
		if err != nil {
			return err
		}
		if m.Kind != "agent" || m.OwnerID == nil {
			continue
		}
		if *m.OwnerID == a.ID {
			return nil
		}
		if c := m.Owner + "（" + m.Name + " 的归属人）"; !contains(contacts, c) {
			contacts = append(contacts, c)
		}
	}
	return Forbidden("任务 %s 当前在 %s 名下，你不能改它的状态；可以找 %s 或管理员", t.Ref, t.Assignee, strings.Join(contacts, "、"))
}

func leaveStage(ctx context.Context, tx *sql.Tx, t *Task, idx int) error {
	st := t.Stages[idx]
	if st.EnteredAt == nil {
		return nil
	}
	spent := int64(now().Sub(*st.EnteredAt).Seconds())
	_, err := tx.ExecContext(ctx, `UPDATE stages SET entered_at = NULL, spent_seconds = spent_seconds + ? WHERE task_id = ? AND idx = ?`, spent, t.ID, idx)
	return err
}

func enterStage(ctx context.Context, tx *sql.Tx, t *Task, idx int) error {
	if _, err := tx.ExecContext(ctx, `UPDATE stages SET entered_at = ? WHERE task_id = ? AND idx = ?`, ts(now()), t.ID, idx); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE tasks SET stage = ?, state = 'open', waiting_on_id = NULL, waiting_for = '', chase_from = NULL, next_check_at = NULL, claimed_as = '', returned_at = NULL WHERE id = ?`, idx, t.ID)
	return err
}

func (s *Service) requireOpen(t *Task) error {
	if t.State == "done" {
		return BadRequest("task_done", "任务 %s 已完成", t.Ref)
	}
	if t.State == "cancelled" {
		return BadRequest("task_cancelled", "任务 %s 已作废", t.Ref)
	}
	return nil
}

func (s *Service) requireChildrenDone(ctx context.Context, tx *sql.Tx, t *Task) error {
	if t.ChildrenOpen == 0 {
		return nil
	}
	open, err := s.loadTasks(ctx, tx, `t.parent_id = ? AND t.state IN ('open', 'waiting') AND t.returned_at IS NULL ORDER BY t.id`, t.ID)
	if err != nil {
		return err
	}
	parts := make([]string, len(open))
	for i, c := range open {
		parts[i] = c.Ref + " " + c.Label() + "（" + c.Assignee + "）"
	}
	return BadRequest("children_open", "子任务还没完成：%s", strings.Join(parts, "；"))
}

func openCriteria(t *Task) []string {
	var open []string
	for _, c := range t.Criteria {
		if !c.Checked {
			open = append(open, strconv.Itoa(c.Idx)+". "+c.Text)
		}
	}
	return open
}

func requireCriteria(t *Task) error {
	open := openCriteria(t)
	if len(open) == 0 {
		return nil
	}
	var checks []string
	for _, c := range t.Criteria {
		if !c.Checked {
			checks = append(checks, fmt.Sprintf("fixer check %s %d", t.Ref, c.Idx))
		}
	}
	return BadRequest("criteria_open", "验收条件没勾完：%s\n逐条确认满足后执行：\n%s\n确实做不到就执行 fixer return %s \"缺什么、谁能定\"", strings.Join(open, "；"), strings.Join(checks, "\n"), t.Ref)
}

func memberOf(ctx context.Context, q querier, id int64) (Member, error) {
	return getMember(ctx, q, `m.id = ?`, id)
}

func (s *Service) Pass(ctx context.Context, a Actor, id int64, result, to string) (Task, []Notice, error) {
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		if err := s.requireChildrenDone(ctx, tx, t); err != nil {
			return nil, err
		}
		cur := t.Stage
		last := cur == len(t.Stages)-1
		if last {
			if to != "" {
				return nil, BadRequest("last_stage", "已是最后一个环节，没有下一环节可交")
			}
			if err := requireCriteria(t); err != nil {
				return nil, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stages SET result = ? WHERE task_id = ? AND idx = ?`, result, t.ID, cur); err != nil {
			return nil, err
		}
		if err := leaveStage(ctx, tx, t, cur); err != nil {
			return nil, err
		}
		if last {
			return s.finish(ctx, tx, a, t, result, intp(cur), false)
		}
		next := cur + 1
		assignee, err := memberOf(ctx, tx, t.Stages[next].AssigneeID)
		if err != nil {
			return nil, err
		}
		content := result
		if to != "" {
			m, err := assignableMemberByName(ctx, tx, to)
			if err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE stages SET assignee_id = ? WHERE task_id = ? AND idx = ?`, m.ID, t.ID, next); err != nil {
				return nil, err
			}
			if m.ID != assignee.ID {
				content = strings.TrimPrefix(result+"｜下一环节改由 "+m.Name, "｜")
			}
			assignee = m
		}
		if err := enterStage(ctx, tx, t, next); err != nil {
			return nil, err
		}
		if err := closeOpenWaits(ctx, tx, t.ID, a.ID, "已交接至下一环节"); err != nil {
			return nil, err
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "passed", from: intp(cur), to: intp(next), content: content}); err != nil {
			return nil, err
		}
		nt, err := s.getTask(ctx, tx, t.ID)
		if err != nil {
			return nil, err
		}
		if nt.Blocked {
			return nil, nil
		}
		return turnNotice(nt, assignee, a, result), nil
	})
}

func (s *Service) finish(ctx context.Context, tx *sql.Tx, a Actor, t *Task, result string, from *int, returned bool) ([]Notice, error) {
	n := ts(now())
	kind, word, noticeKind := "concluded", " 已完成", "finished"
	if result == "" {
		kind = "closed"
	}
	var returnedAt any
	if returned {
		kind, word, noticeKind, returnedAt = "returned", " 已交回", "returned", n
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = 'done', result = ?, done_at = ?, returned_at = ?, waiting_on_id = NULL, waiting_for = '', chase_from = NULL, next_check_at = NULL WHERE id = ?`, result, n, returnedAt, t.ID); err != nil {
		return nil, err
	}
	if err := closeOpenWaits(ctx, tx, t.ID, a.ID, "任务已结束"); err != nil {
		return nil, err
	}
	if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: kind, from: from, content: result}); err != nil {
		return nil, err
	}
	notices, err := s.wake(ctx, tx, a, t, word, `(t.id IN (SELECT task_id FROM deps WHERE depends_on_id = ?) OR t.id = ?)`, t.ID, nullID(t.ParentID))
	if err != nil {
		return nil, err
	}
	if t.RequesterID == a.ID {
		return notices, nil
	}
	for _, n := range notices {
		if n.To.ID == t.RequesterID {
			return notices, nil
		}
	}
	r, err := memberOf(ctx, tx, t.RequesterID)
	if err != nil || r.Disabled {
		return notices, err
	}
	return append(notices, Notice{To: r, Kind: noticeKind, TaskID: t.ID, Ref: t.Ref, Title: t.Title, From: a.Name, Body: result, Confidential: t.Confidential}), nil
}

func (s *Service) wake(ctx context.Context, tx *sql.Tx, a Actor, src *Task, word, where string, args ...any) ([]Notice, error) {
	woken, err := s.loadTasks(ctx, tx, `t.state = 'open' AND `+where, args...)
	if err != nil {
		return nil, err
	}
	var notices []Notice
	for _, u := range woken {
		if u.Blocked || u.ChildrenOpen > 0 {
			continue
		}
		m, err := memberOf(ctx, tx, u.AssigneeID)
		if err != nil {
			return nil, err
		}
		title := src.Title
		if src.Confidential {
			v, err := viewerFrom(ctx, tx, Actor{Member: m})
			if err != nil {
				return nil, err
			}
			if !v.sees(src) {
				title = HiddenNoticeTitle
			}
		}
		notices = append(notices, turnNotice(u, m, a, src.Ref+" "+title+word)...)
	}
	return notices, nil
}

func returnText(t *Task, reason string) string {
	if open := openCriteria(t); len(open) > 0 {
		return reason + "｜未满足：" + strings.Join(open, "；")
	}
	return reason
}

func (s *Service) Return(ctx context.Context, a Actor, id int64, reason string) (Task, []Notice, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Task{}, nil, BadRequest("reason_required", "交回要写清缺什么、谁能定")
	}
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		text := returnText(t, reason)
		if a.ID == t.RequesterID || t.AssigneeID == t.RequesterID {
			if _, err := tx.ExecContext(ctx, `UPDATE stages SET result = ? WHERE task_id = ? AND idx = ?`, text, t.ID, t.Stage); err != nil {
				return nil, err
			}
			if err := leaveStage(ctx, tx, t, t.Stage); err != nil {
				return nil, err
			}
			return s.finish(ctx, tx, a, t, text, intp(t.Stage), true)
		}
		r, err := memberOf(ctx, tx, t.RequesterID)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stages SET assignee_id = ? WHERE task_id = ? AND idx = ?`, r.ID, t.ID, t.Stage); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = 'open', waiting_on_id = NULL, waiting_for = '', chase_from = NULL, next_check_at = NULL, claimed_as = '', returned_at = ? WHERE id = ?`, ts(now()), t.ID); err != nil {
			return nil, err
		}
		if err := closeOpenWaits(ctx, tx, t.ID, a.ID, "任务已交回"); err != nil {
			return nil, err
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "returned", to: intp(t.Stage), content: text + "｜交回 " + r.Name}); err != nil {
			return nil, err
		}
		var notices []Notice
		if t.ParentID != nil {
			if notices, err = s.wake(ctx, tx, a, t, " 已交回", `t.id = ?`, *t.ParentID); err != nil {
				return nil, err
			}
		}
		if r.Disabled {
			return notices, nil
		}
		return append(notices, Notice{To: r, Kind: "returned", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: a.Name, Body: text, Confidential: t.Confidential}), nil
	})
}

func nullID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func (s *Service) Done(ctx context.Context, a Actor, id int64, result string) (Task, []Notice, error) {
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		if err := s.requireChildrenDone(ctx, tx, t); err != nil {
			return nil, err
		}
		if err := requireCriteria(t); err != nil {
			return nil, err
		}
		if result != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE stages SET result = ? WHERE task_id = ? AND idx = ?`, result, t.ID, t.Stage); err != nil {
				return nil, err
			}
		}
		if err := leaveStage(ctx, tx, t, t.Stage); err != nil {
			return nil, err
		}
		return s.finish(ctx, tx, a, t, result, intp(t.Stage), false)
	})
}

func (s *Service) Check(ctx context.Context, a Actor, id int64, idx int, undo bool) (Task, []Notice, error) {
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if idx < 1 || idx > len(t.Criteria) {
			return nil, BadRequest("invalid_criterion", "任务 %s 没有第 %d 条验收条件", t.Ref, idx)
		}
		c := t.Criteria[idx-1]
		if c.Checked != undo {
			return nil, nil
		}
		by, at, content := any(a.ID), any(ts(now())), "✓ "+strconv.Itoa(idx)+". "+c.Text
		if undo {
			by, at, content = nil, nil, "取消 ✓ "+strconv.Itoa(idx)+". "+c.Text
		}
		if _, err := tx.ExecContext(ctx, `UPDATE criteria SET checked_by = ?, checked_at = ? WHERE task_id = ? AND idx = ?`, by, at, t.ID, idx); err != nil {
			return nil, err
		}
		return nil, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "checked", content: content})
	})
}

func (s *Service) Reject(ctx context.Context, a Actor, id int64, reason, toStage string) (Task, []Notice, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Task{}, nil, BadRequest("reason_required", "退回需要写原因")
	}
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		cur := t.Stage
		target := -1
		if toStage == "" {
			if cur == 0 {
				return nil, BadRequest("no_prev_stage", "已是第一个环节，没有上一环节可退")
			}
			target = cur - 1
		} else {
			for i := 0; i < cur; i++ {
				if t.Stages[i].Name == toStage {
					target = i
				}
			}
			if target < 0 {
				return nil, BadRequest("invalid_stage", "当前环节之前没有环节：%s", toStage)
			}
		}
		if err := leaveStage(ctx, tx, t, cur); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stages SET sent_back = sent_back + 1 WHERE task_id = ? AND idx = ?`, t.ID, target); err != nil {
			return nil, err
		}
		if err := enterStage(ctx, tx, t, target); err != nil {
			return nil, err
		}
		if err := closeOpenWaits(ctx, tx, t.ID, a.ID, "已退回上一环节"); err != nil {
			return nil, err
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "sent_back", from: intp(cur), to: intp(target), content: reason}); err != nil {
			return nil, err
		}
		nt, err := s.getTask(ctx, tx, t.ID)
		if err != nil {
			return nil, err
		}
		m, err := memberOf(ctx, tx, nt.AssigneeID)
		if err != nil {
			return nil, err
		}
		if m.ID == a.ID || m.Disabled {
			return nil, nil
		}
		return []Notice{{To: m, Kind: "sent_back", TaskID: nt.ID, Ref: nt.Ref, Title: nt.Label(), From: a.Name, Body: reason, Confidential: nt.Confidential}}, nil
	})
}

func (s *Service) chaseFrom(next string) (time.Time, string, error) {
	at, err := s.parseDue(next)
	if err != nil || at == nil {
		return now(), "", err
	}
	return at.Add(-ChaseAfter), "｜回查 " + at.In(s.Loc).Format("2006-01-02 15:04"), nil
}

func WaitText(t Task) string {
	if t.WaitingOn == "" {
		return "等 " + t.WaitingFor
	}
	return "等 " + t.WaitingOn + "：" + t.WaitingFor
}

func (s *Service) Wait(ctx context.Context, a Actor, id int64, on, what, next string) (Task, []Notice, error) {
	return s.WaitWithOpts(ctx, a, id, WaitInput{On: on, What: what, Next: next, Blocking: true})
}

func (s *Service) WaitWithOpts(ctx context.Context, a Actor, id int64, in WaitInput) (Task, []Notice, error) {
	what := strings.TrimSpace(in.What)
	if what == "" {
		return Task{}, nil, BadRequest("reason_required", "要写清在等什么")
	}
	from, note, err := s.chaseFrom(in.Next)
	if err != nil {
		return Task{}, nil, err
	}
	var warnings []string
	task, notices, err := s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		on := strings.TrimSpace(in.On)
		var onID *int64
		var notices []Notice
		if on != "" {
			m, err := assignableMemberByName(ctx, tx, on)
			if err != nil {
				return nil, err
			}
			if m.ID == t.AssigneeID {
				return nil, BadRequest("self_wait", "不能等待当前负责人自己（%s）", m.Name)
			}
			onID, on = &m.ID, m.Name
			if m.ID != a.ID && !m.Disabled {
				notices = []Notice{{To: m, Kind: "awaited", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: a.Name, Body: what, Confidential: t.Confidential}}
			}
		}
		var waitID int64
		recBody := formatWaitLabel(on, what) + note
		if in.Blocking {
			recBody += "｜锁单"
		}
		if in.ReplaceID != nil {
			var existingTask int64
			err := tx.QueryRowContext(ctx, `SELECT task_id FROM task_waits WHERE id = ? AND resolved_at IS NULL`, *in.ReplaceID).Scan(&existingTask)
			if isNoRows(err) || (err == nil && existingTask != t.ID) {
				return nil, BadRequest("wait_not_found", "待回项 %s 不存在或已关闭", waitRef(*in.ReplaceID))
			}
			if err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE task_waits SET on_member_id = ?, what = ?, blocking = ?, chase_from = ?, chase_notified_at = NULL, asked_by_id = ? WHERE id = ?`,
				nullID(onID), what, boolInt(in.Blocking), ts(from), a.ID, *in.ReplaceID); err != nil {
				return nil, err
			}
			waitID = *in.ReplaceID
			recBody = waitRef(waitID) + " 已更新：" + recBody
		} else {
			if onID != nil {
				for _, ew := range t.Waits {
					if ew.OnMemberID != nil && *ew.OnMemberID == *onID {
						warnings = append(warnings, fmt.Sprintf("本单已有给 @%s 的未闭环待回项 %s；如为更新同一审批/请求，下次可直接传 --replace %d 原位刷新", on, waitRef(ew.ID), ew.ID))
						break
					}
				}
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO task_waits (task_id, on_member_id, what, blocking, chase_from, asked_by_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				t.ID, nullID(onID), what, boolInt(in.Blocking), ts(from), a.ID, ts(now()))
			if err != nil {
				return nil, err
			}
			waitID, err = res.LastInsertId()
			if err != nil {
				return nil, err
			}
			recBody = waitRef(waitID) + " " + recBody
		}
		if err := syncLegacyWait(ctx, tx, t.ID); err != nil {
			return nil, err
		}
		return notices, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "waiting", content: recBody})
	})
	if err == nil {
		task.Warnings = warnings
	}
	return task, notices, err
}

func (s *Service) Log(ctx context.Context, a Actor, id int64, content, next string, progress *int) (Task, []Notice, error) {
	return s.LogWithOpts(ctx, a, id, LogInput{Content: content, Next: next, Progress: progress})
}

func (s *Service) LogWithOpts(ctx context.Context, a Actor, id int64, in LogInput) (Task, []Notice, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" {
		return Task{}, nil, BadRequest("content_required", "记录内容不能为空")
	}
	if in.Progress != nil && (*in.Progress < 0 || *in.Progress > 100) {
		return Task{}, nil, BadRequest("invalid_progress", "进度在 0 到 100 之间")
	}
	var nextAt *time.Time
	var err error
	if strings.TrimSpace(in.Next) != "" {
		nextAt, err = s.parseDue(in.Next)
		if err != nil {
			return Task{}, nil, err
		}
	}
	from := now()
	var note string
	if nextAt != nil {
		from = nextAt.Add(-ChaseAfter)
		note = "｜回查 " + nextAt.In(s.Loc).Format("2006-01-02 15:04")
	}
	var warnings []string
	task, notices, err := s.mutate(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		v, err := viewerFrom(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		if !v.sees(t) {
			return nil, Forbidden("保密任务只有参与人、其归属人或管理员可查看和记录")
		}
		setOpenNext := false
		if nextAt != nil {
			switch {
			case t.State == "waiting" && a.ID == t.AssigneeID:
			case t.State == "open" && a.ID == t.RequesterID:
				setOpenNext = true
			case t.State == "waiting":
				return nil, BadRequest("not_waiting", "只有负责人能给等待中的任务设回查时间")
			case t.State == "open":
				return nil, BadRequest("not_requester", "只有发起人能给进行中的任务设回查时间")
			default:
				return nil, BadRequest("not_waiting", "已结束的任务不能设回查时间")
			}
		}
		if in.Progress != nil {
			if err := requireControl(ctx, tx, a, t); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET progress = ? WHERE id = ?`, *in.Progress, t.ID); err != nil {
				return nil, err
			}
			note += "｜进度 " + strconv.Itoa(*in.Progress) + "%"
		}
		if setOpenNext {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET next_check_at = ? WHERE id = ?`, ts(*nextAt), t.ID); err != nil {
				return nil, err
			}
		}
		// Resolve matching open wait (explicit --wait or single open wait on actor).
		var notices []Notice
		notified := map[int64]bool{}
		answeredWait := false
		var targetWait *TaskWait
		if in.WaitID != nil {
			for i := range t.Waits {
				if t.Waits[i].ID == *in.WaitID {
					targetWait = &t.Waits[i]
					break
				}
			}
			if targetWait == nil {
				return nil, BadRequest("wait_not_found", "待回项 %s 不存在或已关闭", waitRef(*in.WaitID))
			}
			allowed := a.IsAdmin || a.ID == targetWait.AskedByID || a.ID == t.AssigneeID || a.ID == t.RequesterID
			if !allowed && targetWait.OnMemberID != nil {
				allowed = a.ID == *targetWait.OnMemberID || v.owners[*targetWait.OnMemberID] == a.ID
			}
			if !allowed {
				return nil, Forbidden("只有待回对象、发起人、负责人、其归属人或管理员可关闭待回项 %s", waitRef(*in.WaitID))
			}
		} else if t.State != "done" && t.State != "cancelled" {
			var mine []*TaskWait
			for i := range t.Waits {
				if t.Waits[i].OnMemberID != nil && *t.Waits[i].OnMemberID == a.ID {
					mine = append(mine, &t.Waits[i])
				}
			}
			if len(mine) == 1 {
				targetWait = mine[0]
			} else if len(mine) > 1 {
				var ids []string
				for _, mw := range mine {
					ids = append(ids, waitRef(mw.ID))
				}
				warnings = append(warnings, fmt.Sprintf("你在本单有 %d 条待回项（%s），请加 --wait <id> 指定答复哪一条", len(mine), strings.Join(ids, "、")))
			}
		}
		if targetWait != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE task_waits SET resolved_at = ?, resolved_by_id = ?, resolution = ? WHERE id = ?`,
				ts(now()), a.ID, content, targetWait.ID); err != nil {
				return nil, err
			}
			if err := syncLegacyWait(ctx, tx, t.ID); err != nil {
				return nil, err
			}
			note += "｜答复 " + waitRef(targetWait.ID)
			answeredWait = true
			if targetWait.AskedByID != a.ID {
				askedBy, err := memberOf(ctx, tx, targetWait.AskedByID)
				if err != nil {
					return nil, err
				}
				if !askedBy.Disabled {
					notices = append(notices, Notice{To: askedBy, Kind: "wait_answered", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: a.Name, Body: content, Confidential: t.Confidential})
					notified[askedBy.ID] = true
				}
			}
		}
		kind := "progress"
		switch {
		case t.State == "done":
		case answeredWait:
			kind = "contacted"
		case setOpenNext:
			// Setting next_check_at on an open task defers escalation without re-chasing.
		case a.ID != t.AssigneeID:
			since := now().Add(-ChaseAfter)
			if ea := t.Stages[t.Stage].EnteredAt; ea != nil && ea.After(since) {
				since = *ea
			}
			var recent int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE subject = 'task' AND subject_id = ? AND kind = 'contacted' AND actor_id = ? AND at >= ?`, t.ID, a.ID, ts(since)).Scan(&recent); err != nil {
				return nil, err
			}
			if recent > 0 {
				break
			}
			kind = "contacted"
			m, err := memberOf(ctx, tx, t.AssigneeID)
			if err != nil {
				return nil, err
			}
			if !m.Disabled {
				notices = append(notices, Notice{To: m, Kind: "chased", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: a.Name, Body: content, Confidential: t.Confidential})
				notified[m.ID] = true
			}
		case t.State == "waiting":
			kind = "contacted"
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET chase_from = ?, chase_notified_at = NULL WHERE id = ?`, ts(from), t.ID); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE task_waits SET chase_from = ?, chase_notified_at = NULL WHERE task_id = ? AND resolved_at IS NULL AND blocking = 1`, ts(from), t.ID); err != nil {
				return nil, err
			}
		case t.State == "open":
			if t.NextCheckAt != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE tasks SET next_check_at = NULL WHERE id = ?`, t.ID); err != nil {
					return nil, err
				}
			}
		}
		// Resolve @mentions (bypasses chase dedup; enforces confidential participant boundary).
		mentioned, err := resolveMentionedMembers(ctx, tx, in.Mentions, content)
		if err != nil {
			return nil, err
		}
		for _, m := range mentioned {
			if t.Confidential {
				mv, err := viewerFrom(ctx, tx, Actor{Member: m})
				if err != nil {
					return nil, err
				}
				if !mv.sees(t) {
					return nil, Forbidden("保密任务不能 @ 非参与人：%s", m.Name)
				}
			}
			if m.ID == a.ID || notified[m.ID] || m.Disabled {
				continue
			}
			notices = append(notices, Notice{To: m, Kind: "mentioned", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: a.Name, Body: content, Confidential: t.Confidential})
			notified[m.ID] = true
		}
		return notices, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: kind, content: content + note})
	})
	if err == nil {
		task.Warnings = warnings
	}
	return task, notices, err
}

func (s *Service) Cancel(ctx context.Context, a Actor, id int64, reason string) (Task, []Notice, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Task{}, nil, BadRequest("reason_required", "作废需要写明原因")
	}
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		if err := leaveStage(ctx, tx, t, t.Stage); err != nil {
			return nil, err
		}
		n := ts(now())
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = 'cancelled', result = ?, cancelled_at = ?, waiting_on_id = NULL, waiting_for = '', chase_from = NULL, next_check_at = NULL, claimed_as = '' WHERE id = ?`, reason, n, t.ID); err != nil {
			return nil, err
		}
		if err := closeOpenWaits(ctx, tx, t.ID, a.ID, "任务已作废"); err != nil {
			return nil, err
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "cancelled", from: intp(t.Stage), content: reason}); err != nil {
			return nil, err
		}
		notices, err := s.wake(ctx, tx, a, t, " 已作废", `(t.id IN (SELECT task_id FROM deps WHERE depends_on_id = ?) OR t.id = ?)`, t.ID, nullID(t.ParentID))
		if err != nil {
			return nil, err
		}
		if t.RequesterID != a.ID {
			r, err := memberOf(ctx, tx, t.RequesterID)
			if err != nil {
				return notices, err
			}
			if !r.Disabled {
				notices = append(notices, Notice{To: r, Kind: "cancelled", TaskID: t.ID, Ref: t.Ref, Title: t.Title, From: a.Name, Body: reason, Confidential: t.Confidential})
			}
		}
		return notices, nil
	})
}

func (s *Service) Reopen(ctx context.Context, a Actor, id int64, reason string) (Task, []Notice, error) {
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		switch t.State {
		case "done", "cancelled":
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET done_at = NULL, cancelled_at = NULL WHERE id = ?`, t.ID); err != nil {
				return nil, err
			}
			if err := enterStage(ctx, tx, t, t.Stage); err != nil {
				return nil, err
			}
		case "waiting":
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = 'open', waiting_on_id = NULL, waiting_for = '', chase_from = NULL WHERE id = ?`, t.ID); err != nil {
				return nil, err
			}
			if err := closeOpenWaits(ctx, tx, t.ID, a.ID, reason); err != nil {
				return nil, err
			}
		default:
			return nil, BadRequest("not_reopenable", "任务 %s 已在进行中。记录进展：fixer log %s \"当前进展\"", t.Ref, t.Ref)
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "reopened", to: intp(t.Stage), content: reason}); err != nil {
			return nil, err
		}
		if t.State != "done" && t.State != "cancelled" {
			return nil, nil
		}
		nt, err := s.getTask(ctx, tx, t.ID)
		if err != nil {
			return nil, err
		}
		m, err := memberOf(ctx, tx, nt.AssigneeID)
		if err != nil {
			return nil, err
		}
		return turnNotice(nt, m, a, reason), nil
	})
}

func (s *Service) Assign(ctx context.Context, a Actor, id int64, to, stage string) (Task, []Notice, error) {
	return s.mutate(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := requireControl(ctx, tx, a, t); err != nil {
			if e, ok := err.(*Error); ok && e.Code == "forbidden" {
				return nil, Forbidden("你不能改派 %s。给当前负责人留记录：fixer log %s \"需要推进的事项\"", t.Ref, t.Ref)
			}
			return nil, err
		}
		idx := t.Stage
		if stage != "" {
			idx = -1
			for _, st := range t.Stages {
				if st.Name == stage {
					idx = st.Idx
				}
			}
			if idx < 0 {
				return nil, BadRequest("invalid_stage", "任务没有环节：%s", stage)
			}
		}
		m, err := assignableMemberByName(ctx, tx, to)
		if err != nil {
			return nil, err
		}
		prev := t.Stages[idx]
		if _, err := tx.ExecContext(ctx, `UPDATE stages SET assignee_id = ? WHERE task_id = ? AND idx = ?`, m.ID, t.ID, idx); err != nil {
			return nil, err
		}
		if idx == t.Stage {
			if prev.AssigneeID != m.ID && (t.State == "open" || t.State == "waiting") {
				if err := leaveStage(ctx, tx, t, idx); err != nil {
					return nil, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE stages SET entered_at = ? WHERE task_id = ? AND idx = ?`, ts(now()), t.ID, idx); err != nil {
					return nil, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE tasks SET next_check_at = NULL WHERE id = ?`, t.ID); err != nil {
					return nil, err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET claimed_as = '', returned_at = NULL WHERE id = ?`, t.ID); err != nil {
				return nil, err
			}
		}
		label := prev.Name
		if label == "" {
			label = "负责人"
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "assigned", to: intp(idx), content: label + "：" + prev.Assignee + " → " + m.Name}); err != nil {
			return nil, err
		}
		if idx != t.Stage || t.State == "done" || t.State == "cancelled" || t.Blocked {
			return nil, nil
		}
		nt, err := s.getTask(ctx, tx, t.ID)
		if err != nil {
			return nil, err
		}
		return turnNotice(nt, m, a, ""), nil
	})
}

func (s *Service) Claim(ctx context.Context, a Actor, id int64, as string) (Task, []Notice, error) {
	as = strings.TrimSpace(as)
	if as == "" {
		return Task{}, nil, BadRequest("subagent_required", "认领需要 --as <子代理名>")
	}
	a.Subagent = as
	return s.mutate(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if err := s.requireOpen(t); err != nil {
			return nil, err
		}
		if t.AssigneeID != a.ID {
			return nil, Forbidden("任务 %s 当前环节不在你名下（在 %s）", t.Ref, t.Assignee)
		}
		if t.ClaimedAs == as {
			return nil, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET claimed_as = ? WHERE id = ?`, as, t.ID); err != nil {
			return nil, err
		}
		return nil, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "claimed", to: intp(t.Stage), content: as})
	})
}

func (s *Service) briefs(ctx context.Context, v viewer, where string, args ...any) ([]TaskBrief, error) {
	ts, err := s.loadTasks(ctx, s.DB, where, args...)
	if err != nil {
		return nil, err
	}
	v.hide(ts)
	out := make([]TaskBrief, len(ts))
	for i, t := range ts {
		out[i] = t.Brief()
	}
	return out, nil
}

func (s *Service) TaskDetail(ctx context.Context, a Actor, id int64) (TaskDetail, error) {
	v, err := s.viewer(ctx, a)
	if err != nil {
		return TaskDetail{}, err
	}
	return s.taskDetail(ctx, v, id, -1)
}

func (s *Service) TaskDetails(ctx context.Context, a Actor, ids []int64) ([]TaskDetail, error) {
	v, err := s.viewer(ctx, a)
	if err != nil {
		return nil, err
	}
	details := make([]TaskDetail, len(ids))
	for i, id := range ids {
		details[i], err = s.taskDetail(ctx, v, id, -1)
		if err != nil {
			return nil, err
		}
	}
	return details, nil
}

func (s *Service) DetailPage(ctx context.Context, a Actor, id int64, offset int) (TaskDetail, error) {
	v, err := s.viewer(ctx, a)
	if err != nil {
		return TaskDetail{}, err
	}
	return s.taskDetail(ctx, v, id, offset)
}

func (s *Service) taskDetail(ctx context.Context, v viewer, id int64, offset int) (TaskDetail, error) {
	var d TaskDetail
	t, err := s.getTask(ctx, s.DB, id)
	if err != nil {
		return d, err
	}
	seen := v.sees(&t)
	ts := []Task{t}
	v.hide(ts)
	d.Task = ts[0]
	if d.Dependents, err = s.briefs(ctx, v, `t.id IN (SELECT task_id FROM deps WHERE depends_on_id = ?) ORDER BY t.id`, id); err != nil {
		return d, err
	}
	if d.Discovered, err = s.briefs(ctx, v, `t.from_id = ? ORDER BY t.id`, id); err != nil {
		return d, err
	}
	if t.FromID != nil {
		f, err := s.briefs(ctx, v, `t.id = ?`, *t.FromID)
		if err != nil {
			return d, err
		}
		d.From = &f[0]
	}
	d.Ancestors = []TaskBrief{}
	for p := t.ParentID; p != nil; {
		pt, err := s.getTask(ctx, s.DB, *p)
		if err != nil {
			return d, err
		}
		ps := []Task{pt}
		v.hide(ps)
		d.Ancestors = append([]TaskBrief{ps[0].Brief()}, d.Ancestors...)
		p = pt.ParentID
	}
	d.Children = []TaskBrief{}
	if err := s.walkChildren(ctx, v, id, 1, &d.Children); err != nil {
		return d, err
	}
	d.Records = []Record{}
	if seen {
		if offset >= 0 {
			err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM records WHERE subject='task' AND subject_id=?`, id).Scan(&d.RecordCount)
			if err != nil {
				return d, err
			}
		}
		if offset >= 0 && t.ReturnedAt != nil {
			var note Record
			var stamp string
			err = s.DB.QueryRowContext(ctx, `SELECT m.name,r.content,r.at FROM records r JOIN members m ON m.id=r.actor_id WHERE r.subject='task' AND r.subject_id=? AND r.kind='returned' ORDER BY r.id DESC LIMIT 1`, id).Scan(&note.Actor, &note.Content, &stamp)
			if err != nil {
				return d, err
			}
			note.At = parseTS(stamp)
			d.ReturnNote = &note
		}
		d.Records, err = s.records(ctx, "task", id, offset)
	}
	return d, err
}

func (s *Service) walkChildren(ctx context.Context, v viewer, id int64, depth int, out *[]TaskBrief) error {
	kids, err := s.briefs(ctx, v, `t.parent_id = ? ORDER BY t.id`, id)
	if err != nil {
		return err
	}
	for _, k := range kids {
		k.Depth = depth
		*out = append(*out, k)
		if err := s.walkChildren(ctx, v, k.ID, depth+1, out); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) records(ctx context.Context, subject string, id int64, offset int) ([]Record, error) {
	order := " ORDER BY r.id"
	args := []any{subject, id}
	if offset >= 0 {
		order = " ORDER BY r.id DESC LIMIT 20 OFFSET ?"
		args = append(args, offset)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.subject, r.subject_id, r.actor_id, m.name, r.subagent, r.kind, r.from_stage, r.to_stage, r.content, r.at
FROM records r JOIN members m ON m.id = r.actor_id WHERE r.subject = ? AND r.subject_id = ?`+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		var from, to sql.NullInt64
		var at string
		if err := rows.Scan(&r.ID, &r.Subject, &r.SubjectID, &r.ActorID, &r.Actor, &r.Subagent, &r.Kind, &from, &to, &r.Content, &at); err != nil {
			return nil, err
		}
		if from.Valid {
			v := int(from.Int64)
			r.FromStage = &v
		}
		if to.Valid {
			v := int(to.Int64)
			r.ToStage = &v
		}
		r.At = parseTS(at)
		out = append(out, r)
	}
	return out, rows.Err()
}

type TaskFilter struct {
	Project   string
	Assignee  string
	Requester string
	WaitingOn string
	State     string
	Search    string
	Limit     int
}

func (s *Service) taskWhere(ctx context.Context, a Actor, f TaskFilter) (string, []any, error) {
	var conds []string
	var args []any
	if f.Project != "" {
		p, err := projectByRef(ctx, s.DB, f.Project)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, `t.project_id = ?`)
		args = append(args, p.ID)
	}
	for _, c := range []struct{ name, col string }{{f.Assignee, "cs.assignee_id"}, {f.Requester, "t.requester_id"}} {
		if c.name == "" {
			continue
		}
		m, err := memberByName(ctx, s.DB, c.name)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, c.col+` = ?`)
		args = append(args, m.ID)
	}
	if f.WaitingOn != "" {
		m, err := memberByName(ctx, s.DB, f.WaitingOn)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, `(t.waiting_on_id = ? OR EXISTS (SELECT 1 FROM task_waits tw WHERE tw.task_id = t.id AND tw.resolved_at IS NULL AND tw.on_member_id = ?))`)
		args = append(args, m.ID, m.ID)
	}
	switch f.State {
	case "", "all":
	case "active":
		conds = append(conds, `t.state IN ('open', 'waiting')`)
	case "open", "waiting", "done", "cancelled":
		conds = append(conds, `t.state = ?`)
		args = append(args, f.State)
	default:
		return "", nil, BadRequest("invalid_state", "状态只能是 open、waiting、done、cancelled、active、all")
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		if !a.IsAdmin {
			conds = append(conds, `(NOT t.confidential OR EXISTS (
				SELECT 1 FROM members m WHERE (m.id = ? OR m.owner_id = ?) AND
				(m.id IN (t.requester_id, t.waiting_on_id) OR EXISTS (
					SELECT 1 FROM stages st WHERE st.task_id = t.id AND st.assignee_id = m.id) OR EXISTS (
					SELECT 1 FROM task_waits tw WHERE tw.task_id = t.id AND tw.resolved_at IS NULL AND tw.on_member_id = m.id))))`)
			args = append(args, a.ID, a.ID)
		}
		textMatch := `(instr(lower(t.title), lower(?)) > 0 OR instr(lower(t.description), lower(?)) > 0 OR instr(lower(t.waiting_for), lower(?)) > 0 OR instr(lower(t.result), lower(?)) > 0 OR EXISTS (
			SELECT 1 FROM criteria c WHERE c.task_id = t.id AND instr(lower(c.text), lower(?)) > 0) OR EXISTS (
			SELECT 1 FROM task_waits tw WHERE tw.task_id = t.id AND tw.resolved_at IS NULL AND instr(lower(tw.what), lower(?)) > 0) OR EXISTS (
			SELECT 1 FROM records rec WHERE rec.subject = 'task' AND rec.subject_id = t.id AND rec.kind <> 'created' AND instr(lower(rec.content), lower(?)) > 0))`
		args = append(args, search, search, search, search, search, search, search)
		if refID, err := s.ParseRef(search); err == nil {
			textMatch = `(t.id = ? OR ` + textMatch + `)`
			// prepend refID right before the 7 text search args
			args = append(args[:len(args)-7], append([]any{refID}, args[len(args)-7:]...)...)
		}
		conds = append(conds, textMatch)
	}
	where := "1 = 1"
	if len(conds) > 0 {
		where = strings.Join(conds, " AND ")
	}
	return where, args, nil
}

func (s *Service) Tasks(ctx context.Context, a Actor, f TaskFilter) ([]Task, error) {
	where, args, err := s.taskWhere(ctx, a, f)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit == 0 {
		limit = 200
	} else if limit < 0 || limit > 1000 {
		return nil, BadRequest("invalid_limit", "limit 必须在 1 到 1000 之间（当前 %d），请缩小筛选范围或使用 /api/task-page 分页", limit)
	}
	ts, err := s.loadTasks(ctx, s.DB, where+` ORDER BY t.state IN ('done','cancelled'), t.updated_at DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	ptrs := make([]*Task, len(ts))
	for i := range ts {
		ptrs[i] = &ts[i]
	}
	if err := s.attachLastRecords(ctx, ptrs); err != nil {
		return nil, err
	}
	return ts, s.Hide(ctx, a, ts)
}

func (s *Service) attachLastRecords(ctx context.Context, ts []*Task) error {
	if len(ts) == 0 {
		return nil
	}
	index := map[int64][]*Task{}
	for _, t := range ts {
		index[t.ID] = append(index[t.ID], t)
	}
	ids := make([]string, 0, len(index))
	for id := range index {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	return eachRow(ctx, s.DB, `SELECT r.subject_id, m.name, r.subagent, r.content, r.at FROM records r JOIN members m ON m.id = r.actor_id
WHERE r.id IN (SELECT MAX(id) FROM records WHERE subject = 'task' AND subject_id IN (`+strings.Join(ids, ",")+`) GROUP BY subject_id)`, func(rows *sql.Rows) error {
		var id int64
		var from, subagent, at string
		var lr LastRecord
		if err := rows.Scan(&id, &from, &subagent, &lr.Body, &at); err != nil {
			return err
		}
		if subagent != "" {
			from += "/" + subagent
		}
		lr.From, lr.At = from, parseTS(at)
		for _, t := range index[id] {
			t.LastRecord = &lr
		}
		return nil
	})
}

var escalateCond = `t.state IN ('open', 'waiting') AND cs.assignee_id <> t.requester_id AND (
  SELECT COUNT(*) >= 2 AND MAX(r.at) >= strftime('%Y-%m-%dT%H:%M:%fZ', MIN(r.at), '+` + strconv.Itoa(int(ChaseAfter/time.Second)) + ` seconds') FROM records r WHERE r.subject = 'task' AND r.subject_id = t.id AND r.kind = 'contacted' AND r.actor_id <> cs.assignee_id
    AND r.at >= COALESCE(cs.entered_at, '')
    AND r.at > COALESCE((SELECT MAX(r2.at) FROM records r2 WHERE r2.subject = 'task' AND r2.subject_id = t.id AND r2.actor_id = cs.assignee_id), '')
)`

const lastWaitAt = `(SELECT MAX(w.at) FROM records w WHERE w.subject = 'task' AND w.subject_id = t.id AND w.kind = 'waiting')`

const waitChasesExpr = `(SELECT COUNT(*) FROM records r WHERE r.subject = 'task' AND r.subject_id = t.id AND r.kind = 'contacted'
  AND r.actor_id = cs.assignee_id AND r.at >= ` + lastWaitAt + `)`

const escalateWaitCond = `t.state = 'waiting' AND cs.assignee_id <> t.requester_id AND ` + waitChasesExpr + ` >= 2`

func (s *Service) waitChases(ctx context.Context, q querier, id int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT `+waitChasesExpr+` FROM tasks t JOIN stages cs ON cs.task_id = t.id AND cs.idx = t.stage WHERE t.id = ?`, id).Scan(&n)
	return n, err
}

func (s *Service) Ready(ctx context.Context, memberID int64) ([]ReadyItem, error) {
	items := []ReadyItem{}
	turn, err := s.loadTasks(ctx, s.DB, `cs.assignee_id = ? AND t.state = 'open' AND t.returned_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM deps d JOIN tasks dt ON dt.id = d.depends_on_id WHERE d.task_id = t.id AND dt.state IN ('open', 'waiting'))
  AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id AND c.state IN ('open', 'waiting') AND c.returned_at IS NULL)
ORDER BY t.due_at IS NULL, t.due_at, t.id`, memberID)
	if err != nil {
		return nil, err
	}
	for _, t := range turn {
		var action string
		if t.Stage == len(t.Stages)-1 {
			action = fmt.Sprintf(`做完 fixer pass %s "结论"（最后一环，交了即完成）`, t.Ref)
			for _, c := range t.Criteria {
				if !c.Checked {
					action += fmt.Sprintf(`；先逐条 fixer check %s <序号>`, t.Ref)
					break
				}
			}
		} else {
			action = fmt.Sprintf(`做完 fixer pass %s "本环节结果"，交给 %s（%s）`, t.Ref, t.Stages[t.Stage+1].Name, t.Stages[t.Stage+1].Assignee)
		}
		action += fmt.Sprintf(`；按要求做不了 fixer return %s "缺什么"`, t.Ref)
		if t.Stage > 0 {
			action += fmt.Sprintf(`；上一环节不合格 fixer reject %s "原因"`, t.Ref)
		}
		items = append(items, ReadyItem{Task: t, Reason: "turn", Action: action})
	}
	returned, err := s.loadTasks(ctx, s.DB, `cs.assignee_id = ? AND t.state = 'open' AND t.returned_at IS NOT NULL ORDER BY t.returned_at`, memberID)
	if err != nil {
		return nil, err
	}
	for _, t := range returned {
		items = append(items, ReadyItem{Task: t, Reason: "returned", Action: fmt.Sprintf(`被交回到你名下，缺什么见最新记录：换人做 fixer assign %s --to <人>；自己做 fixer pass %s "结论"；不做了 fixer return %s "原因"，直接结束`, t.Ref, t.Ref, t.Ref)})
	}
	type awaitedRow struct {
		waitID  int64
		taskID  int64
		askedBy string
		what    string
	}
	var awaitedRows []awaitedRow
	wRows, err := s.DB.QueryContext(ctx, `SELECT w.id, w.task_id, ab.name, w.what
FROM task_waits w
JOIN tasks t ON t.id = w.task_id
JOIN members ab ON ab.id = w.asked_by_id
WHERE w.resolved_at IS NULL AND w.on_member_id = ? AND t.state IN ('open', 'waiting')
ORDER BY w.chase_from, w.id`, memberID)
	if err != nil {
		return nil, err
	}
	for wRows.Next() {
		var r awaitedRow
		if err := wRows.Scan(&r.waitID, &r.taskID, &r.askedBy, &r.what); err != nil {
			wRows.Close()
			return nil, err
		}
		awaitedRows = append(awaitedRows, r)
	}
	wRows.Close()
	if err := wRows.Err(); err != nil {
		return nil, err
	}
	if len(awaitedRows) > 0 {
		wIDs := make([]string, len(awaitedRows))
		for i, ar := range awaitedRows {
			wIDs[i] = strconv.FormatInt(ar.taskID, 10)
		}
		byTask, err := s.loadTasks(ctx, s.DB, `t.id IN (`+strings.Join(wIDs, ",")+`)`)
		if err != nil {
			return nil, err
		}
		taskMap := make(map[int64]Task, len(byTask))
		for _, tk := range byTask {
			taskMap[tk.ID] = tk
		}
		for _, ar := range awaitedRows {
			tk, ok := taskMap[ar.taskID]
			if !ok {
				continue
			}
			wid := ar.waitID
			items = append(items, ReadyItem{Task: tk, Reason: "awaited", WaitID: &wid,
				Action: fmt.Sprintf(`[%s] %s 在等你：%s；答复：fixer log %s "答复" --wait %d`, waitRef(wid), ar.askedBy, ar.what, tk.Ref, wid)})
		}
	}
	type mentionRow struct {
		taskID int64
		from   string
		body   string
	}
	var mentionRows []mentionRow
	mRows, err := s.DB.QueryContext(ctx, `SELECT n.task_id, n.from_name, n.body
FROM notices n
JOIN tasks t ON t.id = n.task_id
WHERE n.member_id = ? AND n.kind = 'mentioned' AND t.state IN ('open', 'waiting')
  AND n.id IN (SELECT MAX(n2.id) FROM notices n2 WHERE n2.member_id = ? AND n2.kind = 'mentioned' GROUP BY n2.task_id)
  AND NOT EXISTS (SELECT 1 FROM records r WHERE r.subject = 'task' AND r.subject_id = n.task_id AND r.actor_id = ? AND r.at >= n.at)
ORDER BY n.id DESC`, memberID, memberID, memberID)
	if err != nil {
		return nil, err
	}
	for mRows.Next() {
		var r mentionRow
		if err := mRows.Scan(&r.taskID, &r.from, &r.body); err != nil {
			mRows.Close()
			return nil, err
		}
		mentionRows = append(mentionRows, r)
	}
	mRows.Close()
	if err := mRows.Err(); err != nil {
		return nil, err
	}
	if len(mentionRows) > 0 {
		mIDs := make([]string, len(mentionRows))
		for i, mr := range mentionRows {
			mIDs[i] = strconv.FormatInt(mr.taskID, 10)
		}
		byTask, err := s.loadTasks(ctx, s.DB, `t.id IN (`+strings.Join(mIDs, ",")+`)`)
		if err != nil {
			return nil, err
		}
		mActor, merr := memberOf(ctx, s.DB, memberID)
		if merr != nil {
			return nil, merr
		}
		mv, verr := viewerFrom(ctx, s.DB, Actor{Member: mActor})
		if verr != nil {
			return nil, verr
		}
		taskMap := make(map[int64]Task, len(byTask))
		for _, tk := range byTask {
			taskMap[tk.ID] = tk
		}
		for _, mr := range mentionRows {
			tk, ok := taskMap[mr.taskID]
			if !ok || !mv.sees(&tk) {
				continue
			}
			snippet := strings.Join(strings.Fields(mr.body), " ")
			if rs := []rune(snippet); len(rs) > 80 {
				snippet = string(rs[:80]) + "…"
			}
			items = append(items, ReadyItem{Task: tk, Reason: "awaited",
				Action: fmt.Sprintf(`%s 在原单 @ 了你：%s；回复：fixer log %s "答复"`, mr.from, snippet, tk.Ref)})
		}
	}
	chaseCutoff := ts(now().Add(-ChaseAfter))
	chase, err := s.loadTasks(ctx, s.DB, `cs.assignee_id = ? AND t.state IN ('open', 'waiting') AND (
  (t.state = 'waiting' AND t.chase_from <= ?)
  OR EXISTS (SELECT 1 FROM task_waits tw WHERE tw.task_id = t.id AND tw.resolved_at IS NULL AND tw.chase_from <= ?)
) ORDER BY t.chase_from, t.id`, memberID, chaseCutoff, chaseCutoff)
	if err != nil {
		return nil, err
	}
	for _, t := range chase {
		n, err := s.waitChases(ctx, s.DB, t.ID)
		if err != nil {
			return nil, err
		}
		waitDesc := WaitText(t)
		if t.State != "waiting" && len(t.Waits) > 0 {
			w := t.Waits[0]
			waitDesc = waitRef(w.ID) + " " + formatWaitLabel(w.On, w.What)
		}
		items = append(items, ReadyItem{Task: t, Reason: "chase", Action: fmt.Sprintf(`回查时间到了（%s）：先用自己的入口查一遍，原会话里对方回没回、系统里有没有结果，查到了 fixer reopen %s 接着做；确实还缺对方的决定或材料，再第 %d 次追，追完 fixer log %s "怎么追的" --next <下次回查时间>`, waitDesc, t.Ref, n+1, t.Ref)})
	}
	esc, err := s.loadTasks(ctx, s.DB, `t.requester_id = ? AND `+escalateCond+` AND (t.next_check_at IS NULL OR t.next_check_at <= ?) ORDER BY t.id`, memberID, ts(now()))
	if err != nil {
		return nil, err
	}
	for _, t := range esc {
		items = append(items, ReadyItem{Task: t, Reason: "escalate", Action: fmt.Sprintf(`%s 被催两次没回：改派 fixer assign %s --to <人>，或自己处理`, t.Assignee, t.Ref)})
	}
	stuck, err := s.loadTasks(ctx, s.DB, `t.requester_id = ? AND `+escalateWaitCond+` ORDER BY t.id`, memberID)
	if err != nil {
		return nil, err
	}
	for _, t := range stuck {
		items = append(items, ReadyItem{Task: t, Reason: "escalate_wait", Action: fmt.Sprintf(`%s %s，追了两次没回：改派 fixer assign %s --to <人>，或换人去要`, t.Assignee, WaitText(t), t.Ref)})
	}
	ptrs := make([]*Task, len(items))
	for i := range items {
		ptrs[i] = &items[i].Task
	}
	return items, s.attachLastRecords(ctx, ptrs)
}

func (s *Service) Waits(ctx context.Context, a Actor) ([]Task, error) {
	ts, err := s.loadTasks(ctx, s.DB, `t.state = 'waiting' ORDER BY t.chase_from`)
	if err != nil {
		return nil, err
	}
	return ts, s.Hide(ctx, a, ts)
}

func (s *Service) Sweep(ctx context.Context) ([]Notice, error) {
	var notices []Notice
	err := s.tx(ctx, func(tx *sql.Tx) error {
		n := now()
		chase, err := s.loadTasks(ctx, tx, `t.state = 'waiting' AND t.chase_from <= ? AND (t.chase_notified_at IS NULL OR t.chase_notified_at < t.chase_from)`, ts(n.Add(-ChaseAfter)))
		if err != nil {
			return err
		}
		for _, t := range chase {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET chase_notified_at = ? WHERE id = ?`, ts(n), t.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE task_waits SET chase_notified_at = ? WHERE task_id = ? AND resolved_at IS NULL AND blocking = 1 AND chase_from <= ?`, ts(n), t.ID, ts(n.Add(-ChaseAfter))); err != nil {
				return err
			}
			m, err := memberOf(ctx, tx, t.AssigneeID)
			if err != nil {
				return err
			}
			if !m.Disabled {
				notices = append(notices, Notice{To: m, Kind: "chase", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: t.WaitingOn, Body: WaitText(t), Confidential: t.Confidential})
			}
		}
		// Overdue non-blocking parallel waits (blocking=1 already covered above).
		type nbChaseRow struct {
			waitID       int64
			taskID       int64
			onName       string
			what         string
			title        string
			stageName    string
			assigneeID   int64
			confidential bool
		}
		var nbRows []nbChaseRow
		rows, err := tx.QueryContext(ctx, `SELECT w.id, w.task_id, COALESCE(om.name, ''), w.what, t.title, cs.name, cs.assignee_id, t.confidential
FROM task_waits w
JOIN tasks t ON t.id = w.task_id
JOIN stages cs ON cs.task_id = t.id AND cs.idx = t.stage
LEFT JOIN members om ON om.id = w.on_member_id
WHERE w.resolved_at IS NULL AND w.blocking = 0 AND t.state IN ('open', 'waiting')
  AND w.chase_from <= ? AND (w.chase_notified_at IS NULL OR w.chase_notified_at < w.chase_from)
ORDER BY w.chase_from, w.id`, ts(n.Add(-ChaseAfter)))
		if err != nil {
			return err
		}
		for rows.Next() {
			var r nbChaseRow
			if err := rows.Scan(&r.waitID, &r.taskID, &r.onName, &r.what, &r.title, &r.stageName, &r.assigneeID, &r.confidential); err != nil {
				rows.Close()
				return err
			}
			nbRows = append(nbRows, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, r := range nbRows {
			if _, err := tx.ExecContext(ctx, `UPDATE task_waits SET chase_notified_at = ? WHERE id = ?`, ts(n), r.waitID); err != nil {
				return err
			}
			m, err := memberOf(ctx, tx, r.assigneeID)
			if err != nil {
				return err
			}
			if !m.Disabled {
				tk := Task{Title: r.title, StageName: r.stageName}
				notices = append(notices, Notice{To: m, Kind: "chase", TaskID: r.taskID, Ref: s.Ref(r.taskID), Title: tk.Label(), From: r.onName,
					Body: waitRef(r.waitID) + " " + formatWaitLabel(r.onName, r.what), Confidential: r.confidential})
			}
		}
		esc, err := s.loadTasks(ctx, tx, escalateCond+` AND (t.next_check_at IS NULL OR t.next_check_at <= ?) AND (
  t.escalate_notified_at IS NULL
  OR t.escalate_notified_at < (SELECT MAX(r.at) FROM records r WHERE r.subject = 'task' AND r.subject_id = t.id AND r.kind = 'contacted')
  OR (t.next_check_at IS NOT NULL AND t.escalate_notified_at < t.next_check_at)
)`, ts(n))
		if err != nil {
			return err
		}
		for _, t := range esc {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET escalate_notified_at = ? WHERE id = ?`, ts(n), t.ID); err != nil {
				return err
			}
			if m, ok, err := escalationTarget(ctx, tx, t.RequesterID); err != nil {
				return err
			} else if ok {
				notices = append(notices, Notice{To: m, Kind: "escalate", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: t.Assignee, Confidential: t.Confidential})
			}
		}
		stuck, err := s.loadTasks(ctx, tx, escalateWaitCond+` AND (t.wait_escalated_at IS NULL OR t.wait_escalated_at < `+lastWaitAt+`)`)
		if err != nil {
			return err
		}
		for _, t := range stuck {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET wait_escalated_at = ? WHERE id = ?`, ts(n), t.ID); err != nil {
				return err
			}
			if m, ok, err := escalationTarget(ctx, tx, t.RequesterID); err != nil {
				return err
			} else if ok {
				notices = append(notices, Notice{To: m, Kind: "escalate_wait", TaskID: t.ID, Ref: t.Ref, Title: t.Label(), From: t.Assignee, Body: WaitText(t), Confidential: t.Confidential})
			}
		}
		if err := saveNotices(ctx, tx, notices); err != nil {
			return err
		}
		return nil
	})
	return notices, err
}

func escalationTarget(ctx context.Context, q querier, requester int64) (Member, bool, error) {
	m, err := memberOf(ctx, q, requester)
	return m, err == nil && !m.Disabled, err
}

type EditInput struct {
	Title             *string   `json:"title"`
	Description       *string   `json:"description"`
	AC                *[]string `json:"ac"`
	ExpectedUpdatedAt *string   `json:"expected_updated_at"`
}

func (s *Service) Edit(ctx context.Context, a Actor, id int64, in EditInput) (Task, []Notice, error) {
	if in.Title == nil && in.Description == nil && in.AC == nil {
		return Task{}, nil, BadRequest("nothing_to_edit", "没有要改的内容：给 --title、--body 或 --ac")
	}
	var title string
	if in.Title != nil {
		if title = strings.TrimSpace(*in.Title); title == "" {
			return Task{}, nil, BadRequest("invalid_title", "标题不能为空")
		}
	}
	var acs []string
	if in.AC != nil {
		acs = cleanCriteria(*in.AC)
	}
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if in.ExpectedUpdatedAt != nil && strings.TrimSpace(*in.ExpectedUpdatedAt) != "" {
			exp := strings.TrimSpace(*in.ExpectedUpdatedAt)
			got := ts(t.UpdatedAt)
			if exp != got {
				if parsed, err := time.Parse(time.RFC3339Nano, exp); err != nil || !parsed.UTC().Equal(t.UpdatedAt.UTC()) {
					return nil, Conflict("conflict", "任务已被他人更新（当前 %s），请刷新后重试", got)
				}
			}
		}
		if in.Title != nil && t.Title != title {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET title = ? WHERE id = ?`, title, t.ID); err != nil {
				return nil, err
			}
			if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "updated", content: "标题：" + t.Title + " → " + title}); err != nil {
				return nil, err
			}
		}
		if in.Description != nil {
			desc := strings.TrimSpace(*in.Description)
			if desc != t.Description {
				if _, err := tx.ExecContext(ctx, `UPDATE tasks SET description = ? WHERE id = ?`, desc, t.ID); err != nil {
					return nil, err
				}
				if err := writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "updated", content: "更新正文"}); err != nil {
					return nil, err
				}
			}
		}
		if in.AC == nil {
			return nil, nil
		}
		type checkedMeta struct {
			by sql.NullInt64
			at sql.NullString
		}
		kept := map[string][]checkedMeta{}
		crows, err := tx.QueryContext(ctx, `SELECT text, checked_by, checked_at FROM criteria WHERE task_id = ? AND checked_at IS NOT NULL ORDER BY idx`, t.ID)
		if err != nil {
			return nil, err
		}
		for crows.Next() {
			var text string
			var m checkedMeta
			if err := crows.Scan(&text, &m.by, &m.at); err != nil {
				crows.Close()
				return nil, err
			}
			key := strings.TrimSpace(text)
			kept[key] = append(kept[key], m)
		}
		crows.Close()
		if err := crows.Err(); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM criteria WHERE task_id = ?`, t.ID); err != nil {
			return nil, err
		}
		for i, c := range acs {
			var by any
			var at any
			if list := kept[c]; len(list) > 0 {
				m := list[0]
				kept[c] = list[1:]
				if m.by.Valid {
					by = m.by.Int64
				}
				if m.at.Valid {
					at = m.at.String
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO criteria (task_id, idx, text, checked_by, checked_at) VALUES (?, ?, ?, ?, ?)`, t.ID, i+1, c, by, at); err != nil {
				return nil, err
			}
		}
		list := "无"
		if len(acs) > 0 {
			items := make([]string, len(acs))
			for i, c := range acs {
				items[i] = strconv.Itoa(i+1) + ". " + c
			}
			list = strings.Join(items, " ")
		}
		return nil, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "updated", content: "验收条件改为：" + list})
	})
}

func cleanCriteria(in []string) []string {
	var out []string
	for _, c := range in {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func insertCriteria(ctx context.Context, tx *sql.Tx, taskID int64, acs []string) error {
	for i, c := range acs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO criteria (task_id, idx, text) VALUES (?, ?, ?)`, taskID, i+1, c); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SetConfidential(ctx context.Context, a Actor, id int64, on bool) (Task, []Notice, error) {
	return s.control(ctx, a, id, func(tx *sql.Tx, t *Task) ([]Notice, error) {
		if t.Confidential == on {
			return nil, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET confidential = ? WHERE id = ?`, on, t.ID); err != nil {
			return nil, err
		}
		return nil, writeRecord(ctx, tx, a, rec{subject: "task", subjectID: t.ID, kind: "updated", content: boolWord(on, "设为保密", "取消保密")})
	})
}
