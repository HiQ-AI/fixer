package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

var stateWord = map[string]string{"open": "进行", "waiting": "等待", "done": "完成", "cancelled": "作废"}

var kindWord = map[string]string{
	"created": "创建", "assigned": "指派", "passed": "交接", "contacted": "联系", "waiting": "等待",
	"concluded": "结论", "closed": "关闭", "cancelled": "作废", "reopened": "重开", "sent_back": "退回", "claimed": "认领",
	"progress": "进展", "checked": "验收", "updated": "修改", "returned": "交回",
}

var noticeWord = map[string]string{
	"turn": "轮到你", "accept": "待你验收", "sent_back": "被退回", "chase": "该追了", "escalate": "催了两次没回",
	"escalate_wait": "等人追了两次没回", "finished": "已完成", "cancelled": "已作废", "chased": "催办", "returned": "被交回", "awaited": "在等你",
	"wait_answered": "待回已答复", "mentioned": "@了你",
}

var readyReasonWord = map[string]string{
	"turn": "轮到你", "returned": "交回给你", "awaited": "在等你", "chase": "该回查",
	"escalate": "你发起的单卡住了", "escalate_wait": "你发起的单等不到回复",
}

func fmtTime(t time.Time) string { return t.Local().Format("01-02 15:04") }

func fmtDur(sec int64) string {
	d := time.Duration(sec) * time.Second
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
}

func taskLine(t core.Task) string {
	return taskHead(t, true)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func actionLine(t core.Task) string {
	stage := "—"
	if t.State != "done" && t.State != "cancelled" {
		stage = stageName(t, t.Stage)
	}
	waiting, chase := "不在等待", "—"
	if t.State == "waiting" {
		waiting = core.WaitText(t)
		if t.ChaseAt != nil {
			chase = t.ChaseAt.Local().Format("2006-01-02 15:04 -07:00")
		}
	} else if t.State == "open" && t.NextCheckAt != nil {
		chase = t.NextCheckAt.Local().Format("2006-01-02 15:04 -07:00")
	}
	var open []string
	for _, c := range t.Criteria {
		if !c.Checked {
			open = append(open, strconv.Itoa(c.Idx))
		}
	}
	if len(open) == 0 {
		open = []string{"无"}
	}
	return oneLine(fmt.Sprintf("%s｜环节 %s｜%s｜下次回查 %s｜未勾验收 %s", taskHead(t, false), stage, waiting, chase, strings.Join(open, "、")))
}

func taskRow(t core.Task) string {
	line := taskHead(t, false)
	if c := taskContext(t); c != "" {
		line += "\n    " + c
	}
	return line
}

func taskContext(t core.Task) string {
	if t.State == "waiting" {
		c := core.WaitText(t)
		if t.ChaseAt != nil {
			c += "，回查 " + fmtTime(*t.ChaseAt)
		}
		return c
	}
	if t.LastRecord == nil {
		if t.State == "open" && t.NextCheckAt != nil {
			return "回查 " + fmtTime(*t.NextCheckAt)
		}
		return ""
	}
	body := []rune(strings.Join(strings.Fields(t.LastRecord.Body), " "))
	if len(body) > 80 {
		body = append(body[:80], '…')
	}
	line := fmt.Sprintf("%s %s：%s", t.LastRecord.From, fmtTime(t.LastRecord.At), string(body))
	if t.State == "open" && t.NextCheckAt != nil {
		line = "回查 " + fmtTime(*t.NextCheckAt) + "｜" + line
	}
	return line
}

func taskHead(t core.Task, wait bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-7s [%s] %s  @%s", t.Ref, stateWord[t.State], t.Label(), t.Assignee)
	if len(t.Stages) > 1 {
		fmt.Fprintf(&b, "  %d/%d", t.Stage+1, len(t.Stages))
	}
	if t.ClaimedAs != "" {
		fmt.Fprintf(&b, "（%s）", t.ClaimedAs)
	}
	if t.ReturnedAt != nil {
		b.WriteString("  已交回")
	}
	if wait && t.State == "waiting" {
		b.WriteString("  " + core.WaitText(t))
	} else if wait && len(t.Waits) > 0 {
		fmt.Fprintf(&b, "  待回 %d 条", len(t.Waits))
	}
	if t.ChildrenTotal > 0 {
		fmt.Fprintf(&b, "  子任务 %d/%d", t.ChildrenDone, t.ChildrenTotal)
		if t.ChildrenReturned > 0 {
			fmt.Fprintf(&b, "（交回 %d）", t.ChildrenReturned)
		}
	}
	if t.Blocked {
		b.WriteString("  被依赖卡住")
	}
	if t.Confidential {
		b.WriteString("  保密")
	}
	if t.Progress != nil {
		fmt.Fprintf(&b, "  进度 %d%%", *t.Progress)
	}
	if t.DueAt != nil && t.State != "done" && t.State != "cancelled" {
		fmt.Fprintf(&b, "  截止 %s", fmtTime(*t.DueAt))
	}
	if t.State == "open" && t.NextCheckAt != nil {
		fmt.Fprintf(&b, "  回查 %s", fmtTime(*t.NextCheckAt))
	}
	return b.String()
}

func printTask(w io.Writer, d core.TaskDetail) {
	t := d.Task
	fmt.Fprintf(w, "%s %s\n", t.Ref, t.Title)
	if t.Description != "" {
		fmt.Fprintf(w, "\n%s\n\n", t.Description)
	}
	state := stateWord[t.State]
	if t.ReturnedAt != nil {
		state += "·已交回"
	}
	fmt.Fprintf(w, "项目 %s｜发起 %s｜状态 %s｜当前 %s @%s", t.Project, t.Requester, state, orDash(t.StageName), t.Assignee)
	if t.ClaimedAs != "" {
		fmt.Fprintf(w, "（%s）", t.ClaimedAs)
	}
	fmt.Fprintln(w)
	if t.DueAt != nil {
		fmt.Fprintf(w, "截止 %s\n", fmtTime(*t.DueAt))
	}
	if t.Progress != nil {
		fmt.Fprintf(w, "进度 %d%%\n", *t.Progress)
	}
	if t.State == "waiting" {
		fmt.Fprintf(w, "%s｜回查 %s\n", core.WaitText(t), fmtTime(*t.ChaseAt))
	} else if t.State == "open" && t.NextCheckAt != nil {
		fmt.Fprintf(w, "回查 %s\n", fmtTime(*t.NextCheckAt))
	}
	if t.Result != "" {
		fmt.Fprintf(w, "结果 %s\n", t.Result)
	}
	if len(t.Stages) > 1 || t.Stages[0].Name != "" {
		fmt.Fprintln(w, "\n环节")
		for _, st := range t.Stages {
			mark := " "
			if st.Idx == t.Stage && t.State != "done" && t.State != "cancelled" {
				mark = "▶"
			} else if st.Idx < t.Stage || t.State == "done" {
				mark = "✓"
			}
			spent := st.SpentSeconds
			if st.EnteredAt != nil {
				spent += int64(time.Since(*st.EnteredAt).Seconds())
			}
			fmt.Fprintf(w, " %s %d. %s @%s  %s", mark, st.Idx+1, orDash(st.Name), st.Assignee, fmtDur(spent))
			if st.SentBack > 0 {
				fmt.Fprintf(w, "  退回 %d 次", st.SentBack)
			}
			if st.Result != "" {
				fmt.Fprintf(w, "  → %s", st.Result)
			}
			fmt.Fprintln(w)
		}
	}
	if len(t.Waits) > 0 {
		fmt.Fprintln(w, "\n待回")
		for _, tw := range t.Waits {
			who := ""
			if tw.On != "" {
				who = " @" + tw.On
			}
			lock := ""
			if tw.Blocking {
				lock = " [锁单]"
			}
			chase := ""
			if tw.ChaseAt != nil {
				chase = "｜回查 " + fmtTime(*tw.ChaseAt)
			}
			fmt.Fprintf(w, " W#%d%s %s%s%s\n", tw.ID, who, tw.What, lock, chase)
		}
	}
	if len(t.Criteria) > 0 {
		fmt.Fprintln(w, "\n验收条件")
		for _, c := range t.Criteria {
			box := "[ ]"
			if c.Checked {
				box = "[x]"
			}
			fmt.Fprintf(w, " %s %d. %s", box, c.Idx, c.Text)
			if c.Checked {
				fmt.Fprintf(w, "（%s %s）", c.CheckedBy, fmtTime(*c.CheckedAt))
			}
			fmt.Fprintln(w)
		}
	}
	if len(d.Ancestors) > 0 || len(d.Children) > 0 {
		fmt.Fprintln(w, "\n任务树")
		for i, a := range d.Ancestors {
			fmt.Fprintf(w, " %s%s %s [%s]\n", strings.Repeat("  ", i), a.Ref, a.Title, stateWord[a.State])
		}
		base := len(d.Ancestors)
		fmt.Fprintf(w, " %s%s %s ◀\n", strings.Repeat("  ", base), t.Ref, t.Title)
		for _, c := range d.Children {
			title := c.Title
			if c.StageName != "" {
				title += " · " + c.StageName
			}
			state := stateWord[c.State]
			if c.Returned {
				state += "·已交回"
			}
			fmt.Fprintf(w, " %s%s %s @%s [%s]\n", strings.Repeat("  ", base+c.Depth), c.Ref, title, c.Assignee, state)
		}
	}
	if len(t.DependsOn) > 0 {
		fmt.Fprintf(w, "\n依赖 %s\n", strings.Join(t.DependsOn, " "))
	}
	if len(d.Dependents) > 0 {
		fmt.Fprintf(w, "被依赖 %s\n", briefRefs(d.Dependents))
	}
	if d.From != nil {
		fmt.Fprintf(w, "发现于 %s %s\n", d.From.Ref, d.From.Title)
	}
	if len(d.Discovered) > 0 {
		fmt.Fprintf(w, "由此发现 %s\n", briefRefs(d.Discovered))
	}
	fmt.Fprintln(w, "\n记录")
	for _, r := range d.Records {
		actor := r.Actor
		if r.Subagent != "" {
			actor += "/" + r.Subagent
		}
		move := ""
		if r.FromStage != nil && r.ToStage != nil {
			move = fmt.Sprintf(" %s→%s", stageName(t, *r.FromStage), stageName(t, *r.ToStage))
		}
		fmt.Fprintf(w, " %s %s %s%s %s\n", fmtTime(r.At), actor, kindWord[r.Kind], move, r.Content)
	}
}

func stageName(t core.Task, idx int) string {
	if idx < len(t.Stages) && t.Stages[idx].Name != "" {
		return t.Stages[idx].Name
	}
	return fmt.Sprintf("%d", idx+1)
}

func briefRefs(bs []core.TaskBrief) string {
	parts := make([]string, len(bs))
	for i, b := range bs {
		parts[i] = b.Ref
	}
	return strings.Join(parts, " ")
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
