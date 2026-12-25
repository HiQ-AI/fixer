package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HiQ-AI/fixer/internal/db"
)

type fixture struct {
	svc    *Service
	admin  Actor
	alice  Actor // human owning agentA
	bob    Actor // human without agent
	agentA Actor
	agentB Actor
	agentC Actor
	svcAcc Actor
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	svc := New(d, time.UTC, "FX")
	adminM, err := svc.Setup(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	admin := Actor{Member: adminM}
	aliceM, _, err := svc.CreateMember(ctx, admin, "human", "Alice", "")
	if err != nil {
		t.Fatal(err)
	}
	bobM, _, err := svc.CreateMember(ctx, admin, "human", "Bob", "")
	if err != nil {
		t.Fatal(err)
	}
	aM, _, err := svc.CreateMember(ctx, admin, "agent", "agentA", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	bM, _, err := svc.CreateMember(ctx, admin, "agent", "agentB", "")
	if err != nil {
		t.Fatal(err)
	}
	cM, _, err := svc.CreateMember(ctx, admin, "agent", "agentC", "")
	if err != nil {
		t.Fatal(err)
	}
	sM, _, err := svc.CreateMember(ctx, admin, "service", "handler", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, ProjectInput{Name: "日常"}); err != nil {
		t.Fatal(err)
	}
	return fixture{
		svc:    svc,
		admin:  admin,
		alice:  Actor{Member: aliceM},
		bob:    Actor{Member: bobM},
		agentA: Actor{Member: aM},
		agentB: Actor{Member: bM},
		agentC: Actor{Member: cM},
		svcAcc: Actor{Member: sM},
	}
}

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", want)
	}
	ce, ok := err.(*Error)
	if !ok || ce.Code != want {
		t.Fatalf("expected error code %q, got %v", want, err)
	}
}

func TestAgentOnlyAssignment(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// Human with owned agent -> error hints agentA
	_, _, err := f.svc.NewTask(ctx, f.agentB, NewTaskInput{Project: "日常", Title: "t1", To: "Alice"})
	assertCode(t, err, "human_not_assignable")
	if !strings.Contains(err.Error(), "agentA") {
		t.Fatalf("expected owned agent hint in %q", err.Error())
	}

	// Human without owned agent -> error still human_not_assignable
	_, _, err = f.svc.NewTask(ctx, f.agentB, NewTaskInput{Project: "日常", Title: "t2", To: "Bob"})
	assertCode(t, err, "human_not_assignable")

	// Human creating task with empty --to defaults to self -> rejected with hint
	_, _, err = f.svc.NewTask(ctx, f.alice, NewTaskInput{Project: "日常", Title: "t3"})
	assertCode(t, err, "human_not_assignable")
	if !strings.Contains(err.Error(), "agentA") {
		t.Fatalf("expected hint in %q", err.Error())
	}

	// Stages with human rejected
	_, _, err = f.svc.NewTask(ctx, f.agentB, NewTaskInput{
		Project: "日常",
		Title:   "staged",
		Stages:  []StageInput{{Name: "做", Who: "agentA"}, {Name: "审", Who: "Bob"}},
	})
	assertCode(t, err, "human_not_assignable")

	// Assigning to agent and service succeeds
	task, _, err := f.svc.NewTask(ctx, f.alice, NewTaskInput{
		Project: "日常",
		Title:   "ok",
		Stages:  []StageInput{{Name: "做", Who: "agentA"}, {Name: "审", Who: "handler"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Assign, Pass --to, Wait --on reject human
	_, _, err = f.svc.Assign(ctx, f.alice, task.ID, "Alice", "")
	assertCode(t, err, "human_not_assignable")

	_, _, err = f.svc.Pass(ctx, f.agentA, task.ID, "done stage 1", "Bob")
	assertCode(t, err, "human_not_assignable")

	_, _, err = f.svc.Wait(ctx, f.agentA, task.ID, "Alice", "decision", "")
	assertCode(t, err, "human_not_assignable")

	// Passing to service works
	if _, _, err := f.svc.Pass(ctx, f.agentA, task.ID, "done", ""); err != nil {
		t.Fatal(err)
	}
}

func TestConfidentialBoundaries(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// 1. Log forbidden for non-participant on confidential task
	secret, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project:      "日常",
		Title:        "绝密报价 999万",
		To:           "agentB",
		Confidential: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = f.svc.Log(ctx, f.agentC, secret.ID, "偷窥", "", nil)
	assertCode(t, err, "forbidden")
	var recCount int
	if err := f.svc.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE subject = 'task' AND subject_id = ? AND actor_id = ?`, secret.ID, f.agentC.ID).Scan(&recCount); err != nil {
		t.Fatal(err)
	}
	if recCount != 0 {
		t.Fatalf("expected 0 records from unauthorized actor, got %d", recCount)
	}
	// Owner of participating agentA CAN see and log
	if _, _, err := f.svc.Log(ctx, f.alice, secret.ID, "owner 备注", "", nil); err != nil {
		t.Fatalf("owner should be able to log on owned agent's confidential task: %v", err)
	}

	// 2. Notices/RecentNotices redact title & body after assignee is reassigned off confidential task
	page, err := f.svc.Notices(ctx, f.agentB, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) == 0 || page.Items[0].Title != secret.Title {
		t.Fatalf("participant should see confidential notice title, got %+v", page.Items)
	}
	if _, _, err := f.svc.Assign(ctx, f.agentA, secret.ID, "agentC", ""); err != nil {
		t.Fatal(err)
	}
	page, err = f.svc.Notices(ctx, f.agentB, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if page.Items[0].Title != HiddenNoticeTitle || page.Items[0].Body != "" || !page.Items[0].Confidential {
		t.Fatalf("former participant should see redacted notice, got %+v", page.Items[0])
	}
	recent, err := f.svc.RecentNotices(ctx, f.agentB, 0)
	if err != nil {
		t.Fatal(err)
	}
	if recent.Items[0].Title != HiddenNoticeTitle || recent.Items[0].Body != "" {
		t.Fatalf("RecentNotices leaked confidential content: %+v", recent.Items[0])
	}

	// 3. wake redacts confidential child title when notifying non-participant parent assignee
	parent, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project: "日常",
		Title:   "公开父单",
		To:      "agentB",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project:      "日常",
		Title:        "保密子单薪酬表",
		To:           "agentC",
		Parent:       parent.Ref,
		Confidential: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, wakeNotices, err := f.svc.Done(ctx, f.agentC, child.ID, "完成")
	if err != nil {
		t.Fatal(err)
	}
	foundWake := false
	for _, n := range wakeNotices {
		if n.To.ID == f.agentB.ID && n.TaskID == parent.ID {
			foundWake = true
			if strings.Contains(n.Body, child.Title) {
				t.Fatalf("wake leaked confidential child title: %q", n.Body)
			}
			if !strings.Contains(n.Body, HiddenNoticeTitle) {
				t.Fatalf("expected redacted title in wake body, got %q", n.Body)
			}
		}
		if n.To.ID == f.agentA.ID && n.TaskID == child.ID && !n.Confidential {
			t.Fatalf("expected finished notice for confidential child to carry Confidential=true")
		}
	}
	if !foundWake {
		t.Fatalf("expected wake notice to parent assignee agentB")
	}

	// Return wake also redacts confidential child title
	child2, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project:      "日常",
		Title:        "保密子单合同草稿",
		To:           "agentC",
		Parent:       parent.Ref,
		Confidential: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, retNotices, err := f.svc.Return(ctx, f.agentC, child2.ID, "缺少法务意见")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range retNotices {
		if n.To.ID == f.agentB.ID && n.TaskID == parent.ID {
			if strings.Contains(n.Body, child2.Title) || !strings.Contains(n.Body, HiddenNoticeTitle) {
				t.Fatalf("return wake leaked confidential child title: %q", n.Body)
			}
		}
	}
}

func TestGuardrailsAndStateMachine(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// list --limit bounds
	_, err := f.svc.Tasks(ctx, f.admin, TaskFilter{Limit: 1001})
	assertCode(t, err, "invalid_limit")
	_, err = f.svc.Tasks(ctx, f.admin, TaskFilter{Limit: -1})
	assertCode(t, err, "invalid_limit")

	// Create task with AC and test claim idempotency + self-wait
	task, _, err := f.svc.NewTask(ctx, f.agentA, NewTaskInput{
		Project: "日常",
		Title:   "状态机单",
		Stages:  []StageInput{{Name: "执行", Who: "agentB"}, {Name: "审核", Who: "agentC"}},
		AC:      []string{"单测通过"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Claim idempotency
	if _, _, err := f.svc.Claim(ctx, f.agentB, task.ID, "sub-worker"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Claim(ctx, f.agentB, task.ID, "sub-worker"); err != nil {
		t.Fatal(err)
	}
	var claims int
	if err := f.svc.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE subject = 'task' AND subject_id = ? AND kind = 'claimed'`, task.ID).Scan(&claims); err != nil {
		t.Fatal(err)
	}
	if claims != 1 {
		t.Fatalf("expected 1 claim record after duplicate claim, got %d", claims)
	}

	// Self-wait rejected
	_, _, err = f.svc.Wait(ctx, f.agentB, task.ID, "agentB", "等自己", "")
	assertCode(t, err, "self_wait")

	// Wait on another agent succeeds, reopen returns to open
	if _, _, err := f.svc.Wait(ctx, f.agentB, task.ID, "agentC", "等接口", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Reopen(ctx, f.agentB, task.ID, "已拿到"); err != nil {
		t.Fatal(err)
	}

	// Pass -> Reject -> Pass -> Check AC -> Done -> Reopen
	if _, _, err := f.svc.Pass(ctx, f.agentB, task.ID, "提审", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Reject(ctx, f.agentC, task.ID, "补充边界", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Pass(ctx, f.agentB, task.ID, "已补", ""); err != nil {
		t.Fatal(err)
	}
	_, _, err = f.svc.Done(ctx, f.agentC, task.ID, "完成")
	assertCode(t, err, "criteria_open")
	if _, _, err := f.svc.Check(ctx, f.agentC, task.ID, 1, false); err != nil {
		t.Fatal(err)
	}
	doneTask, _, err := f.svc.Done(ctx, f.agentC, task.ID, "验收通过")
	if err != nil {
		t.Fatal(err)
	}
	if doneTask.State != "done" {
		t.Fatalf("expected done, got %s", doneTask.State)
	}
	reopened, _, err := f.svc.Reopen(ctx, f.agentA, task.ID, "回归复测")
	if err != nil {
		t.Fatal(err)
	}
	if reopened.State != "open" {
		t.Fatalf("expected open after reopen, got %s", reopened.State)
	}
}

func TestUpdateMemberKindAndOwner(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	// Switch human (bob) -> agent owned by Alice
	kind := "agent"
	owner := "Alice"
	m, err := f.svc.UpdateMember(ctx, f.admin, f.bob.ID, MemberPatch{Kind: &kind, Owner: &owner})
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != "agent" || m.Owner != "Alice" || m.IsAdmin {
		t.Fatalf("unexpected member after switch: %+v", m)
	}
}
