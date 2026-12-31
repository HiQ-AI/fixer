package core

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type WaitInput struct {
	On        string `json:"on"`
	What      string `json:"for"`
	Next      string `json:"next"`
	Blocking  bool   `json:"blocking"`
	ReplaceID *int64 `json:"replace_id"`
}

type LogInput struct {
	Content  string   `json:"content"`
	Next     string   `json:"next"`
	Progress *int     `json:"progress"`
	WaitID   *int64   `json:"wait_id"`
	Mentions []string `json:"mentions"`
}

func (s *Service) loadOpenWaits(ctx context.Context, q querier, taskIDs []string, index map[int64]int, tasks []Task) error {
	if len(taskIDs) == 0 {
		return nil
	}
	in := strings.Join(taskIDs, ",")
	return eachRow(ctx, q, `SELECT w.id, w.task_id, w.on_member_id, COALESCE(om.name, ''), w.what, w.blocking, w.chase_from, w.asked_by_id, ab.name, w.created_at
FROM task_waits w
LEFT JOIN members om ON om.id = w.on_member_id
JOIN members ab ON ab.id = w.asked_by_id
WHERE w.resolved_at IS NULL AND w.task_id IN (`+in+`)
ORDER BY w.task_id, w.id`, func(rows *sql.Rows) error {
		var w TaskWait
		var onID sql.NullInt64
		var blocking int
		var chaseFrom sql.NullString
		var created string
		if err := rows.Scan(&w.ID, &w.TaskID, &onID, &w.On, &w.What, &blocking, &chaseFrom, &w.AskedByID, &w.AskedBy, &created); err != nil {
			return err
		}
		if onID.Valid {
			v := onID.Int64
			w.OnMemberID = &v
		}
		w.Blocking = blocking != 0
		w.ChaseFrom = parseNullTS(chaseFrom)
		if w.ChaseFrom != nil {
			at := w.ChaseFrom.Add(ChaseAfter)
			w.ChaseAt = &at
		}
		w.CreatedAt = parseTS(created)
		t := &tasks[index[w.TaskID]]
		t.Waits = append(t.Waits, w)
		return nil
	})
}

func syncLegacyWait(ctx context.Context, tx *sql.Tx, taskID int64) error {
	var onID sql.NullInt64
	var what string
	var chaseFrom, chaseNotified sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT on_member_id, what, chase_from, chase_notified_at
FROM task_waits WHERE task_id = ? AND resolved_at IS NULL AND blocking = 1 ORDER BY id DESC LIMIT 1`, taskID).
		Scan(&onID, &what, &chaseFrom, &chaseNotified)
	if err == nil {
		var on any
		if onID.Valid {
			on = onID.Int64
		}
		var cf, cn any
		if chaseFrom.Valid {
			cf = chaseFrom.String
		}
		if chaseNotified.Valid {
			cn = chaseNotified.String
		}
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET state = 'waiting', waiting_on_id = ?, waiting_for = ?, chase_from = ?, chase_notified_at = ?, next_check_at = NULL WHERE id = ?`,
			on, what, cf, cn, taskID)
		return err
	}
	if !isNoRows(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE tasks SET state = 'open', waiting_on_id = NULL, waiting_for = '', chase_from = NULL, chase_notified_at = NULL WHERE id = ? AND state = 'waiting'`, taskID)
	return err
}

func closeOpenWaits(ctx context.Context, tx *sql.Tx, taskID, actorID int64, resolution string) error {
	_, err := tx.ExecContext(ctx, `UPDATE task_waits SET resolved_at = ?, resolved_by_id = ?, resolution = ? WHERE task_id = ? AND resolved_at IS NULL`,
		ts(now()), actorID, resolution, taskID)
	return err
}

func (s *Service) parentDuplicateWarnings(ctx context.Context, q querier, a Actor, parentID, selfID int64, assignee Member) ([]string, error) {
	cutoff := ts(now().Add(-ChaseAfter))
	rows, err := q.QueryContext(ctx, `SELECT t.id FROM tasks t
JOIN stages cs ON cs.task_id = t.id AND cs.idx = t.stage
WHERE t.parent_id = ? AND t.requester_id = ? AND cs.assignee_id = ? AND t.id <> ?
  AND ((t.state IN ('open', 'waiting') AND t.returned_at IS NULL) OR t.done_at >= ? OR t.cancelled_at >= ?)
ORDER BY t.id`, parentID, a.ID, assignee.ID, selfID, cutoff, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		refs = append(refs, s.Ref(id))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, nil
	}
	pRef := s.Ref(parentID)
	return []string{fmt.Sprintf("父任务 %s 下已有 %d 张给 @%s 的未闭环或 24h 内关闭子单（%s）。如为补充提问、确认或重提审批，请改用 fixer wait %s \"...\" --on %s 或 fixer log %s \"@%s ...\"",
		pRef, len(refs), assignee.Name, strings.Join(refs, "、"), pRef, assignee.Name, pRef, assignee.Name)}, nil
}

func isMentionLead(r rune) bool {
	if r == 0 {
		return true
	}
	return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-')
}

func isMentionTail(r rune) bool {
	if r == 0 {
		return true
	}
	return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
}

func resolveMentionedMembers(ctx context.Context, tx *sql.Tx, explicit []string, content string) ([]Member, error) {
	seen := map[int64]struct{}{}
	var out []Member
	add := func(m Member) {
		if _, ok := seen[m.ID]; ok {
			return
		}
		seen[m.ID] = struct{}{}
		out = append(out, m)
	}
	for _, raw := range explicit {
		name := strings.TrimPrefix(strings.TrimSpace(raw), "@")
		if name == "" {
			continue
		}
		m, err := memberByName(ctx, tx, name)
		if err != nil {
			return nil, err
		}
		add(m)
	}
	if strings.Contains(content, "@") {
		var all []Member
		if err := eachRow(ctx, tx, `SELECT `+memberCols+memberFrom+` WHERE m.disabled = 0`, func(rows *sql.Rows) error {
			m, err := scanMember(rows)
			if err != nil {
				return err
			}
			all = append(all, m)
			return nil
		}); err != nil {
			return nil, err
		}
		sort.Slice(all, func(i, j int) bool {
			return utf8.RuneCountInString(all[i].Name) > utf8.RuneCountInString(all[j].Name)
		})
		for _, m := range all {
			if m.Name == "" {
				continue
			}
			needle := "@" + m.Name
			offset := 0
			for {
				idx := strings.Index(content[offset:], needle)
				if idx < 0 {
					break
				}
				pos := offset + idx
				var prev rune
				if pos > 0 {
					prev, _ = utf8.DecodeLastRuneInString(content[:pos])
				}
				end := pos + len(needle)
				var next rune
				if end < len(content) {
					next, _ = utf8.DecodeRuneInString(content[end:])
				}
				if isMentionLead(prev) && isMentionTail(next) {
					add(m)
					break
				}
				offset = pos + 1
			}
		}
	}
	return out, nil
}

func formatWaitLabel(on, what string) string {
	if on == "" {
		return "等 " + what
	}
	return "等 " + on + "：" + what
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func waitRef(id int64) string {
	return "W#" + strconv.FormatInt(id, 10)
}
