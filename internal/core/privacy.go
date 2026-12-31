package core

import (
	"context"
	"database/sql"
)

const HiddenTitle = "保密任务"
const HiddenNoticeTitle = "保密任务（请登录查看）"

type viewer struct {
	a      Actor
	owners map[int64]int64
}

func viewerFrom(ctx context.Context, q querier, a Actor) (viewer, error) {
	v := viewer{a: a, owners: map[int64]int64{}}
	if a.IsAdmin {
		return v, nil
	}
	err := eachRow(ctx, q, `SELECT id, owner_id FROM members WHERE owner_id IS NOT NULL`, func(rows *sql.Rows) error {
		var id, owner int64
		if err := rows.Scan(&id, &owner); err != nil {
			return err
		}
		v.owners[id] = owner
		return nil
	})
	return v, err
}

func (s *Service) viewer(ctx context.Context, a Actor) (viewer, error) {
	return viewerFrom(ctx, s.DB, a)
}

func (v viewer) sees(t *Task) bool {
	if !t.Confidential || v.a.IsAdmin {
		return true
	}
	ids := []int64{t.RequesterID}
	for _, st := range t.Stages {
		ids = append(ids, st.AssigneeID)
	}
	if t.WaitingOnID != nil {
		ids = append(ids, *t.WaitingOnID)
	}
	for _, w := range t.Waits {
		if w.OnMemberID != nil {
			ids = append(ids, *w.OnMemberID)
		}
	}
	for _, id := range ids {
		if id == v.a.ID || v.owners[id] == v.a.ID {
			return true
		}
	}
	return false
}

func (v viewer) hide(ts []Task) {
	for i := range ts {
		t := &ts[i]
		if v.sees(t) {
			continue
		}
		t.Title, t.Description, t.Result, t.WaitingFor, t.Waits, t.Warnings, t.LastRecord = HiddenTitle, "", "", "", nil, nil, nil
		for j := range t.Stages {
			t.Stages[j].Result = ""
		}
		for j := range t.Criteria {
			t.Criteria[j].Text = ""
		}
	}
}

func (s *Service) Hide(ctx context.Context, a Actor, ts []Task) error {
	v, err := s.viewer(ctx, a)
	if err == nil {
		v.hide(ts)
	}
	return err
}
