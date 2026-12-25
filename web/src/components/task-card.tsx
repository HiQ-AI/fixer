import { Link } from "react-router"
import { CalendarClock, EyeOff, GitBranch, Hourglass, Lock } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Empty } from "@/components/page"
import { Person } from "@/components/member"
import { ReturnedBadge, StateBadge, StateIcon } from "@/components/state-badge"
import { t } from "@/i18n"
import { fmtTime } from "@/lib/format"
import type { ReadyItem, Task } from "@/lib/types"
import { cn } from "@/lib/utils"

const reasonTone = {
  turn: "bg-primary text-primary-foreground",
  returned: "bg-destructive text-white",
  awaited: "bg-warning text-white dark:text-black",
  chase: "bg-warning text-white dark:text-black",
  escalate: "bg-destructive text-white",
  escalate_wait: "bg-destructive text-white",
}

export function isOverdue(task: Task) {
  return !!task.due_at && task.state !== "done" && task.state !== "cancelled" && new Date(task.due_at) < new Date()
}

export function StageDots({ task, className }: { task: Task; className?: string }) {
  if (task.stages.length < 2) return null
  return (
    <div className={cn("flex items-center gap-1", className)}>
      {task.stages.map((s) => (
        <span
          key={s.idx}
          title={`${s.name} · ${s.assignee}`}
          className={cn(
            "h-1 w-4 rounded-full",
            task.state === "done" || s.idx < task.stage ? "bg-success" : s.idx === task.stage ? "bg-primary" : "bg-border",
          )}
        />
      ))}
      <span className="ml-1 text-[11px] tabular-nums text-muted-foreground">{t("task.step", { cur: Math.min(task.stage + 1, task.stages.length), total: task.stages.length })}</span>
    </div>
  )
}

export function Due({ task, className }: { task: Task; className?: string }) {
  if (!task.due_at || task.state === "done") return null
  const overdue = isOverdue(task)
  return (
    <span className={cn("inline-flex items-center gap-1 tabular-nums", overdue && "font-medium text-destructive", className)}>
      <CalendarClock className="size-3.5" />
      {overdue ? t("task.overdue", { time: fmtTime(task.due_at) }) : fmtTime(task.due_at)}
    </span>
  )
}

export function TaskCard({ task, reason, showProject = true }: { task: Task | ReadyItem; reason?: ReadyItem["reason"]; showProject?: boolean }) {
  const cur = task.stages[task.stage]
  return (
    <Link to={`/tasks/${task.ref}`} className="group flex items-start gap-3 px-4 py-3 transition-colors hover:bg-accent/60 focus-visible:bg-accent/60 focus-visible:outline-none">
      <StateIcon state={task.state} className="mt-0.5" />
      <div className="grid min-w-0 flex-1 grid-cols-1 gap-1.5 [overflow-wrap:anywhere]">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className={cn("font-medium leading-snug", (task.state === "done" || task.state === "cancelled") && "text-muted-foreground")}>{task.title}</span>
          {task.stage_name && <Badge variant="secondary" className="font-normal">{task.stage_name}</Badge>}
          {reason && <Badge className={cn("font-medium", reasonTone[reason])}>{t(`reason.${reason}`)}</Badge>}
          {task.returned_at && reason !== "returned" && <ReturnedBadge />}
          {task.confidential && (
            <Badge variant="outline" className="font-normal text-muted-foreground">
              <EyeOff />
              {t("task.confidential")}
            </Badge>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span className="font-mono">{task.ref}</span>
          {showProject && <span>{task.project}</span>}
          <Person name={task.assignee} kind={cur?.assignee_kind} suffix={task.claimed_as} avatarClassName="size-4 text-[9px]" />
          {task.state === "waiting" && (
            <span className="inline-flex min-w-0 items-center gap-1 text-warning">
              <Hourglass className="size-3.5 shrink-0" />
              <span className="truncate">{task.waiting_on ? t("task.waitingOn", { who: task.waiting_on }) : task.waiting_for || t("task.waiting")}</span>
            </span>
          )}
          {task.blocked && (
            <span className="inline-flex items-center gap-1">
              <Lock className="size-3.5" />
              {t("task.blocked")}
            </span>
          )}
          {task.children_total > 0 && (
            <span className="inline-flex items-center gap-1 tabular-nums">
              <GitBranch className="size-3.5" />
              {t("task.children", { done: task.children_done, total: task.children_total })}
              {task.children_returned > 0 && <span className="text-destructive">{t("task.childrenReturned", { n: task.children_returned })}</span>}
            </span>
          )}
          {task.due_at && task.state !== "done" && task.state !== "cancelled" && (
            <span className="inline-flex items-center gap-1 whitespace-nowrap">
              {task.state === "waiting" && t("task.due")}
              <Due task={task} />
            </span>
          )}
          {task.state === "waiting" && task.chase_at && (
            <span className="whitespace-nowrap tabular-nums">
              {t("task.chaseAt", { time: fmtTime(task.chase_at) })}
            </span>
          )}
        </div>
        {(task.stages.length > 1 || task.progress !== undefined) && (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <StageDots task={task} />
            {task.progress !== undefined && (
              <span className="flex items-center gap-2 text-[11px] tabular-nums text-muted-foreground">
                <span className="h-1 w-24 overflow-hidden rounded-full bg-border">
                  <span className="block h-full rounded-full bg-primary" style={{ width: `${task.progress}%` }} />
                </span>
                {task.progress}%
              </span>
            )}
          </div>
        )}
      </div>
      <StateBadge state={task.state} className="hidden sm:inline-flex" />
    </Link>
  )
}

export function TaskList({ tasks, showProject }: { tasks: (Task | ReadyItem)[]; showProject?: boolean }) {
  if (tasks.length === 0) return <Empty />
  return (
    <div className="divide-y overflow-hidden rounded-xl border bg-card shadow-xs">
      {tasks.map((x) => (
        <TaskCard key={x.id} task={x} reason={"reason" in x ? x.reason : undefined} showProject={showProject} />
      ))}
    </div>
  )
}
