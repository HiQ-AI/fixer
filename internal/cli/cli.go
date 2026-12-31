package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
	"github.com/HiQ-AI/fixer/internal/db"
	"github.com/HiQ-AI/fixer/internal/server"
	"github.com/HiQ-AI/fixer/web"
	"github.com/spf13/cobra"
)

var version = "dev"

type app struct {
	configPath string
	jsonOut    bool
	as         string
	out        io.Writer
}

func Execute(v string) {
	version = v
	a := &app{out: os.Stdout}
	root := a.root()
	if err := root.Execute(); err != nil {
		var ae *apiError
		if a.jsonOut && errors.As(err, &ae) {
			json.NewEncoder(os.Stdout).Encode(ae)
		} else {
			fmt.Fprintln(os.Stderr, "错误：", err)
		}
		os.Exit(1)
	}
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use:   "fixer",
		Short: "Task relay for people and AI agents",
		Example: `  看该处理的单  → fixer ready
  查一张或多张  → fixer show FX-12 FX-13
  按内容找单    → fixer list --search "关键词"
  记录进展      → fixer log FX-12 "进展"
  等材料或决定  → fixer wait FX-12 "等什么" --on 成员
  确认验收项    → fixer check FX-12 1
  交给下一环    → fixer pass FX-12 "结论"
  验收并关闭    → fixer done FX-12 "结论"
  做不到就交回  → fixer return FX-12 "缺什么"`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&a.configPath, "config", defaultConfigPath(), "client config file")
	root.PersistentFlags().BoolVar(&a.jsonOut, "json", false, "print JSON")
	root.PersistentFlags().StringVar(&a.as, "as", "", "subagent name recorded with this write")
	root.SetOut(a.out)
	root.AddCommand(&cobra.Command{Use: "version", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintf(a.out, "%s version %s\n", root.Name(), root.Version)
		return err
	}}, a.doctorCmd(), a.skillCmd())
	root.AddCommand(a.serveCmd(), a.loginCmd(), a.whoCmd(), a.logoutCmd(), a.newCmd(), a.passCmd(), a.rejectCmd(), a.waitCmd(), a.logCmd(),
		a.doneCmd(), a.cancelCmd(), a.returnCmd(), a.reopenCmd(), a.assignCmd(), a.claimCmd(), a.checkCmd(), a.readyCmd(), a.noticesCmd(), a.showCmd(), a.listCmd(),
		a.projectCmd(), a.templateCmd(), a.membersCmd(), a.adminCmd(), a.hookCmd(), a.primeCmd(), a.setupCmd(),
		a.confidentialCmd(), a.editCmd())
	return root
}

func (a *app) client() (*client, error) {
	cfg, err := loadClientConfig(a.configPath)
	if err != nil {
		return nil, err
	}
	if cfg.Issuer != "" {
		cfg.Token, err = a.device(cfg, "access")
		if err != nil {
			return nil, err
		}
	}
	return &client{cfg: cfg, as: a.as, http: newHTTP()}, nil
}

func (a *app) emit(raw json.RawMessage, text func()) {
	if a.jsonOut {
		os.Stdout.Write(raw)
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			fmt.Fprintln(a.out)
		}
		return
	}
	text()
}

func (a *app) serveCmd() *cobra.Command {
	var data, listen string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the server (API and web UI)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgPath := filepath.Join(data, "server.toml")
			cfg, err := server.LoadConfig(cfgPath)
			if err != nil {
				return fmt.Errorf("读取 %s：%w", cfgPath, err)
			}
			if listen != "" {
				cfg.Listen = listen
			}
			loc := time.Local
			if cfg.Timezone != "" && cfg.Timezone != "Local" {
				if loc, err = time.LoadLocation(cfg.Timezone); err != nil {
					return err
				}
			}
			d, err := db.Open(data)
			if err != nil {
				return err
			}
			defer d.Close()
			ui, err := web.FS()
			if err != nil {
				return err
			}
			srv := server.New(core.New(d, loc, cfg.IDPrefix), cfg, cfgPath, ui, version)
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			log.Printf("fixer %s 数据目录 %s，监听 %s，地址 %s", version, data, cfg.Listen, srv.BaseURL())
			link, err := srv.SetupLink(ctx)
			if err != nil {
				return err
			}
			if link != "" {
				log.Printf("首次启动，打开这个链接设置管理员（一次有效）：%s", link)
			}
			return srv.Run(ctx, cfg.Listen)
		},
	}
	cmd.Flags().StringVar(&data, "data", "fixer-data", "data directory (database and server.toml)")
	cmd.Flags().StringVar(&listen, "listen", "", "listen address, overrides server.toml")
	return cmd
}

func (a *app) loginCmd() *cobra.Command {
	var token, issuer string
	var stdin bool
	cmd := &cobra.Command{
		Use:   "login <server> (--token-stdin | --token <token> | --oidc <issuer>)",
		Short: "Save server address and token",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if issuer != "" {
				cfg := clientConfig{Server: strings.TrimRight(args[0], "/"), Issuer: issuer}
				_, err := a.device(cfg, "login")
				return err
			}
			if stdin {
				data, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				token = strings.TrimSpace(string(data))
			}
			if token == "" {
				return errors.New("需要通过 --token-stdin 或 --token 提供令牌，或使用 --oidc")
			}
			c := &client{cfg: clientConfig{Server: strings.TrimRight(args[0], "/"), Token: token}, http: newHTTP()}
			var me struct {
				Member core.Member `json:"member"`
			}
			raw, err := c.get("/api/me", nil, &me)
			if err != nil {
				return err
			}
			if err := saveClientConfig(a.configPath, c.cfg); err != nil {
				return err
			}
			a.emit(raw, func() {
				fmt.Fprintf(a.out, "已登录 %s，身份 %s（%s），配置写入 %s\n", c.cfg.Server, me.Member.Name, me.Member.Kind, a.configPath)
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&token, "token", "", "access token")
	cmd.Flags().StringVar(&issuer, "oidc", "", "OIDC issuer")
	cmd.Flags().BoolVar(&stdin, "token-stdin", false, "read access token from standard input")
	cmd.MarkFlagsMutuallyExclusive("token", "oidc", "token-stdin")
	return cmd
}

func splitPairs(v, sep string) ([]core.StageInput, error) {
	var out []core.StageInput
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, who, ok := strings.Cut(part, sep)
		if !ok {
			return nil, fmt.Errorf("格式应为 环节%s人：%s", sep, part)
		}
		out = append(out, core.StageInput{Name: strings.TrimSpace(name), Who: strings.TrimSpace(who)})
	}
	return out, nil
}

func (a *app) newCmd() *cobra.Command {
	var in core.NewTaskInput
	var stages, who string
	cmd := &cobra.Command{
		Use:   "new <project> <title>",
		Short: "Create a task",
		Example: `  fixer new 数据集 "华东电网因子" --to 张三 --due 2026-12-20
  fixer new 数据集 "华东电网因子" --stages 收资:张三,录入:李四,审核:王五,验收:赵六 --ac "来源可追溯" --ac "单位统一"
  fixer new 数据集 "华东电网因子" --template 数据生产 --who 收资=张三,录入=李四,审核=王五,验收=赵六`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Project, in.Title = args[0], args[1]
			var err error
			if stages != "" {
				if in.Stages, err = splitPairs(stages, ":"); err != nil {
					return err
				}
			}
			if who != "" {
				pairs, err := splitPairs(who, "=")
				if err != nil {
					return err
				}
				in.Who = map[string]string{}
				for _, p := range pairs {
					in.Who[p.Name] = p.Who
				}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var t core.Task
			raw, err := c.post("/api/tasks", in, &t)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				fmt.Fprintln(a.out, "已创建", taskLine(t))
				for _, w := range t.Warnings {
					fmt.Fprintf(os.Stderr, "提示：%s\n", w)
				}
			})
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.To, "to", "", "assignee of a single-stage task (default: me)")
	f.StringVar(&stages, "stages", "", "ordered stages, 环节:人,环节:人")
	f.StringVar(&in.Template, "template", "", "stage template name")
	f.StringVar(&who, "who", "", "assignees for template stages, 环节=人,环节=人")
	f.StringArrayVar(&in.After, "after", nil, "task this one depends on (repeatable)")
	f.StringVar(&in.Parent, "parent", "", "parent task")
	f.StringVar(&in.From, "from", "", "task where this work was discovered")
	f.StringArrayVar(&in.AC, "ac", nil, "acceptance criterion (repeatable)")
	f.StringVar(&in.Due, "due", "", "due date, set once: 2006-01-02 or \"2006-01-02 15:04\"")
	f.StringVar(&in.Description, "body", "", "task description body")
	f.StringVar(&in.Description, "desc", "", "same as --body")
	f.BoolVar(&in.Confidential, "confidential", false, "mark the task confidential")
	return cmd
}

func (a *app) confidentialCmd() *cobra.Command {
	var off bool
	cmd := &cobra.Command{
		Use:   "confidential <task>",
		Short: "Mark a task confidential",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("confidential", args[0], map[string]bool{"confidential": !off})
		},
	}
	cmd.Flags().BoolVar(&off, "off", false, "remove the mark")
	return cmd
}

func (a *app) editCmd() *cobra.Command {
	var title, body, expectedUpdatedAt string
	var ac []string
	cmd := &cobra.Command{
		Use:   "edit <task> [--title <new title>] [--body <description>] [--ac <criterion>]...",
		Short: "Change a task's title, description, or acceptance criteria; allowed for whoever can move the task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := map[string]any{}
			if cmd.Flags().Changed("title") {
				req["title"] = title
			}
			if cmd.Flags().Changed("body") || cmd.Flags().Changed("desc") {
				req["description"] = body
			}
			if cmd.Flags().Changed("ac") {
				req["ac"] = ac
			}
			if expectedUpdatedAt != "" {
				req["expected_updated_at"] = expectedUpdatedAt
			}
			return a.actionRef("edit", args[0], req)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "new title")
	cmd.Flags().StringVar(&body, "body", "", "new description body")
	cmd.Flags().StringVar(&body, "desc", "", "same as --body")
	cmd.Flags().StringArrayVar(&ac, "ac", nil, "new acceptance criterion (repeatable); keeps ticks on unchanged texts")
	cmd.Flags().StringVar(&expectedUpdatedAt, "if-updated-at", "", "optimistic lock against current updated_at")
	cmd.MarkFlagsOneRequired("title", "body", "desc", "ac")
	return cmd
}

func optArg(args []string, i int) string {
	if len(args) > i {
		return args[i]
	}
	return ""
}

func (a *app) actionRef(name, ref string, body any) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	var t core.Task
	raw, err := c.post("/api/tasks/"+url.PathEscape(ref)+"/"+name, body, &t)
	if err != nil {
		return err
	}
	a.emit(raw, func() {
		fmt.Fprintln(a.out, actionLine(t))
		for _, w := range t.Warnings {
			fmt.Fprintf(os.Stderr, "提示：%s\n", w)
		}
	})
	return nil
}

func (a *app) passCmd() *cobra.Command {
	var to string
	cmd := &cobra.Command{
		Use:   "pass <task> [result]",
		Short: "Finish my stage and move the task to the next stage",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("pass", args[0], map[string]string{"result": optArg(args, 1), "to": to})
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "change the next stage's assignee")
	return cmd
}

func (a *app) rejectCmd() *cobra.Command {
	var to string
	cmd := &cobra.Command{
		Use:   "reject <task> <reason>",
		Short: "Send the task back to the previous stage (or --to a named stage)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("reject", args[0], map[string]string{"reason": args[1], "to": to})
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "stage to send back to")
	return cmd
}

func (a *app) waitCmd() *cobra.Command {
	var on, next string
	var block bool
	var replaceID int64
	cmd := &cobra.Command{
		Use:   "wait <task> <what> --on <member>",
		Short: "Ask a member for something without locking the whole task (pass --block to lock)",
		Example: `  fixer wait FX-12 "原始数据表" --on 王五 --next "2026-12-08 10:00"
  fixer wait FX-12 "审批 Handler 489" --on 阿拓 --replace 3
  fixer wait FX-12 "客户：盖章合同" --block --next "2026-12-08 10:00"`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"on": on, "for": args[1], "blocking": block}
			if next != "" {
				body["next"] = next
			}
			if cmd.Flags().Changed("replace") {
				body["replace_id"] = replaceID
			}
			return a.actionRef("wait", args[0], body)
		},
	}
	cmd.Flags().StringVar(&on, "on", "", "member being waited on; they get a notice and see it in fixer ready")
	cmd.Flags().StringVar(&next, "next", "", "when to check back: 2006-01-02 or \"2006-01-02 15:04\" (default: 24h from now)")
	cmd.Flags().BoolVar(&block, "block", false, "lock the whole task as waiting (default: parallel non-blocking wait)")
	cmd.Flags().Int64Var(&replaceID, "replace", 0, "update an existing open wait item id in place (e.g. W#3 -> 3)")
	return cmd
}

func (a *app) logCmd() *cobra.Command {
	var due, next string
	var progress int
	var waitID int64
	var mentions []string
	cmd := &cobra.Command{
		Use:   "log <task> <content>",
		Short: "Record progress, answer a wait item, or mention members on the task",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"content": args[1]}
			if next != "" {
				body["next"] = next
			}
			if cmd.Flags().Changed("progress") {
				body["progress"] = progress
			}
			if cmd.Flags().Changed("wait") {
				body["wait_id"] = waitID
			}
			if len(mentions) > 0 {
				body["mentions"] = mentions
			}
			if cmd.Flags().Changed("due") {
				body["due"] = due
			}
			return a.actionRef("log", args[0], body)
		},
	}
	cmd.Flags().StringVar(&next, "next", "", "next check-back time (waiting task: assignee; open task: requester)")
	cmd.Flags().IntVar(&progress, "progress", 0, "progress percentage, 0-100")
	cmd.Flags().Int64Var(&waitID, "wait", 0, "resolve a specific open wait item id (e.g. W#3 -> 3)")
	cmd.Flags().StringArrayVar(&mentions, "mention", nil, "notify a member on this task (repeatable; inline @name also works)")
	cmd.Flags().StringVar(&due, "due", "", "")
	cmd.Flags().MarkHidden("due")
	return cmd
}

func (a *app) noticesCmd() *cobra.Command {
	var after int64
	var limit int
	cmd := &cobra.Command{
		Use:   "notices",
		Short: "List my notices after a cursor",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{"after": {strconv.FormatInt(after, 10)}}
			if cmd.Flags().Changed("limit") {
				q.Set("limit", strconv.Itoa(limit))
			}
			var page core.NoticePage
			raw, err := c.get("/api/notices", q, &page)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, n := range page.Items {
					fmt.Fprintf(a.out, "%d  %s  %s %s  %s：%s\n", n.ID, fmtTime(n.At), n.Ref, n.Title, noticeWord[n.Kind], strings.TrimPrefix(n.From+"｜"+n.Body, "｜"))
				}
				fmt.Fprintf(a.out, "cursor %d\n", page.Cursor)
			})
			return nil
		},
	}
	cmd.Flags().Int64Var(&after, "after", 0, "return notices with id greater than this")
	cmd.Flags().IntVar(&limit, "limit", 0, "max rows (default 100, at most 500)")
	return cmd
}

func (a *app) doneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "done <task> [result]",
		Short: "Accept and close the task",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("done", args[0], map[string]string{"result": optArg(args, 1)})
		},
	}
}

func (a *app) cancelCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cancel <task> <reason>",
		Short: "Cancel/void a task without counting it as completed",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("cancel", args[0], map[string]string{"reason": args[1]})
		},
	}
}

func (a *app) returnCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "return <task> <what is missing, who can decide>",
		Short:   "Hand the task back to its requester when it cannot be done as asked; unmet criteria stay unticked",
		Example: `  fixer return FX-12 "供应商没有 2023 年原始台账，能否改用 2024 年数据需要王五定"`,
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("return", args[0], map[string]string{"reason": args[1]})
		},
	}
}

func (a *app) reopenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reopen <task> [reason]",
		Short: "Reopen a done task, or end a wait",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.actionRef("reopen", args[0], map[string]string{"reason": optArg(args, 1)})
		},
	}
}

func (a *app) assignCmd() *cobra.Command {
	var to, stage string
	cmd := &cobra.Command{
		Use:   "assign <task> --to <person>",
		Short: "Change the assignee of the current (or --stage) stage",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if to == "" {
				return errors.New("需要 --to <人>")
			}
			return a.actionRef("assign", args[0], map[string]string{"to": to, "stage": stage})
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "new assignee")
	cmd.Flags().StringVar(&stage, "stage", "", "stage name (default: current)")
	return cmd
}

func (a *app) claimCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "claim <task> --as <subagent>",
		Short: "Record which subagent handles the current stage",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.as == "" {
				return errors.New("需要 --as <子代理名>")
			}
			return a.actionRef("claim", args[0], map[string]string{"as": a.as})
		},
	}
}

func (a *app) checkCmd() *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "check <task> <n>",
		Short: "Tick acceptance criterion n",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("序号无效：%s", args[1])
			}
			return a.actionRef("check", args[0], map[string]any{"index": n, "undo": undo})
		},
	}
	cmd.Flags().BoolVar(&undo, "undo", false, "untick")
	return cmd
}

func (a *app) readyCmd() *cobra.Command {
	var details bool
	cmd := &cobra.Command{
		Use:   "ready",
		Short: "List what I should act on now",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var items []core.ReadyItem
			raw, err := c.get("/api/ready", nil, &items)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				if len(items) == 0 {
					fmt.Fprintln(a.out, "没有该你处理的任务")
					return
				}
				if details {
					for _, it := range items {
						fmt.Fprintf(a.out, "%s\n    %s\n", taskRow(it.Task), it.Action)
					}
					return
				}
				reasons := make(map[int64][]string, len(items))
				for _, it := range items {
					label := readyReasonWord[it.Reason]
					if it.WaitID != nil {
						label += fmt.Sprintf("[W#%d]", *it.WaitID)
					}
					reasons[it.ID] = append(reasons[it.ID], label)
				}
				for _, it := range items {
					if r, ok := reasons[it.ID]; ok {
						fmt.Fprintln(a.out, oneLine(taskHead(it.Task, true)+"｜"+strings.Join(r, "、")))
						delete(reasons, it.ID)
					}
				}
			})
			return nil
		},
	}
	cmd.Flags().BoolVar(&details, "details", false, "print the latest context and suggested action")
	return cmd
}

func (a *app) showCmd() *cobra.Command {
	var owner string
	var github bool
	cmd := &cobra.Command{
		Use:   "show <task> [task...]",
		Short: "Show tasks with stages, tree, records and linked GitHub status",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var details []core.TaskDetail
			var raw json.RawMessage
			if len(args) == 1 {
				details = make([]core.TaskDetail, 1)
				raw, err = c.get("/api/tasks/"+url.PathEscape(args[0]), nil, &details[0])
			} else {
				raw, err = c.get("/api/tasks/batch", url.Values{"ref": args}, &details)
			}
			if err != nil {
				return err
			}
			withStatus := github && (!a.jsonOut || cmd.Flags().Changed("github"))
			if a.jsonOut && !withStatus {
				a.emit(raw, nil)
				return nil
			}
			if !withStatus {
				for i, detail := range details {
					if i > 0 {
						fmt.Fprintln(a.out)
					}
					printTask(a.out, detail)
				}
				return nil
			}
			tasks := withGitHubStatus(cmd.Context(), details, owner)
			if a.jsonOut {
				enc := json.NewEncoder(a.out)
				if len(args) == 1 {
					return enc.Encode(tasks[0])
				}
				return enc.Encode(tasks)
			}
			for i, task := range tasks {
				if i > 0 {
					fmt.Fprintln(a.out)
				}
				printTask(a.out, task.TaskDetail)
				printGitHub(a.out, task.GitHub)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&owner, "github-owner", os.Getenv("FIXER_GITHUB_OWNER"), "GitHub owner for repo#123 references")
	cmd.Flags().BoolVar(&github, "github", true, "include GitHub status in text output (pass --github to include it in JSON)")
	return cmd
}

func (a *app) listCmd() *cobra.Command {
	var project, assignee, requester, waitingOn, state, search string
	var limit int
	cmd := &cobra.Command{
		Use:        "list",
		SuggestFor: []string{"tasks"},
		Short:      "List tasks (\"me\" works for person filters)",
		Args:       cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{}
			for k, v := range map[string]string{"project": project, "assignee": assignee, "requester": requester, "waiting_on": waitingOn, "state": state, "search": search} {
				if v != "" {
					q.Set(k, v)
				}
			}
			if cmd.Flags().Changed("limit") {
				q.Set("limit", strconv.Itoa(limit))
			}
			var ts []core.Task
			raw, err := c.get("/api/tasks", q, &ts)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, t := range ts {
					fmt.Fprintln(a.out, taskRow(t))
				}
			})
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&project, "project", "", "project")
	f.StringVar(&assignee, "assignee", "", "current assignee")
	f.StringVar(&requester, "requester", "", "requester")
	f.StringVar(&requester, "creator", "", "same as --requester")
	f.StringVar(&waitingOn, "waiting-on", "", "person being waited on")
	f.StringVar(&state, "state", "active", "open, waiting, done, cancelled, active, or all")
	f.StringVar(&search, "search", "", "match text in the title and task content")
	f.IntVar(&limit, "limit", 0, "max rows")
	return cmd
}

func (a *app) projectCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "project", Short: "Projects"}
	var in core.ProjectInput
	add := &cobra.Command{
		Use:   "add <name>",
		Short: "Create a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Name = args[0]
			c, err := a.client()
			if err != nil {
				return err
			}
			var p core.Project
			raw, err := c.post("/api/projects", in, &p)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				fmt.Fprintf(a.out, "已创建项目 %s（%s）负责人 %s\n", p.Name, orDash(p.Category), p.Owner)
			})
			return nil
		},
	}
	add.Flags().StringVar(&in.Category, "category", "", "category")
	add.Flags().StringVar(&in.Owner, "owner", "", "owner (default: me)")
	add.Flags().StringVar(&in.Goal, "goal", "", "goal")
	list := &cobra.Command{
		Use:   "list",
		Short: "Projects with progress, rolled up by category",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var out struct {
				Projects   []core.Project  `json:"projects"`
				Categories []core.Category `json:"categories"`
			}
			raw, err := c.get("/api/projects", nil, &out)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, cat := range out.Categories {
					fmt.Fprintf(a.out, "%s  %d/%d\n", orDash(cat.Name), cat.Done, cat.Total)
					for _, p := range out.Projects {
						if p.Category == cat.Name {
							fmt.Fprintf(a.out, "  %s  %d/%d  @%s  %s\n", p.Name, p.Done, p.Total, p.Owner, p.Goal)
						}
					}
				}
			})
			return nil
		},
	}
	show := &cobra.Command{
		Use:   "show <name>",
		Short: "Project board: tasks by stage",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var b core.Board
			raw, err := c.get("/api/projects/"+url.PathEscape(args[0]), nil, &b)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				p := b.Project
				fmt.Fprintf(a.out, "%s（%s）%d/%d  @%s  %s\n", p.Name, orDash(p.Category), p.Done, p.Total, p.Owner, p.Goal)
				for _, col := range b.Columns {
					fmt.Fprintf(a.out, "\n[%s]\n", orDash(col))
					for _, t := range b.Tasks {
						if t.State != "done" && t.StageName == col {
							fmt.Fprintf(a.out, "  %s %s @%s\n", t.Ref, t.Title, t.Assignee)
						}
					}
				}
				fmt.Fprintln(a.out, "\n[完成]")
				for _, t := range b.Tasks {
					if t.State == "done" {
						fmt.Fprintf(a.out, "  %s %s\n", t.Ref, t.Title)
					}
				}
			})
			return nil
		},
	}
	cmd.AddCommand(add, list, show)
	return cmd
}

func (a *app) templateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "template", Short: "Stage templates"}
	var category string
	add := &cobra.Command{
		Use:     "add <name> <stage> [stage...]",
		Short:   "Save an ordered list of stage names",
		Example: `  fixer template add 数据生产 收资 录入 审核 试算 验收 --category 数据`,
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var t core.Template
			raw, err := c.post("/api/templates", core.TemplateInput{Name: args[0], Category: category, Stages: args[1:]}, &t)
			if err != nil {
				return err
			}
			a.emit(raw, func() { fmt.Fprintf(a.out, "已保存模板 %s：%s\n", t.Name, strings.Join(t.Stages, " → ")) })
			return nil
		},
	}
	add.Flags().StringVar(&category, "category", "", "project category (default: global)")
	var listCat string
	list := &cobra.Command{
		Use:   "list",
		Short: "List templates",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{}
			if listCat != "" {
				q.Set("category", listCat)
			}
			var ts []core.Template
			raw, err := c.get("/api/templates", q, &ts)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, t := range ts {
					scope := t.Category
					if scope == "" {
						scope = "通用"
					}
					fmt.Fprintf(a.out, "%d  %s（%s）%s\n", t.ID, t.Name, scope, strings.Join(t.Stages, " → "))
				}
			})
			return nil
		},
	}
	list.Flags().StringVar(&listCat, "category", "", "category")
	rm := &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a template",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			raw, err := c.do("DELETE", "/api/templates/"+url.PathEscape(args[0]), nil)
			if err != nil {
				return err
			}
			a.emit(raw, func() { fmt.Fprintln(a.out, "已删除") })
			return nil
		},
	}
	cmd.AddCommand(add, list, rm)
	return cmd
}

func (a *app) membersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "members",
		Short: "List members",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var ms []core.Member
			raw, err := c.get("/api/members", nil, &ms)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, m := range ms {
					line := fmt.Sprintf("%-6s %s", m.Kind, m.Name)
					if m.Owner != "" {
						line += "  归属 " + m.Owner
					}
					if m.IsAdmin {
						line += "  管理员"
					}
					if m.Disabled {
						line += "  已停用"
					}
					fmt.Fprintln(a.out, line)
				}
			})
			return nil
		},
	}
}

func (a *app) adminCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "admin", Short: "Administration"}
	agent := &cobra.Command{Use: "agent", Short: "Agent members"}
	var owner string
	add := &cobra.Command{
		Use:   "add <name>",
		Short: "Create an agent and print its token once",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var out struct {
				Member core.Member `json:"member"`
				Token  string      `json:"token"`
			}
			raw, err := c.post("/api/admin/members", map[string]string{"kind": "agent", "name": args[0], "owner": owner}, &out)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				fmt.Fprintf(a.out, "已创建 agent %s\n令牌（只显示这一次）：%s\n在 agent 所在机器上运行：fixer login %s --token %s\n", out.Member.Name, out.Token, c.cfg.Server, out.Token)
			})
			return nil
		},
	}
	add.Flags().StringVar(&owner, "owner", "", "owning human")
	agent.AddCommand(add)
	sync := &cobra.Command{Use: "sync", Short: "Import members from an identity provider"}
	var depts []int64
	var users []string
	syncDT := &cobra.Command{
		Use:     "dingtalk --dept <id> --user <userid>",
		Short:   "Import the chosen DingTalk departments and people; browse them with: fixer admin sync dingtalk ls",
		Example: "  fixer admin sync dingtalk ls\n  fixer admin sync dingtalk ls 12345\n  fixer admin sync dingtalk --dept 12345 --user manager01",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var out map[string]int
			raw, err := c.post("/api/admin/sync/dingtalk", map[string]any{"departments": depts, "users": users}, &out)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				fmt.Fprintf(a.out, "选中 %d 人，新增 %d，更新 %d\n", out["seen"], out["created"], out["updated"])
			})
			return nil
		},
	}
	syncDT.Flags().Int64SliceVar(&depts, "dept", nil, "department id, including its sub-departments (repeatable)")
	syncDT.Flags().StringSliceVar(&users, "user", nil, "DingTalk userid (repeatable)")
	syncDT.AddCommand(&cobra.Command{
		Use:   "ls [dept-id]",
		Short: "List sub-departments and people of a DingTalk department (default: the root)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{}
			if len(args) == 1 {
				q.Set("dept", args[0])
			}
			var out struct {
				Departments []struct {
					ID   int64  `json:"id"`
					Name string `json:"name"`
				} `json:"departments"`
				Users []core.OrgUser `json:"users"`
			}
			raw, err := c.get("/api/admin/sync/dingtalk", q, &out)
			if err != nil {
				return err
			}
			a.emit(raw, func() {
				for _, d := range out.Departments {
					fmt.Fprintf(a.out, "部门  %-12d %s\n", d.ID, d.Name)
				}
				for _, u := range out.Users {
					fmt.Fprintf(a.out, "人    %-12s %s\n", u.UserID, u.Name)
				}
			})
			return nil
		},
	})
	sync.AddCommand(syncDT)
	cmd.AddCommand(agent, sync, a.adminMemberCmd())
	return cmd
}

func (a *app) memberID(c *client, name string) (int64, error) {
	var ms []core.Member
	if _, err := c.get("/api/members", nil, &ms); err != nil {
		return 0, err
	}
	for _, m := range ms {
		if m.Name == name {
			return m.ID, nil
		}
	}
	return 0, fmt.Errorf("成员不存在：%s", name)
}

func (a *app) adminMemberCmd() *cobra.Command {
	member := &cobra.Command{Use: "member", Short: "Manage members"}
	var name, kind, owner string
	var disable, enable bool
	cmd := &cobra.Command{
		Use:   "set <name>",
		Short: "Rename a member, change kind/owner, or disable or enable a member",
		Long:  `Disabling adds （已停用） to the member name. Use the current name to re-enable the member and restore the original name if available.`,
		Example: `  fixer admin member set collector --disable
  fixer admin member set "collector（已停用）" --enable
  fixer admin member set collector --name harvester --owner Alex
  fixer admin member set bot --kind agent --owner Alex`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var patch core.MemberPatch
			if cmd.Flags().Changed("name") {
				patch.Name = &name
			}
			if cmd.Flags().Changed("kind") {
				patch.Kind = &kind
			}
			if cmd.Flags().Changed("owner") {
				patch.Owner = &owner
			}
			if disable || enable {
				patch.Disabled = &disable
			}
			if patch == (core.MemberPatch{}) {
				return errors.New("需要 --name、--kind、--owner、--disable 或 --enable")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := a.memberID(c, args[0])
			if err != nil {
				return err
			}
			var m core.Member
			raw, err := c.do(http.MethodPatch, "/api/admin/members/"+strconv.FormatInt(id, 10), patch)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &m); err != nil {
				return err
			}
			a.emit(raw, func() { fmt.Fprintln(a.out, "已更新成员", m.Name) })
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name; members bound to DingTalk or enterprise login follow that name")
	cmd.Flags().StringVar(&kind, "kind", "", "member kind: human, agent, or service (admin only)")
	cmd.Flags().StringVar(&owner, "owner", "", "new owner of the agent (admin only)")
	cmd.Flags().BoolVar(&disable, "disable", false, "disable the member (admin only)")
	cmd.Flags().BoolVar(&enable, "enable", false, "enable the member (admin only)")
	cmd.MarkFlagsMutuallyExclusive("disable", "enable")
	member.AddCommand(cmd)
	return member
}
