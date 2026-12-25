package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

func TestLocalCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	run := func(args ...string) string {
		var out bytes.Buffer
		cmd := (&app{out: &out}).root()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if run("version") != run("--version") {
		t.Fatal("version differs")
	}
	run("skill", "install")
	run("skill", "install", dir)
	for _, parent := range []string{dir, filepath.Join(dir, "skills")} {
		b, err := os.ReadFile(filepath.Join(parent, "fixer", "SKILL.md"))
		if err != nil || !bytes.Equal(b, skillMD) {
			t.Fatal("missing skill", err)
		}
	}
}

func TestDoctorWithoutLogin(t *testing.T) {
	var out bytes.Buffer
	cmd := (&app{out: &out}).root()
	cmd.SetArgs([]string{"doctor", "--json", "--config", filepath.Join(t.TempDir(), "missing.toml")})
	if cmd.Execute() == nil {
		t.Fatal("expected failure")
	}
	var report struct {
		Code   string
		Checks map[string]struct{ OK any }
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Code != "NOT_LOGGED_IN" || report.Checks["config"].OK != true || report.Checks["network"].OK != nil || report.Checks["identity"].OK != false {
		t.Fatal(report)
	}
}

func TestHookStopActiveSkipsLoop(t *testing.T) {
	in := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(in, []byte(`{"stop_hook_active":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = old }()

	var out bytes.Buffer
	cmd := (&app{out: &out}).root()
	cmd.SetArgs([]string{"hook", "stop", "--config", filepath.Join(t.TempDir(), "missing.toml")})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("stop_hook_active=true should return nil without reading config: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", out.String())
	}
}

func TestFormatShowsOpenNextCheckAt(t *testing.T) {
	at := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	want := "回查 " + fmtTime(at)
	tk := core.Task{
		Ref:         "FX-1",
		Title:       "测试任务",
		Project:     "日常",
		Requester:   "翠丝",
		Assignee:    "阿拓",
		State:       "open",
		Stages:      []core.Stage{{Idx: 0, Assignee: "阿拓"}},
		NextCheckAt: &at,
	}
	if head := taskHead(tk, true); !strings.Contains(head, want) {
		t.Fatalf("expected taskHead to include %q, got %q", want, head)
	}
	if ctx := taskContext(tk); !strings.Contains(ctx, want) {
		t.Fatalf("expected taskContext to include %q, got %q", want, ctx)
	}
	var buf bytes.Buffer
	printTask(&buf, core.TaskDetail{Task: tk})
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("expected printTask to include %q, got %q", want, buf.String())
	}
}
