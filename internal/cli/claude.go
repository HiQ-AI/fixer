package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/HiQ-AI/fixer/internal/core"
	"github.com/spf13/cobra"
)

//go:embed skill/SKILL.md
var skillMD []byte

func (a *app) hookCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "hook", Short: "Claude Code hooks"}
	stop := &cobra.Command{
		Use:   "stop",
		Short: "Stop hook: block while I have actionable tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var in struct {
				StopHookActive  bool              `json:"stop_hook_active"`
				BackgroundTasks []json.RawMessage `json:"background_tasks"`
			}
			raw, err := io.ReadAll(os.Stdin)
			if err != nil {
				return err
			}
			if len(bytes.TrimSpace(raw)) > 0 {
				if err := json.Unmarshal(raw, &in); err != nil {
					return fmt.Errorf("hook 输入不是 JSON：%w", err)
				}
			}
			if in.StopHookActive || len(in.BackgroundTasks) > 0 {
				return nil
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var items []core.ReadyItem
			if _, err := c.get("/api/ready", nil, &items); err != nil {
				return err
			}
			if len(items) == 0 {
				return nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "fixer 上还有 %d 件该你处理：\n", len(items))
			for _, it := range items {
				fmt.Fprintf(&b, "- %s %s：%s\n", it.Ref, it.Label(), it.Action)
			}
			enc := json.NewEncoder(a.out)
			enc.SetEscapeHTML(false)
			return enc.Encode(map[string]string{"decision": "block", "reason": strings.TrimRight(b.String(), "\n")})
		},
	}
	cmd.AddCommand(stop)
	return cmd
}

func (a *app) primeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "prime",
		Short: "Summary of my tasks for SessionStart hooks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var me struct {
				Member core.Member `json:"member"`
			}
			if _, err := c.get("/api/me", nil, &me); err != nil {
				return err
			}
			var mine struct {
				Ready   []core.ReadyItem `json:"ready"`
				Waiting []core.Task      `json:"waiting"`
				Raised  []core.Task      `json:"raised"`
			}
			raw, err := c.get("/api/mine", nil, &mine)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				w := a.out
				fmt.Fprintf(w, "fixer（%s 的任务，服务器 %s）\n", me.Member.Name, c.cfg.Server)
				if len(mine.Ready)+len(mine.Waiting)+len(mine.Raised) == 0 {
					fmt.Fprintln(w, "没有进行中的任务。")
					return
				}
				section := func(title string, n int) bool {
					if n == 0 {
						return false
					}
					fmt.Fprintf(w, "%s（%d）\n", title, n)
					return true
				}
				if section("该你处理", len(mine.Ready)) {
					for _, it := range head(mine.Ready, 10) {
						fmt.Fprintf(w, "- %s %s：%s\n", it.Ref, it.Label(), it.Action)
					}
				}
				if section("在等别人", len(mine.Waiting)) {
					for _, t := range head(mine.Waiting, 10) {
						chase := "未设"
						if t.ChaseAt != nil {
							chase = fmtTime(*t.ChaseAt)
						}
						fmt.Fprintf(w, "- %s %s：%s，%s 回查\n", t.Ref, t.Label(), core.WaitText(t), chase)
					}
				}
				if section("你发起的", len(mine.Raised)) {
					for _, t := range head(mine.Raised, 10) {
						fmt.Fprintf(w, "- %s %s @%s [%s]\n", t.Ref, t.Label(), t.Assignee, stateWord[t.State])
					}
				}
			})
			return nil
		},
	}
}

func head[T any](xs []T, n int) []T {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func (a *app) skillCmd() *cobra.Command {
	skill := &cobra.Command{Use: "skill"}
	skill.AddCommand(&cobra.Command{Use: "install [directory]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		var dir string
		if len(args) == 1 {
			dir = args[0]
		} else {
			config := os.Getenv("CLAUDE_CONFIG_DIR")
			if config == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				config = filepath.Join(home, ".claude")
			}
			dir = filepath.Join(config, "skills")
		}
		target := filepath.Join(dir, "fixer", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, skillMD, 0644); err != nil {
			return err
		}
		if a.jsonOut {
			return json.NewEncoder(a.out).Encode(map[string]string{"path": target})
		}
		fmt.Fprintln(a.out, target)
		return nil
	}})
	return skill
}

func (a *app) setupCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "setup", Short: "Install integrations"}
	var dir string
	claude := &cobra.Command{
		Use:   "claude",
		Short: "Add fixer hooks and skill to a project's .claude directory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			bin := "fixer"
			if cmd.Flags().Changed("config") {
				abs, err := filepath.Abs(a.configPath)
				if err != nil {
					return err
				}
				bin += " --config " + shellQuote(abs)
			}
			claudeDir := filepath.Join(dir, ".claude")
			settingsPath := filepath.Join(claudeDir, "settings.json")
			settings := map[string]any{}
			raw, err := os.ReadFile(settingsPath)
			switch {
			case errors.Is(err, os.ErrNotExist):
			case err != nil:
				return err
			default:
				if err := json.Unmarshal(raw, &settings); err != nil {
					return fmt.Errorf("%s 不是合法 JSON：%w", settingsPath, err)
				}
			}
			hooks, ok := settings["hooks"].(map[string]any)
			if !ok {
				if settings["hooks"] != nil {
					return fmt.Errorf("%s 里的 hooks 不是对象", settingsPath)
				}
				hooks = map[string]any{}
			}
			added := []string{}
			for _, h := range []struct {
				event, matcher, command string
			}{
				{"Stop", "", bin + " hook stop"},
				{"SessionStart", "startup|resume|compact", bin + " prime"},
			} {
				groups, ok := hooks[h.event].([]any)
				if !ok && hooks[h.event] != nil {
					return fmt.Errorf("%s 里的 hooks.%s 不是数组", settingsPath, h.event)
				}
				if hasCommand(groups, h.command) {
					continue
				}
				group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": h.command}}}
				if h.matcher != "" {
					group["matcher"] = h.matcher
				}
				hooks[h.event] = append(groups, group)
				added = append(added, h.event)
			}
			settings["hooks"] = hooks
			if err := os.MkdirAll(filepath.Join(claudeDir, "skills", "fixer"), 0o755); err != nil {
				return err
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(settings); err != nil {
				return err
			}
			if len(added) > 0 {
				if err := os.WriteFile(settingsPath, buf.Bytes(), 0o644); err != nil {
					return err
				}
			}
			skillPath := filepath.Join(claudeDir, "skills", "fixer", "SKILL.md")
			if err := os.WriteFile(skillPath, skillMD, 0o644); err != nil {
				return err
			}
			if len(added) == 0 {
				fmt.Fprintf(a.out, "%s 已有 fixer hooks；技能已更新：%s\n", settingsPath, skillPath)
				return nil
			}
			fmt.Fprintf(a.out, "已写入 %s（%s）\n已安装技能 %s\n", settingsPath, strings.Join(added, "、"), skillPath)
			return nil
		},
	}
	claude.Flags().StringVar(&dir, "dir", ".", "project directory")
	cmd.AddCommand(claude)
	return cmd
}

func hasCommand(groups []any, command string) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		hs, _ := gm["hooks"].([]any)
		for _, h := range hs {
			hm, _ := h.(map[string]any)
			if hm["command"] == command {
				return true
			}
		}
	}
	return false
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " '\"$`\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
