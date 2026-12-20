package core

import (
	"context"
	"database/sql"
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
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.kind, n.task_id, t.title, n.from_name, n.body, n.at
FROM notices n JOIN tasks t ON t.id = n.task_id WHERE n.member_id = ?`+order, a.ID, first, second)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var n Notice
		var at string
		if err := rows.Scan(&n.ID, &n.Kind, &n.TaskID, &n.Title, &n.From, &n.Body, &at); err != nil {
			return page, err
		}
		n.Ref = s.Ref(n.TaskID)
		n.At = parseTS(at)
		page.Items = append(page.Items, n)
		page.Cursor = n.ID
	}
	return page, rows.Err()
}
