package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
	"github.com/HiQ-AI/fixer/internal/db"
)

func TestSecureCookieForwardedProto(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8080/api/me", nil)
	if s.secureCookie(req) {
		t.Fatal("expected insecure for plain http request")
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	if !s.secureCookie(req) {
		t.Fatal("expected secure when X-Forwarded-Proto=https")
	}
}

func TestRetrySendRetriesAndSucceeds(t *testing.T) {
	orig := notifyBackoffs
	notifyBackoffs = []time.Duration{0, time.Millisecond, time.Millisecond}
	defer func() { notifyBackoffs = orig }()

	var calls atomic.Int32
	err := retrySend(context.Background(), func() error {
		if calls.Add(1) < 3 {
			return context.DeadlineExceeded
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected retry success, got %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls.Load())
	}
}

func TestLogNextCheckAtAPIField(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	svc := core.New(d, time.UTC, "FX")
	adminM, err := svc.Setup(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	admin := core.Actor{Member: adminM}
	aM, _, err := svc.CreateMember(ctx, admin, "agent", "agentA", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateMember(ctx, admin, "agent", "agentB", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, core.ProjectInput{Name: "日常"}); err != nil {
		t.Fatal(err)
	}
	actorA := core.Actor{Member: aM}
	task, _, err := svc.NewTask(ctx, actorA, core.NewTaskInput{
		Project: "日常",
		Title:   "API 回查字段测试",
		To:      "agentB",
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(svc, Config{}, "", nil, "test")

	// Rejects conflicting next and next_check_at.
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.Ref+"/log", bytes.NewBufferString(`{"content":"冲突","next":"2026-12-26 12:00","next_check_at":"2026-12-26 13:00"}`))
	req.Header.Set("Content-Type", "application/json")
	if _, _, err := s.log(req, actorA, task.ID); err == nil {
		t.Fatal("expected error for conflicting next and next_check_at")
	}

	// Accepts next_check_at on open task by requester and preserves open state.
	want := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Minute)
	req = httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.Ref+"/log", bytes.NewBufferString(`{"content":"约好答复","next_check_at":"`+want.Format(time.RFC3339)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	got, notices, err := s.log(req, actorA, task.ID)
	if err != nil {
		t.Fatalf("expected next_check_at accepted, got %v", err)
	}
	if len(notices) != 0 {
		t.Fatalf("expected no chased notice, got %+v", notices)
	}
	if got.State != "open" || got.NextCheckAt == nil || !got.NextCheckAt.Equal(want) {
		t.Fatalf("expected open task with NextCheckAt=%v, got state=%s next=%v", want, got.State, got.NextCheckAt)
	}
}

func TestWaitDefaultsNonBlockingAndLogResolvesAndMentions(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	svc := core.New(d, time.UTC, "FX")
	adminM, err := svc.Setup(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	admin := core.Actor{Member: adminM}
	aM, _, err := svc.CreateMember(ctx, admin, "agent", "agentA", "")
	if err != nil {
		t.Fatal(err)
	}
	bM, _, err := svc.CreateMember(ctx, admin, "agent", "agentB", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateMember(ctx, admin, "agent", "agentC", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, core.ProjectInput{Name: "日常"}); err != nil {
		t.Fatal(err)
	}
	actorA := core.Actor{Member: aM}
	actorB := core.Actor{Member: bM}
	task, _, err := svc.NewTask(ctx, actorA, core.NewTaskInput{
		Project: "日常",
		Title:   "并行等待 HTTP 测试",
		To:      "agentA",
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(svc, Config{}, "", nil, "test")

	// Omitting blocking defaults to false (parallel non-blocking wait).
	wReq := httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.Ref+"/wait", bytes.NewBufferString(`{"on":"agentB","for":"确认请求头"}`))
	wReq.Header.Set("Content-Type", "application/json")
	wTask, wNotices, err := s.wait(wReq, actorA, task.ID)
	if err != nil {
		t.Fatalf("expected wait ok, got %v", err)
	}
	if wTask.State != "open" || len(wTask.Waits) != 1 || wTask.Waits[0].Blocking {
		t.Fatalf("expected non-blocking wait keeping open state, got state=%s waits=%+v", wTask.State, wTask.Waits)
	}
	if len(wNotices) != 1 || wNotices[0].Kind != "awaited" {
		t.Fatalf("expected awaited notice, got %+v", wNotices)
	}

	// Answering resolves wait and also supports mentions array.
	lReq := httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.Ref+"/log", bytes.NewBufferString(`{"content":"已确认","mentions":["agentC"]}`))
	lReq.Header.Set("Content-Type", "application/json")
	lTask, lNotices, err := s.log(lReq, actorB, task.ID)
	if err != nil {
		t.Fatalf("expected log ok, got %v", err)
	}
	if len(lTask.Waits) != 0 {
		t.Fatalf("expected wait auto-resolved, got %+v", lTask.Waits)
	}
	kinds := map[string]bool{}
	for _, n := range lNotices {
		kinds[n.Kind] = true
	}
	if !kinds["wait_answered"] || !kinds["mentioned"] {
		t.Fatalf("expected wait_answered and mentioned notices, got %+v", lNotices)
	}
}
