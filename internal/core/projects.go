package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

const projectSelect = `SELECT p.id, p.name, p.category, p.owner_id, o.name, p.goal, p.created_at,
  (SELECT COUNT(*) FROM tasks t WHERE t.project_id = p.id AND t.state = 'done'),
  (SELECT COUNT(*) FROM tasks t WHERE t.project_id = p.id AND t.state <> 'cancelled')
FROM projects p JOIN members o ON o.id = p.owner_id`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var created string
	err := sc.Scan(&p.ID, &p.Name, &p.Category, &p.OwnerID, &p.Owner, &p.Goal, &created, &p.Done, &p.Total)
	if err == nil {
		p.CreatedAt = parseTS(created)
	}
	return p, err
}

func projectByRef(ctx context.Context, q querier, ref string) (Project, error) {
	ref = strings.TrimSpace(ref)
	where := ` WHERE p.name = ?`
	if _, err := strconv.ParseInt(ref, 10, 64); err == nil {
		where = ` WHERE p.id = ?`
	}
	p, err := scanProject(q.QueryRowContext(ctx, projectSelect+where, ref))
	if isNoRows(err) {
		return p, NotFound("项目不存在：%s", ref)
	}
	return p, err
}

type ProjectInput struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Owner    string `json:"owner"`
	Goal     string `json:"goal"`
}

func (s *Service) CreateProject(ctx context.Context, a Actor, in ProjectInput) (Project, error) {
	var p Project
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return p, BadRequest("invalid_name", "项目名不能为空")
	}
	if _, err := strconv.ParseInt(in.Name, 10, 64); err == nil {
		return p, BadRequest("invalid_name", "项目名不能是纯数字")
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		ownerID := a.ID
		if in.Owner != "" {
			o, err := memberByName(ctx, tx, in.Owner)
			if err != nil {
				return err
			}
			ownerID = o.ID
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE name = ?`, in.Name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return BadRequest("name_taken", "项目已存在：%s", in.Name)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO projects (name, category, owner_id, goal, created_at) VALUES (?, ?, ?, ?, ?)`,
			in.Name, strings.TrimSpace(in.Category), ownerID, in.Goal, ts(now()))
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "project", subjectID: id, kind: "created", content: in.Name}); err != nil {
			return err
		}
		p, err = projectByRef(ctx, tx, strconv.FormatInt(id, 10))
		return err
	})
	return p, err
}

func (s *Service) Projects(ctx context.Context) ([]Project, []Category, error) {
	rows, err := s.DB.QueryContext(ctx, projectSelect+` ORDER BY p.category, p.name`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	projects := []Project{}
	byCat := map[string]*Category{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, nil, err
		}
		projects = append(projects, p)
		c := byCat[p.Category]
		if c == nil {
			c = &Category{Name: p.Category}
			byCat[p.Category] = c
		}
		c.Projects++
		c.Done += p.Done
		c.Total += p.Total
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	cats := make([]Category, 0, len(byCat))
	for _, c := range byCat {
		cats = append(cats, *c)
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Name < cats[j].Name })
	return projects, cats, nil
}

type Board struct {
	Project Project  `json:"project"`
	Columns []string `json:"columns"`
	Tasks   []Task   `json:"tasks"`
}

func (s *Service) ProjectBoard(ctx context.Context, a Actor, ref string) (Board, error) {
	var b Board
	p, err := projectByRef(ctx, s.DB, ref)
	if err != nil {
		return b, err
	}
	b.Project = p
	b.Tasks, err = s.loadTasks(ctx, s.DB, `t.project_id = ? ORDER BY t.state IN ('done','cancelled'), t.id DESC`, p.ID)
	if err != nil {
		return b, err
	}
	if err := s.Hide(ctx, a, b.Tasks); err != nil {
		return b, err
	}
	tpls, err := s.Templates(ctx, p.Category)
	if err != nil {
		return b, err
	}
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			b.Columns = append(b.Columns, name)
		}
	}
	for _, t := range tpls {
		if t.Category == p.Category {
			for _, st := range t.Stages {
				add(st)
			}
		}
	}
	for _, t := range b.Tasks {
		for _, st := range t.Stages {
			add(st.Name)
		}
	}
	if b.Columns == nil {
		b.Columns = []string{}
	}
	return b, nil
}

func (s *Service) Templates(ctx context.Context, category string) ([]Template, error) {
	q := `SELECT id, name, category, stages, created_at FROM templates`
	var args []any
	if category != "" {
		q += ` WHERE category = ? OR category = ''`
		args = append(args, category)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY category = '', category, name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		var t Template
		var stages, created string
		if err := rows.Scan(&t.ID, &t.Name, &t.Category, &stages, &created); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(stages), &t.Stages); err != nil {
			return nil, err
		}
		t.CreatedAt = parseTS(created)
		out = append(out, t)
	}
	return out, rows.Err()
}

func templateFor(ctx context.Context, q querier, name, category string) (Template, error) {
	var t Template
	var stages, created string
	err := q.QueryRowContext(ctx, `SELECT id, name, category, stages, created_at FROM templates WHERE name = ? AND (category = ? OR category = '') ORDER BY category = '' LIMIT 1`, name, category).
		Scan(&t.ID, &t.Name, &t.Category, &stages, &created)
	if isNoRows(err) {
		return t, NotFound("模板不存在：%s", name)
	}
	if err != nil {
		return t, err
	}
	t.CreatedAt = parseTS(created)
	return t, json.Unmarshal([]byte(stages), &t.Stages)
}

type TemplateInput struct {
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Stages   []string `json:"stages"`
}

func (s *Service) AddTemplate(ctx context.Context, a Actor, in TemplateInput) (Template, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.TrimSpace(in.Category)
	if in.Name == "" {
		return Template{}, BadRequest("invalid_name", "模板名不能为空")
	}
	if err := checkStageNames(in.Stages); err != nil {
		return Template{}, err
	}
	body, err := json.Marshal(in.Stages)
	if err != nil {
		return Template{}, err
	}
	var t Template
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM templates WHERE name = ? AND category = ?`, in.Name, in.Category).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return BadRequest("name_taken", "模板已存在：%s", in.Name)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO templates (name, category, stages, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
			in.Name, in.Category, string(body), a.ID, ts(now()))
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		scope := in.Category
		if scope == "" {
			scope = "通用"
		}
		if err := writeRecord(ctx, tx, a, rec{subject: "template", subjectID: id, kind: "created", content: in.Name + "（" + scope + "）：" + strings.Join(in.Stages, " → ")}); err != nil {
			return err
		}
		t, err = templateFor(ctx, tx, in.Name, in.Category)
		return err
	})
	return t, err
}

func (s *Service) DeleteTemplate(ctx context.Context, a Actor, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM templates WHERE id = ?`, id).Scan(&name)
		if isNoRows(err) {
			return NotFound("模板不存在")
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM templates WHERE id = ?`, id); err != nil {
			return err
		}
		return writeRecord(ctx, tx, a, rec{subject: "template", subjectID: id, kind: "closed", content: "删除模板 " + name})
	})
}

func checkStageNames(names []string) error {
	if len(names) == 0 {
		return BadRequest("invalid_stages", "至少需要一个环节")
	}
	seen := map[string]bool{}
	for _, n := range names {
		if n == "" || strings.TrimSpace(n) != n || strings.ContainsAny(n, ",:=") {
			return BadRequest("invalid_stages", "环节名无效：%q", n)
		}
		if seen[n] {
			return BadRequest("invalid_stages", "环节重复：%s", n)
		}
		seen[n] = true
	}
	return nil
}
