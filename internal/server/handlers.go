package server

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/auth/providers", s.providers)
	mux.HandleFunc("POST /api/auth/token", s.tokenLogin)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/auth/dingtalk/inapp", s.dingtalkInApp)
	mux.HandleFunc("GET /auth/dingtalk", s.dingtalkStart)
	mux.HandleFunc("GET /auth/dingtalk/callback", s.dingtalkCallback)
	mux.HandleFunc("GET /auth/oidc", s.oidcStart)
	mux.HandleFunc("GET /auth/oidc/callback", s.oidcCallback)
	mux.HandleFunc("GET /api/version", s.versionInfo)

	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("GET /api/me/tokens", s.auth(s.myTokens))
	mux.HandleFunc("POST /api/me/tokens", s.auth(s.createMyToken))
	mux.HandleFunc("DELETE /api/tokens/{id}", s.auth(s.deleteToken))
	mux.HandleFunc("GET /api/task-page", s.auth(s.taskPage))
	mux.HandleFunc("GET /api/overview", s.auth(s.overview))
	mux.HandleFunc("GET /api/mine", s.auth(s.mine))
	mux.HandleFunc("GET /api/ready", s.auth(s.ready))
	mux.HandleFunc("GET /api/notices", s.auth(s.notices))
	mux.HandleFunc("GET /api/notices/unread", s.auth(s.unreadNotices))
	mux.HandleFunc("POST /api/notices/read", s.auth(s.readNotices))
	mux.HandleFunc("GET /api/waits", s.auth(s.waits))
	mux.HandleFunc("GET /api/members", s.auth(s.members))

	mux.HandleFunc("GET /api/projects", s.auth(s.projects))
	mux.HandleFunc("POST /api/projects", s.auth(s.createProject))
	mux.HandleFunc("GET /api/projects/{ref}", s.auth(s.project))
	mux.HandleFunc("GET /api/templates", s.auth(s.templates))
	mux.HandleFunc("POST /api/templates", s.auth(s.createTemplate))
	mux.HandleFunc("DELETE /api/templates/{id}", s.auth(s.deleteTemplate))

	mux.HandleFunc("GET /api/tasks", s.auth(s.tasks))
	mux.HandleFunc("POST /api/tasks", s.auth(s.createTask))
	mux.HandleFunc("GET /api/tasks/batch", s.auth(s.taskBatch))
	mux.HandleFunc("GET /api/tasks/{ref}", s.auth(s.task))
	mux.HandleFunc("POST /api/tasks/{ref}/pass", s.auth(s.taskAction(s.pass)))
	mux.HandleFunc("POST /api/tasks/{ref}/reject", s.auth(s.taskAction(s.reject)))
	mux.HandleFunc("POST /api/tasks/{ref}/wait", s.auth(s.taskAction(s.wait)))
	mux.HandleFunc("POST /api/tasks/{ref}/log", s.auth(s.taskAction(s.log)))
	mux.HandleFunc("POST /api/tasks/{ref}/done", s.auth(s.taskAction(s.done)))
	mux.HandleFunc("POST /api/tasks/{ref}/cancel", s.auth(s.taskAction(s.cancelTask)))
	mux.HandleFunc("POST /api/tasks/{ref}/reopen", s.auth(s.taskAction(s.reopen)))
	mux.HandleFunc("POST /api/tasks/{ref}/return", s.auth(s.taskAction(s.returnTask)))
	mux.HandleFunc("POST /api/tasks/{ref}/assign", s.auth(s.taskAction(s.assign)))
	mux.HandleFunc("POST /api/tasks/{ref}/claim", s.auth(s.taskAction(s.claim)))
	mux.HandleFunc("POST /api/tasks/{ref}/check", s.auth(s.taskAction(s.check)))
	mux.HandleFunc("POST /api/tasks/{ref}/confidential", s.auth(s.taskAction(s.confidential)))
	mux.HandleFunc("POST /api/tasks/{ref}/edit", s.auth(s.taskAction(s.edit)))

	mux.HandleFunc("POST /api/admin/members", s.admin(s.createMember))
	mux.HandleFunc("PATCH /api/admin/members/{id}", s.auth(s.updateMember))
	mux.HandleFunc("DELETE /api/admin/members/{id}", s.admin(s.deleteMember))
	mux.HandleFunc("GET /api/admin/members/{id}/tokens", s.admin(s.memberTokens))
	mux.HandleFunc("POST /api/admin/members/{id}/tokens", s.admin(s.createMemberToken))
	mux.HandleFunc("POST /api/admin/sync/avatars", s.admin(s.syncAvatars))
	mux.HandleFunc("GET /api/admin/sync/dingtalk", s.admin(s.dingtalkOrg))
	mux.HandleFunc("POST /api/admin/sync/dingtalk", s.admin(s.syncDingTalk))
	mux.HandleFunc("GET /api/admin/config", s.admin(s.getConfig))
	mux.HandleFunc("PUT /api/admin/config", s.admin(s.putConfig))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, core.NotFound("接口不存在：%s %s", r.Method, r.URL.Path))
	})
	mux.Handle("/", s.static())
	return mux
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, core.BadRequest("bad_request", "编号无效")
	}
	return id, nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{"member": a.Member, "id_prefix": s.config().IDPrefix, "handler_url": os.Getenv("FIXER_HANDLER_URL")})
}

func (s *Server) myTokens(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	ts, err := s.svc.Tokens(r.Context(), a, a.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func parseExpiry(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t, nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		end := t.Add(24*time.Hour - time.Second)
		return &end, nil
	}
	return nil, core.BadRequest("invalid_expiry", "过期时间格式无效（用 YYYY-MM-DD 或 RFC3339）")
}

func (s *Server) createMyToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label     string `json:"label"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	exp, err := parseExpiry(in.ExpiresAt)
	if err != nil {
		writeErr(w, err)
		return
	}
	a := actorFrom(r)
	tok, err := s.svc.CreateToken(r.Context(), a, a.ID, in.Label, exp)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"token": tok})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.svc.DeleteToken(r.Context(), actorFrom(r), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	if raw := r.URL.Query().Get("week"); raw != "" {
		week, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeErr(w, core.BadRequest("invalid_date", "日期无效"))
			return
		}
		data, err := s.svc.Summary(r.Context(), week)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
		return
	}
	rows, err := s.svc.Overview(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) mine(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	ready, err := s.svc.Ready(r.Context(), a.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	waiting, err := s.svc.Tasks(r.Context(), a, core.TaskFilter{Assignee: a.Name, State: "waiting"})
	if err != nil {
		writeErr(w, err)
		return
	}
	raised, err := s.svc.Tasks(r.Context(), a, core.TaskFilter{Requester: a.Name, State: "active"})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ready": ready, "waiting": waiting, "raised": raised})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.Ready(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) notices(w http.ResponseWriter, r *http.Request) {
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, e := strconv.Atoi(raw)
		if e != nil || offset < 0 {
			writeErr(w, core.BadRequest("invalid_offset", "分页位置无效"))
			return
		}
		data, err := s.svc.RecentNotices(r.Context(), actorFrom(r), offset)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
		return
	}
	q := r.URL.Query()
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := s.svc.Notices(r.Context(), actorFrom(r), after, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) unreadNotices(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.UnreadNoticeCount(r.Context(), actorFrom(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unread": n})
}

func (s *Server) readNotices(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.svc.MarkNoticesRead(r.Context(), actorFrom(r), in.IDs, in.All); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) waits(w http.ResponseWriter, r *http.Request) {
	ts, err := s.svc.Waits(r.Context(), actorFrom(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	ms, err := s.svc.Members(r.Context(), actorFrom(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ms)
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	ps, cats, err := s.svc.Projects(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": ps, "categories": cats})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var in core.ProjectInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	p, err := s.svc.CreateProject(r.Context(), actorFrom(r), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.ProjectBoard(r.Context(), actorFrom(r), r.PathValue("ref"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request) {
	ts, err := s.svc.Templates(r.Context(), r.URL.Query().Get("category"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request) {
	var in core.TemplateInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	t, err := s.svc.AddTemplate(r.Context(), actorFrom(r), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.svc.DeleteTemplate(r.Context(), actorFrom(r), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) taskPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, err := strconv.Atoi(q.Get("offset"))
	if err != nil || offset < 0 {
		writeErr(w, core.BadRequest("invalid_offset", "分页位置无效"))
		return
	}
	f := core.TaskFilter{Assignee: q.Get("assignee"), Requester: q.Get("requester"), WaitingOn: q.Get("waiting_on"), Project: q.Get("project"), Search: q.Get("search")}
	page, err := s.svc.TaskPage(r.Context(), actorFrom(r), f, q.Get("scope"), q.Get("state"), q.Get("since"), offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	me := actorFrom(r).Name
	who := func(k string) string {
		if v := q.Get(k); v != "me" {
			return v
		}
		return me
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	ts, err := s.svc.Tasks(r.Context(), actorFrom(r), core.TaskFilter{
		Project: q.Get("project"), Assignee: who("assignee"), Requester: who("requester"), WaitingOn: who("waiting_on"),
		State: q.Get("state"), Search: q.Get("search"), Limit: limit,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var in core.NewTaskInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")
	t, notices, err := s.svc.NewTask(r.Context(), actorFrom(r), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.notify(notices)
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) task(w http.ResponseWriter, r *http.Request) {
	id, err := s.svc.ParseRef(r.PathValue("ref"))
	if err != nil {
		writeErr(w, err)
		return
	}
	var d core.TaskDetail
	if raw := r.URL.Query().Get("records_offset"); raw != "" {
		offset, e := strconv.Atoi(raw)
		if e != nil || offset < 0 {
			writeErr(w, core.BadRequest("invalid_offset", "分页位置无效"))
			return
		}
		d, err = s.svc.DetailPage(r.Context(), actorFrom(r), id, offset)
	} else {
		d, err = s.svc.TaskDetail(r.Context(), actorFrom(r), id)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) taskBatch(w http.ResponseWriter, r *http.Request) {
	refs := r.URL.Query()["ref"]
	if len(refs) == 0 {
		writeErr(w, core.BadRequest("missing_refs", "至少提供一个单号：fixer show FX-1 FX-2"))
		return
	}
	ids := make([]int64, len(refs))
	for i, ref := range refs {
		id, err := s.svc.ParseRef(ref)
		if err != nil {
			writeErr(w, err)
			return
		}
		ids[i] = id
	}
	details, err := s.svc.TaskDetails(r.Context(), actorFrom(r), ids)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, details)
}

type actionFn func(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error)

func (s *Server) taskAction(fn actionFn) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := s.svc.ParseRef(r.PathValue("ref"))
		if err != nil {
			writeErr(w, err)
			return
		}
		a := actorFrom(r)
		t, notices, err := fn(r, a, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		s.notify(notices)
		ts := []core.Task{t}
		if err := s.svc.Hide(r.Context(), a, ts); err != nil {
			writeErr(w, err)
			return
		}
		t = ts[0]
		writeJSON(w, http.StatusOK, t)
	}
}

func (s *Server) pass(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Result string `json:"result"`
		To     string `json:"to"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Pass(r.Context(), a, id, in.Result, in.To)
}

func (s *Server) reject(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Reason string `json:"reason"`
		To     string `json:"to"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Reject(r.Context(), a, id, in.Reason, in.To)
}

func (s *Server) wait(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in core.WaitInput
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.WaitWithOpts(r.Context(), a, id, in)
}

func (s *Server) log(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Content     string   `json:"content"`
		Due         *string  `json:"due"`
		Next        string   `json:"next"`
		NextCheckAt string   `json:"next_check_at"`
		Progress    *int     `json:"progress"`
		WaitID      *int64   `json:"wait_id"`
		Mentions    []string `json:"mentions"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	if in.Due != nil {
		return core.Task{}, nil, core.BadRequest("due_immutable", "截止时间创建后不能修改，也不能延期")
	}
	next := in.Next
	if in.NextCheckAt != "" {
		if next != "" && next != in.NextCheckAt {
			return core.Task{}, nil, core.BadRequest("invalid_next", "next 和 next_check_at 不能同时指定不同值")
		}
		next = in.NextCheckAt
	}
	return s.svc.LogWithOpts(r.Context(), a, id, core.LogInput{
		Content:  in.Content,
		Next:     next,
		Progress: in.Progress,
		WaitID:   in.WaitID,
		Mentions: in.Mentions,
	})
}

func (s *Server) done(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Result string `json:"result"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Done(r.Context(), a, id, in.Result)
}

func (s *Server) cancelTask(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Cancel(r.Context(), a, id, in.Reason)
}

func (s *Server) reopen(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Reopen(r.Context(), a, id, in.Reason)
}

func (s *Server) returnTask(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Return(r.Context(), a, id, in.Reason)
}

func (s *Server) assign(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		To    string `json:"to"`
		Stage string `json:"stage"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Assign(r.Context(), a, id, in.To, in.Stage)
}

func (s *Server) claim(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		As string `json:"as"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Claim(r.Context(), a, id, in.As)
}

func (s *Server) check(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Index int  `json:"index"`
		Undo  bool `json:"undo"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Check(r.Context(), a, id, in.Index, in.Undo)
}

func (s *Server) confidential(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in struct {
		Confidential bool `json:"confidential"`
	}
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.SetConfidential(r.Context(), a, id, in.Confidential)
}

func (s *Server) edit(r *http.Request, a core.Actor, id int64) (core.Task, []core.Notice, error) {
	var in core.EditInput
	if err := readJSON(r, &in); err != nil {
		return core.Task{}, nil, err
	}
	return s.svc.Edit(r.Context(), a, id, in)
}

func (s *Server) createMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Owner string `json:"owner"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	m, tok, err := s.svc.CreateMember(r.Context(), actorFrom(r), in.Kind, in.Name, in.Owner)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"member": m, "token": tok})
}

func (s *Server) updateMember(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in core.MemberPatch
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	m, err := s.svc.UpdateMember(r.Context(), actorFrom(r), id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) deleteMember(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.svc.DeleteMember(r.Context(), actorFrom(r), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) memberTokens(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	ts, err := s.svc.Tokens(r.Context(), actorFrom(r), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) createMemberToken(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Label     string `json:"label"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	exp, err := parseExpiry(in.ExpiresAt)
	if err != nil {
		writeErr(w, err)
		return
	}
	tok, err := s.svc.CreateToken(r.Context(), actorFrom(r), id, in.Label, exp)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"token": tok})
}

func (s *Server) dingtalkOrg(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.BadRequest("dingtalk_disabled", "服务端没有配置钉钉"))
		return
	}
	dept := int64(1)
	if v := r.URL.Query().Get("dept"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErr(w, core.BadRequest("bad_request", "部门编号无效"))
			return
		}
		dept = id
	}
	depts, users, err := dt.department(r.Context(), dept)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"departments": depts, "users": users})
}

func (s *Server) syncAvatars(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.BadRequest("dingtalk_disabled", "服务端没有配置钉钉"))
		return
	}
	ctx := r.Context()
	members, err := s.svc.Members(ctx, actorFrom(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	updated := 0
	for _, m := range members {
		if m.Kind != "agent" || m.Disabled || m.Avatar != "" || m.DingTalkUserID == "" {
			continue
		}
		u, err := dt.user(ctx, m.DingTalkUserID)
		if err != nil {
			writeErr(w, err)
			return
		}
		if u.Avatar == "" {
			continue
		}
		res, err := s.svc.DB.ExecContext(ctx, `UPDATE members SET avatar=? WHERE id=? AND dingtalk_userid=? AND avatar=''`, u.Avatar, m.ID, m.DingTalkUserID)
		if err != nil {
			writeErr(w, err)
			return
		}
		n, err := res.RowsAffected()
		if err != nil {
			writeErr(w, err)
			return
		}
		updated += int(n)
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": updated})
}

func (s *Server) syncDingTalk(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.BadRequest("dingtalk_disabled", "服务端没有配置钉钉"))
		return
	}
	var in struct {
		Departments []int64  `json:"departments"`
		Users       []string `json:"users"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if len(in.Departments) == 0 && len(in.Users) == 0 {
		writeErr(w, core.BadRequest("nothing_selected", "请选择要导入的部门或人"))
		return
	}
	users, err := dt.orgUsers(r.Context(), in.Departments)
	if err != nil {
		writeErr(w, err)
		return
	}
	for _, id := range in.Users {
		u, err := dt.user(r.Context(), id)
		if err != nil {
			writeErr(w, err)
			return
		}
		users = append(users, u)
	}
	created, updated, err := s.svc.SyncOrg(r.Context(), actorFrom(r), users)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"seen": len(users), "created": created, "updated": updated})
}

type configView struct {
	BaseURL  string `json:"base_url"`
	DingTalk struct {
		ClientID        string `json:"client_id"`
		ClientSecret    string `json:"client_secret"`
		ClientSecretSet bool   `json:"client_secret_set"`
		CorpID          string `json:"corp_id"`
		AgentID         int64  `json:"agent_id"`
	} `json:"dingtalk"`
	OIDC struct {
		Name            string `json:"name"`
		Issuer          string `json:"issuer"`
		ClientID        string `json:"client_id"`
		ClientSecret    string `json:"client_secret"`
		ClientSecretSet bool   `json:"client_secret_set"`
	} `json:"oidc"`
	Webhook      WebhookConfig `json:"webhook"`
	CallbackURLs []string      `json:"callback_urls"`
	ConfigPath   string        `json:"config_path"`
}

func (s *Server) view(cfg Config) configView {
	var v configView
	v.BaseURL = cfg.BaseURL
	v.DingTalk.ClientID = cfg.DingTalk.ClientID
	v.DingTalk.ClientSecretSet = cfg.DingTalk.ClientSecret != ""
	v.DingTalk.CorpID = cfg.DingTalk.CorpID
	v.DingTalk.AgentID = cfg.DingTalk.AgentID
	v.OIDC.Name = cfg.OIDC.Name
	v.OIDC.Issuer = cfg.OIDC.Issuer
	v.OIDC.ClientID = cfg.OIDC.ClientID
	v.OIDC.ClientSecretSet = cfg.OIDC.ClientSecret != ""
	v.Webhook = cfg.Webhook
	base := s.BaseURL()
	v.CallbackURLs = []string{base + "/auth/dingtalk/callback", base + "/auth/oidc/callback"}
	v.ConfigPath = s.cfgPath
	return v
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.view(s.config()))
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	var in configView
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	cfg := s.config()
	cfg.BaseURL = in.BaseURL
	cfg.DingTalk.ClientID = in.DingTalk.ClientID
	if in.DingTalk.ClientSecret != "" {
		cfg.DingTalk.ClientSecret = in.DingTalk.ClientSecret
	}
	cfg.DingTalk.CorpID = in.DingTalk.CorpID
	cfg.DingTalk.AgentID = in.DingTalk.AgentID
	cfg.OIDC.Name = in.OIDC.Name
	cfg.OIDC.Issuer = in.OIDC.Issuer
	cfg.OIDC.ClientID = in.OIDC.ClientID
	if in.OIDC.ClientSecret != "" {
		cfg.OIDC.ClientSecret = in.OIDC.ClientSecret
	}
	cfg.Webhook = in.Webhook
	if err := SaveConfig(s.cfgPath, cfg); err != nil {
		writeErr(w, err)
		return
	}
	s.apply(cfg)
	if err := s.svc.RecordConfig(r.Context(), actorFrom(r), "修改登录与通知配置"); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.view(cfg))
}
