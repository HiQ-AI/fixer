package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HiQ-AI/fixer/internal/core"
)

func TestSafeNoticeRedactsConfidential(t *testing.T) {
	n := core.Notice{
		Kind:         "turn",
		Ref:          "FX-42",
		Title:        "保密收购案 · 审核",
		From:         "agentA",
		Body:         "敏感正文",
		Confidential: true,
	}
	got := safeNotice(n)
	if got.Title != core.HiddenNoticeTitle || got.Body != "" {
		t.Fatalf("expected redacted notice, got %+v", got)
	}
	if strings.Contains(noticeTitle(got), "收购案") {
		t.Fatalf("noticeTitle leaked confidential text: %q", noticeTitle(got))
	}

	var received map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := &Server{http: srv.Client()}
	if err := s.postWebhook(context.Background(), srv.URL, got, noticeTitle(got), "https://fixer.example/tasks/FX-42"); err != nil {
		t.Fatal(err)
	}
	if received["task_title"] != core.HiddenNoticeTitle || received["body"] != "" {
		t.Fatalf("webhook payload leaked confidential data: %+v", received)
	}
	if received["task"] != "FX-42" {
		t.Fatalf("webhook should keep task ref, got %+v", received["task"])
	}
}
