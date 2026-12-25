package core

import (
	"context"
	"database/sql"
	"time"
)

type OverviewTask struct {
	Project int64  `json:"project"`
	Member  int64  `json:"member"`
	State   string `json:"state"`
	Waiting string `json:"waiting"`
	Created string `json:"created"`
	Due     string `json:"due"`
	Done    string `json:"done"`
}

func (s *Service) Overview(ctx context.Context) ([]OverviewTask, error) {
	result := []OverviewTask{}
	err := eachRow(ctx, s.DB, `SELECT t.project_id, cs.assignee_id, t.state, COALESCE(w.name,''), t.created_at, COALESCE(t.due_at,''), COALESCE(t.done_at,'')
 FROM tasks t JOIN stages cs ON cs.task_id=t.id AND cs.idx=t.stage
 LEFT JOIN members w ON w.id=t.waiting_on_id
 WHERE t.state IN ('open', 'waiting') OR (t.state = 'done' AND t.done_at >= strftime('%Y-%m-%dT%H:%M:%fZ','now','-22 days'))`, func(rows *sql.Rows) error {
		var item OverviewTask
		if err := rows.Scan(&item.Project, &item.Member, &item.State, &item.Waiting, &item.Created, &item.Due, &item.Done); err != nil {
			return err
		}
		result = append(result, item)
		return nil
	})
	return result, err
}

type Stats struct {
	Active    int             `json:"active"`
	Waiting   int             `json:"waiting"`
	Late      int             `json:"late"`
	Done      int             `json:"done"`
	Targets   map[string]bool `json:"targets,omitempty"`
	People    map[int64]bool  `json:"people,omitempty"`
	Weeks     [3]int          `json:"weeks"`
	Completed [3]int          `json:"completed"`
}

func (s *Service) Summary(ctx context.Context, week time.Time) (any, error) {
	rows, err := s.Overview(ctx)
	if err != nil {
		return nil, err
	}
	var total Stats
	members, projects := map[int64]*Stats{}, map[int64]*Stats{}
	stamp := ts(now())
	for _, r := range rows {
		if members[r.Member] == nil {
			members[r.Member] = &Stats{Targets: map[string]bool{}}
		}
		if projects[r.Project] == nil {
			projects[r.Project] = &Stats{People: map[int64]bool{}}
		}
		m, p := members[r.Member], projects[r.Project]
		if r.State != "done" || r.Done >= ts(week) {
			p.People[r.Member] = true
		}
		if r.State == "waiting" {
			m.Targets[r.Waiting] = true
		}
		for _, v := range []*Stats{&total, p, m} {
			if r.State == "done" {
				if r.Done >= ts(week) {
					v.Done++
				}
				continue
			}
			v.Active++
			if r.State == "waiting" {
				v.Waiting++
			}
			if r.Due != "" && r.Due < stamp {
				v.Late++
			}
		}
		for i := range m.Weeks {
			start := week.AddDate(0, 0, (i-2)*7)
			end := ts(start.AddDate(0, 0, 7))
			if r.Created < end && (r.Done == "" || r.Done >= ts(start)) {
				m.Weeks[i]++
				if r.Done != "" && r.Done < end {
					m.Completed[i]++
				}
			}
		}
	}
	return map[string]any{"total": total, "members": members, "projects": projects}, nil
}
