package core

import (
	"context"

	"strings"
)

type TaskPage struct {
	Reasons map[int64]string `json:"reasons"`
	Rows    []Task           `json:"rows"`
	Counts  map[string]int   `json:"counts"`
	Total   int              `json:"total"`
}

func (s *Service) TaskPage(ctx context.Context, a Actor, f TaskFilter, scope, state, since string, offset int) (TaskPage, error) {
	page := TaskPage{Counts: map[string]int{"active": 0, "open": 0, "waiting": 0, "done": 0, "cancelled": 0, "late": 0}}
	where, args, err := s.taskWhere(ctx, a, f)
	if err != nil {
		return page, err
	}
	switch scope {
	case "", "all":
	case "mine":
		where += ` AND cs.assignee_id=?`
		args = append(args, a.ID)
	case "raised":
		where += ` AND t.requester_id=?`
		args = append(args, a.ID)
	case "waits":
		where += ` AND t.state='waiting'`
	case "ready":
		items, err := s.Ready(ctx, a.ID)
		if err != nil {
			return page, err
		}
		page.Reasons = map[int64]string{}
		ids := make([]string, 0, len(items))
		for _, x := range items {
			page.Reasons[x.ID] = x.Reason
			ids = append(ids, "?")
			args = append(args, x.ID)
		}
		where += ` AND t.id IN (` + strings.Join(ids, ",") + ")"
	}
	if since != "" {
		where += ` AND t.updated_at>=?`
		args = append(args, since)
	}
	stamp := ts(now())
	rows, err := s.DB.QueryContext(ctx, `SELECT t.state, count(*), count(CASE WHEN t.state IN ('open','waiting') AND t.due_at < ? THEN 1 END) FROM tasks t JOIN stages cs ON cs.task_id=t.id AND cs.idx=t.stage WHERE `+where+` GROUP BY t.state`, append([]any{stamp}, args...)...)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		var name string
		var n, late int
		if err := rows.Scan(&name, &n, &late); err != nil {
			rows.Close()
			return page, err
		}
		page.Counts[name] = n
		page.Counts["late"] += late
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return page, err
	}
	page.Counts["active"] = page.Counts["open"] + page.Counts["waiting"]
	page.Total = page.Counts[state]
	order := `t.due_at IS NULL,t.due_at,t.id DESC`
	switch state {
	case "active":
		where += ` AND t.state IN ('open','waiting')`
	case "late":
		where += ` AND t.state IN ('open','waiting') AND t.due_at<?`
		args = append(args, stamp)
	case "open", "waiting", "done", "cancelled":
		where += ` AND t.state=?`
		args = append(args, state)
		if state == "done" {
			order = `t.done_at DESC,t.id DESC`
		} else if state == "cancelled" {
			order = `t.cancelled_at DESC,t.id DESC`
		} else if state == "waiting" {
			order = `t.chase_from,t.id`
		}
	default:
		return page, BadRequest("invalid_state", "无效的状态")
	}
	page.Rows, err = s.loadTasks(ctx, s.DB, where+` ORDER BY `+order+` LIMIT 20 OFFSET ?`, append(args, offset)...)
	if err != nil {
		return page, err
	}
	ptrs := make([]*Task, len(page.Rows))
	for i := range page.Rows {
		ptrs[i] = &page.Rows[i]
	}
	if err = s.attachLastRecords(ctx, ptrs); err != nil {
		return page, err
	}
	return page, s.Hide(ctx, a, page.Rows)
}
