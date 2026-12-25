package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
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
