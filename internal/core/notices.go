package core

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

func saveNotices(ctx context.Context, tx *sql.Tx, notices []Notice) error {
	at := ts(now())
	for _, n := range notices {
		if _, err := tx.ExecContext(ctx, `INSERT INTO notices (member_id, kind, task_id, from_name, body, at) VALUES (?, ?, ?, ?, ?, ?)`,
			n.To.ID, n.Kind, n.TaskID, n.From, n.Body, at); err != nil {
			return err
		}
	}
	return nil
}

type NoticePage struct {
	Total  int      `json:"total,omitempty"`
	Items  []Notice `json:"items"`
	Cursor int64    `json:"cursor"`
}

func (s *Service) Notices(ctx context.Context, a Actor, after int64, limit int) (NoticePage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	page := NoticePage{Items: []Notice{}, Cursor: after}
	return s.noticeRows(ctx, a, page, ` AND n.id > ? ORDER BY n.id LIMIT ?`, after, limit)
}
func (s *Service) RecentNotices(ctx context.Context, a Actor, offset int) (NoticePage, error) {
	page := NoticePage{Items: []Notice{}}
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM notices WHERE member_id=?`, a.ID).Scan(&page.Total); err != nil {
		return page, err
	}
	return s.noticeRows(ctx, a, page, ` ORDER BY n.id DESC LIMIT ? OFFSET ?`, 20, offset)
}
func (s *Service) noticeRows(ctx context.Context, a Actor, page NoticePage, order string, first, second any) (NoticePage, error) {
	v, err := s.viewer(ctx, a)
	if err != nil {
		return page, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.kind, n.task_id, t.title, t.confidential, t.requester_id, t.waiting_on_id, n.from_name, n.body, n.at, n.read_at
FROM notices n JOIN tasks t ON t.id = n.task_id WHERE n.member_id = ?`+order, a.ID, first, second)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	type meta struct {
		idx  int
		task Task
	}
	var conf []meta
	confIDs := map[int64]struct{}{}
	for rows.Next() {
		var n Notice
		var at string
		var readAt sql.NullString
		var confidential bool
		var requesterID int64
		var waitingOn sql.NullInt64
		if err := rows.Scan(&n.ID, &n.Kind, &n.TaskID, &n.Title, &confidential, &requesterID, &waitingOn, &n.From, &n.Body, &at, &readAt); err != nil {
			return page, err
		}
		n.Ref = s.Ref(n.TaskID)
		n.At = parseTS(at)
		n.ReadAt = parseNullTS(readAt)
		n.Confidential = confidential
		idx := len(page.Items)
		page.Items = append(page.Items, n)
		page.Cursor = n.ID
		if confidential && !a.IsAdmin {
			t := Task{ID: n.TaskID, Confidential: true, RequesterID: requesterID}
			if waitingOn.Valid {
				id := waitingOn.Int64
				t.WaitingOnID = &id
			}
			conf = append(conf, meta{idx: idx, task: t})
			confIDs[n.TaskID] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(conf) == 0 {
		return page, nil
	}
	ids := make([]string, 0, len(confIDs))
	for id := range confIDs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	assignees := map[int64][]Stage{}
	if err := eachRow(ctx, s.DB, `SELECT task_id, assignee_id FROM stages WHERE task_id IN (`+strings.Join(ids, ",")+`)`, func(r *sql.Rows) error {
		var taskID, assigneeID int64
		if err := r.Scan(&taskID, &assigneeID); err != nil {
			return err
		}
		assignees[taskID] = append(assignees[taskID], Stage{AssigneeID: assigneeID})
		return nil
	}); err != nil {
		return page, err
	}
	waits := map[int64][]TaskWait{}
	if err := eachRow(ctx, s.DB, `SELECT task_id, on_member_id FROM task_waits WHERE resolved_at IS NULL AND on_member_id IS NOT NULL AND task_id IN (`+strings.Join(ids, ",")+`)`, func(r *sql.Rows) error {
		var taskID, onID int64
		if err := r.Scan(&taskID, &onID); err != nil {
			return err
		}
		v := onID
		waits[taskID] = append(waits[taskID], TaskWait{OnMemberID: &v})
		return nil
	}); err != nil {
		return page, err
	}
	for _, c := range conf {
		c.task.Stages = assignees[c.task.ID]
		c.task.Waits = waits[c.task.ID]
		if !v.sees(&c.task) {
			page.Items[c.idx].Title = HiddenNoticeTitle
			page.Items[c.idx].Body = ""
		}
	}
	return page, nil
}

func (s *Service) UnreadNoticeCount(ctx context.Context, a Actor) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notices WHERE member_id = ? AND read_at IS NULL`, a.ID).Scan(&n)
	return n, err
}

func (s *Service) MarkNoticesRead(ctx context.Context, a Actor, ids []int64, all bool) error {
	stamp := ts(now())
	if all {
		_, err := s.DB.ExecContext(ctx, `UPDATE notices SET read_at = ? WHERE member_id = ? AND read_at IS NULL`, stamp, a.ID)
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	marks := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, stamp, a.ID)
	for i, id := range ids {
		marks[i] = "?"
		args = append(args, id)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE notices SET read_at = ? WHERE member_id = ? AND read_at IS NULL AND id IN (`+strings.Join(marks, ",")+`)`, args...)
	return err
}
