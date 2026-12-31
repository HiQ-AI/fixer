package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HiQ-AI/fixer/internal/db"
)

func newWaitsProject(t *testing.T, f fixture) {
	t.Helper()
	if _, err := f.svc.CreateProject(context.Background(), f.admin, ProjectInput{Name: "waits"}); err != nil {
		t.Fatal(err)
	}
}

func TestParallelNonBlockingWaitsAndAutoResolve(t *testing.T) {
	f := newFixture(t)
	newWaitsProject(t, f)
	ctx := context.Background()

	task, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "UAT10 迁移", To: "agentA"})
	if err != nil {
		t.Fatal(err)
	}

	// Two parallel non-blocking waits on different members keep task state 'open'.
	t1, n1, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentB", What: "审批 Handler 485", Blocking: false})
	if err != nil {
		t.Fatal(err)
	}
	if t1.State != "open" || len(t1.Waits) != 1 {
		t.Fatalf("expected open task with 1 wait, got state=%s waits=%d", t1.State, len(t1.Waits))
	}
	if len(n1) != 1 || n1[0].Kind != "awaited" || n1[0].To.ID != f.agentB.ID {
		t.Fatalf("expected awaited notice to agentB, got %+v", n1)
	}
	w1 := t1.Waits[0].ID

	t2, _, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentC", What: "确认测试账号", Blocking: false})
	if err != nil {
		t.Fatal(err)
	}
	if t2.State != "open" || len(t2.Waits) != 2 {
		t.Fatalf("expected open task with 2 parallel waits, got state=%s waits=%d", t2.State, len(t2.Waits))
	}

	// Both agentB and agentC see awaited items with distinct WaitIDs.
	rb, err := f.svc.Ready(ctx, f.agentB.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundB := false
	for _, it := range rb {
		if it.ID == task.ID && it.Reason == "awaited" && it.WaitID != nil && *it.WaitID == w1 {
			foundB = true
		}
	}
	if !foundB {
		t.Fatalf("expected agentB ready to contain awaited W#%d, got %+v", w1, rb)
	}

	// Single open wait on agentB auto-resolves on Log and emits wait_answered to agentA.
	afterB, nb, err := f.svc.LogWithOpts(ctx, f.agentB, task.ID, LogInput{Content: "485 已批"})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterB.Waits) != 1 || afterB.Waits[0].On != "agentC" {
		t.Fatalf("expected only agentC wait remaining, got %+v", afterB.Waits)
	}
	if len(nb) != 1 || nb[0].Kind != "wait_answered" || nb[0].To.ID != f.agentA.ID {
		t.Fatalf("expected single wait_answered notice to agentA, got %+v", nb)
	}

	// Second wait on agentC stays visible until answered.
	w2 := afterB.Waits[0].ID
	// Add another wait on agentC to test warning on ambiguous auto-resolve + explicit --wait.
	afterC2, _, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentC", What: "再确认回调地址", Blocking: false})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterC2.Warnings) == 0 {
		t.Fatalf("expected soft warning when creating second open wait on same member")
	}
	w3 := afterC2.Waits[1].ID

	ambig, _, err := f.svc.LogWithOpts(ctx, f.agentC, task.ID, LogInput{Content: "先回一条"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ambig.Waits) != 2 || len(ambig.Warnings) == 0 {
		t.Fatalf("expected 2 waits kept open + warning on ambiguous log, got waits=%d warnings=%v", len(ambig.Waits), ambig.Warnings)
	}

	// Explicit --wait resolves W#w2 and leaves W#w3 open.
	resolved, _, err := f.svc.LogWithOpts(ctx, f.agentC, task.ID, LogInput{Content: "账号是 uat10-a", WaitID: &w2})
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Waits) != 1 || resolved.Waits[0].ID != w3 {
		t.Fatalf("expected only W#%d open, got %+v", w3, resolved.Waits)
	}
}

func TestBlockingWaitAndReplace(t *testing.T) {
	f := newFixture(t)
	newWaitsProject(t, f)
	ctx := context.Background()

	task, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "Handler 变更", To: "agentA"})
	if err != nil {
		t.Fatal(err)
	}
	tk, _, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentB", What: "审批 Handler 485", Blocking: true})
	if err != nil {
		t.Fatal(err)
	}
	if tk.State != "waiting" || len(tk.Waits) != 1 || !tk.Waits[0].Blocking {
		t.Fatalf("expected waiting task with blocking wait, got state=%s waits=%+v", tk.State, tk.Waits)
	}
	wid := tk.Waits[0].ID

	// Replace in place (485 -> 489) keeps the same wait ID and waiting state.
	rep, _, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentB", What: "审批 Handler 489", Blocking: true, ReplaceID: &wid})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Waits) != 1 || rep.Waits[0].ID != wid || rep.Waits[0].What != "审批 Handler 489" || rep.WaitingFor != "审批 Handler 489" {
		t.Fatalf("expected W#%d replaced in place, got %+v (waiting_for=%q)", wid, rep.Waits, rep.WaitingFor)
	}

	// Answering the last blocking wait automatically restores state to 'open'.
	after, _, err := f.svc.LogWithOpts(ctx, f.agentB, task.ID, LogInput{Content: "489 已批"})
	if err != nil {
		t.Fatal(err)
	}
	if after.State != "open" || after.WaitingOnID != nil || len(after.Waits) != 0 {
		t.Fatalf("expected open task after blocking wait resolved, got state=%s waiting_on=%v waits=%d", after.State, after.WaitingOnID, len(after.Waits))
	}
}

func TestMentionsWakeClearAndConfidentialBoundary(t *testing.T) {
	f := newFixture(t)
	newWaitsProject(t, f)
	ctx := context.Background()

	task, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "接口联调", To: "agentB"})
	if err != nil {
		t.Fatal(err)
	}

	// Email addresses must not trigger false mentions.
	_, nEmail, err := f.svc.LogWithOpts(ctx, f.agentA, task.ID, LogInput{Content: "联系 foo@agentC.com 看看"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nEmail {
		if n.Kind == "mentioned" {
			t.Fatalf("unexpected mention notice from email address: %+v", n)
		}
	}

	// Inline @agentC wakes agentC into ready/awaited even after agentA already logged once.
	_, n1, err := f.svc.LogWithOpts(ctx, f.agentA, task.ID, LogInput{Content: "@agentC 请确认请求头名"})
	if err != nil {
		t.Fatal(err)
	}
	foundNotice := false
	for _, n := range n1 {
		if n.Kind == "mentioned" && n.To.ID == f.agentC.ID {
			foundNotice = true
		}
	}
	if !foundNotice {
		t.Fatalf("expected mentioned notice to agentC, got %+v", n1)
	}

	// Repeated explicit @agentC bypasses 24h chase dedup.
	_, n2, err := f.svc.LogWithOpts(ctx, f.agentA, task.ID, LogInput{Content: "补充：还需两个 Secret 名", Mentions: []string{"agentC"}})
	if err != nil {
		t.Fatal(err)
	}
	foundNotice2 := false
	for _, n := range n2 {
		if n.Kind == "mentioned" && n.To.ID == f.agentC.ID {
			foundNotice2 = true
		}
	}
	if !foundNotice2 {
		t.Fatalf("expected second mentioned notice to bypass chase dedup, got %+v", n2)
	}

	readyBefore, err := f.svc.Ready(ctx, f.agentC.ID)
	if err != nil {
		t.Fatal(err)
	}
	hasMention := false
	for _, it := range readyBefore {
		if it.ID == task.ID && it.Reason == "awaited" && strings.Contains(it.Action, "@ 了你") {
			hasMention = true
		}
	}
	if !hasMention {
		t.Fatalf("expected mention to appear in agentC ready/awaited, got %+v", readyBefore)
	}

	// Replying clears mention from agentC's ready list.
	if _, _, err := f.svc.LogWithOpts(ctx, f.agentC, task.ID, LogInput{Content: "请求头 X-Test"}); err != nil {
		t.Fatal(err)
	}
	readyAfter, err := f.svc.Ready(ctx, f.agentC.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range readyAfter {
		if it.ID == task.ID && it.Reason == "awaited" {
			t.Fatalf("expected mention cleared after reply, still got %+v", it)
		}
	}

	// Confidential task rejects @ of non-participant, allows active wait target to see task & notice.
	secret, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "机密合同", To: "agentB", Confidential: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.LogWithOpts(ctx, f.agentA, secret.ID, LogInput{Content: "@agentC 看一下"}); err == nil {
		t.Fatal("expected confidential mention of non-participant to fail")
	}
	if _, _, err := f.svc.LogWithOpts(ctx, f.agentA, secret.ID, LogInput{Content: "拉你进来看看", Mentions: []string{"agentC"}}); err == nil {
		t.Fatal("expected explicit confidential mention of non-participant to fail")
	}
	if _, _, err := f.svc.WaitWithOpts(ctx, f.agentA, secret.ID, WaitInput{On: "agentC", What: "补盖章页", Blocking: false}); err != nil {
		t.Fatal(err)
	}
	detail, err := f.svc.TaskDetail(ctx, f.agentC, secret.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Title != "机密合同" {
		t.Fatalf("expected active wait target to see confidential title, got %q", detail.Title)
	}
	np, err := f.svc.Notices(ctx, f.agentC, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(np.Items) == 0 || np.Items[len(np.Items)-1].Title != "机密合同" {
		t.Fatalf("expected active wait target to see confidential notice title, got %+v", np.Items)
	}
}

func TestParentDuplicateSoftWarning(t *testing.T) {
	f := newFixture(t)
	newWaitsProject(t, f)
	ctx := context.Background()

	parent, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "父任务", To: "agentA"})
	if err != nil {
		t.Fatal(err)
	}
	c1, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "子单1", To: "agentB", Parent: parent.Ref})
	if err != nil {
		t.Fatal(err)
	}
	if len(c1.Warnings) != 0 {
		t.Fatalf("expected no warning on first child, got %v", c1.Warnings)
	}
	c2, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "子单2", To: "agentB", Parent: parent.Ref})
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Warnings) == 0 || !strings.Contains(c2.Warnings[0], c1.Ref) {
		t.Fatalf("expected duplicate warning referencing %s, got %v", c1.Ref, c2.Warnings)
	}
}

func TestNonBlockingWaitSweepChase(t *testing.T) {
	f := newFixture(t)
	newWaitsProject(t, f)
	ctx := context.Background()

	task, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{Project: "waits", Title: "超期回查", To: "agentA"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	if _, _, err := f.svc.WaitWithOpts(ctx, f.agentA, task.ID, WaitInput{On: "agentB", What: "给接口文档", Next: past, Blocking: false}); err != nil {
		t.Fatal(err)
	}
	notices, err := f.svc.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range notices {
		if n.Kind == "chase" && n.TaskID == task.ID && n.To.ID == f.agentA.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected chase notice for overdue non-blocking wait, got %+v", notices)
	}
	// Second sweep must not duplicate chase notice.
	notices2, err := f.svc.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notices2 {
		if n.Kind == "chase" && n.TaskID == task.ID {
			t.Fatalf("unexpected duplicate chase notice: %+v", n)
		}
	}
}

func TestMigration0015BackfillsLegacyWaitingTask(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(d, time.UTC, "FX")
	adminM, err := svc.Setup(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	admin := Actor{Member: adminM}
	aM, _, err := svc.CreateMember(ctx, admin, "agent", "agentA", "")
	if err != nil {
		t.Fatal(err)
	}
	bM, _, err := svc.CreateMember(ctx, admin, "agent", "agentB", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, ProjectInput{Name: "legacy"}); err != nil {
		t.Fatal(err)
	}
	actorA := Actor{Member: aM}
	task, _, err := svc.NewTask(ctx, actorA, NewTaskInput{Project: "legacy", Title: "旧版等待单", To: "agentA"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate pre-0015 DB state with a legacy single-slot waiting row.
	if _, err := d.Exec(`DROP TABLE task_waits; DELETE FROM schema_migrations WHERE name = '0015_task_waits.sql';`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE tasks SET state = 'waiting', waiting_on_id = ?, waiting_for = '老等待原因', chase_from = ? WHERE id = ?`,
		bM.ID, ts(now()), task.ID); err != nil {
		t.Fatal(err)
	}
	d.Close()

	// Re-open runs 0015_task_waits.sql migration backfill.
	d2, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	svc2 := New(d2, time.UTC, "FX")
	got, err := svc2.TaskDetail(ctx, actorA, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "waiting" || len(got.Waits) != 1 || !got.Waits[0].Blocking || got.Waits[0].What != "老等待原因" || got.Waits[0].On != "agentB" {
		t.Fatalf("expected backfilled blocking wait, got state=%s waits=%+v", got.State, got.Waits)
	}
}
