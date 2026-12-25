package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
