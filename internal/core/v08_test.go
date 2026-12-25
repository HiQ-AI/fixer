package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWave2DescriptionCancelIdempotencyAndOptimisticLock(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// Description + Idempotency-Key
	t1, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project:        "日常",
		Title:          "短标题",
		Description:    "这是详细正文，包含多行说明\n第二行",
		To:             "agentB",
		AC:             []string{"条件一", "条件二"},
		IdempotencyKey: "req-idem-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	t1Dup, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project:        "日常",
		Title:          "短标题重复",
		To:             "agentB",
		IdempotencyKey: "req-idem-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if t1Dup.ID != t1.ID {
		t.Fatalf("expected idempotent task ID %d, got %d", t1.ID, t1Dup.ID)
	}

	// Conflicting actor reusing key gets 409
	_, _, err = f.svc.NewTask(ctx, f.agentB, NewTaskInput{
		Project:        "日常",
		Title:          "冲突",
		To:             "agentC",
		IdempotencyKey: "req-idem-1",
	})
	assertCode(t, err, "idempotency_conflict")

	// Search by ref and description
	foundByRef, err := f.svc.Tasks(ctx, f.agentA, TaskFilter{Search: t1.Ref, State: "all"})
	if err != nil || len(foundByRef) != 1 || foundByRef[0].ID != t1.ID {
		t.Fatalf("search by ref %q failed: %+v err=%v", t1.Ref, foundByRef, err)
	}
	foundByDesc, err := f.svc.Tasks(ctx, f.agentA, TaskFilter{Search: "第二行", State: "all"})
	if err != nil || len(foundByDesc) != 1 || foundByDesc[0].ID != t1.ID {
		t.Fatalf("search by description failed: %+v err=%v", foundByDesc, err)
	}

	// Check criterion 1, then Edit AC preserving checked state on unchanged item
	checked, _, err := f.svc.Check(ctx, f.agentB, t1.ID, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	newDesc := "更新后的正文"
	newAC := []string{"条件一", "新条件三"}
	stale := t1.UpdatedAt.Add(-time.Minute).Format("2006-01-02T15:04:05.000Z")
	_, _, err = f.svc.Edit(ctx, f.agentA, t1.ID, EditInput{Description: &newDesc, ExpectedUpdatedAt: &stale})
	assertCode(t, err, "conflict")

	exp := checked.UpdatedAt.Format("2006-01-02T15:04:05.000Z")
	edited, _, err := f.svc.Edit(ctx, f.agentA, t1.ID, EditInput{Description: &newDesc, AC: &newAC, ExpectedUpdatedAt: &exp})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Description != newDesc || !edited.Criteria[0].Checked || edited.Criteria[1].Checked {
		t.Fatalf("expected kept tick on criterion 1 and unchecked new criterion, got %+v", edited)
	}

	// Cancel task: excluded from done and project total
	cancelled, _, err := f.svc.Cancel(ctx, f.alice, t1.ID, "需求撤销")
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.State != "cancelled" || cancelled.CancelledAt == nil {
		t.Fatalf("expected cancelled state, got %+v", cancelled)
	}
	projs, _, err := f.svc.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if projs[0].Done != 0 || projs[0].Total != 0 {
		t.Fatalf("cancelled task should not count in project done/total, got %+v", projs[0])
	}
	page, err := f.svc.TaskPage(ctx, f.admin, TaskFilter{}, "all", "cancelled", "", 0)
	if err != nil || page.Total != 1 || page.Counts["cancelled"] != 1 || page.Counts["active"] != 0 {
		t.Fatalf("unexpected cancelled TaskPage: %+v err=%v", page, err)
	}

	// Reopen from cancelled works
	reopened, _, err := f.svc.Reopen(ctx, f.agentA, t1.ID, "恢复需求")
	if err != nil {
		t.Fatal(err)
	}
	if reopened.State != "open" || reopened.CancelledAt != nil {
		t.Fatalf("expected open after reopen from cancelled, got %+v", reopened)
	}

	// Notices unread + mark read
	unread, err := f.svc.UnreadNoticeCount(ctx, f.agentB)
	if err != nil || unread == 0 {
		t.Fatalf("expected unread notices for agentB, got %d err=%v", unread, err)
	}
	if err := f.svc.MarkNoticesRead(ctx, f.agentB, nil, true); err != nil {
		t.Fatal(err)
	}
	unreadAfter, err := f.svc.UnreadNoticeCount(ctx, f.agentB)
	if err != nil || unreadAfter != 0 {
		t.Fatalf("expected 0 unread notices after mark-all, got %d err=%v", unreadAfter, err)
	}
}

func TestTokenExpiryThrottleAndRevokeAudit(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// Expired token cannot be created
	past := time.Now().Add(-time.Hour)
	_, err := f.svc.CreateToken(ctx, f.admin, f.agentA.ID, "bad", &past)
	assertCode(t, err, "invalid_expiry")

	// Valid token with expiry authenticates and throttles last_used_at writes
	future := time.Now().Add(24 * time.Hour)
	raw, err := f.svc.CreateToken(ctx, f.admin, f.agentA.ID, "ci-bot", &future)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.MemberByToken(ctx, raw); err != nil {
		t.Fatal(err)
	}
	tokens, err := f.svc.Tokens(ctx, f.admin, f.agentA.ID)
	if err != nil {
		t.Fatal(err)
	}
	var tok Token
	for _, tk := range tokens {
		if tk.Label == "ci-bot" {
			tok = tk
		}
	}
	if tok.LastUsedAt == nil || tok.ExpiresAt == nil {
		t.Fatalf("expected last_used_at and expires_at set: %+v", tok)
	}
	firstUsed := *tok.LastUsedAt
	time.Sleep(15 * time.Millisecond)
	if _, err := f.svc.MemberByToken(ctx, raw); err != nil {
		t.Fatal(err)
	}
	tokens2, _ := f.svc.Tokens(ctx, f.admin, f.agentA.ID)
	for _, tk := range tokens2 {
		if tk.ID == tok.ID && !tk.LastUsedAt.Equal(firstUsed) {
			t.Fatalf("expected throttled last_used_at unchanged, got %v vs %v", tk.LastUsedAt, firstUsed)
		}
	}

	// Revoke records token id and label
	if err := f.svc.DeleteToken(ctx, f.admin, tok.ID); err != nil {
		t.Fatal(err)
	}
	var content string
	if err := f.svc.DB.QueryRowContext(ctx, `SELECT content FROM records WHERE subject='member' AND subject_id=? ORDER BY id DESC LIMIT 1`, f.agentA.ID).Scan(&content); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "ci-bot") {
		t.Fatalf("expected revoke audit to contain token label, got %q", content)
	}
}
