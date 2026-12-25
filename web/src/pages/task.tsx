import { Days, Pager } from "@/components/task-page"
import { useState, type ReactNode } from "react"
import { Link, useParams } from "react-router"
import {
  ArrowRightLeft,
  Ban,
  Check,
  CheckCheck,
  ChevronRight,
  CircleDot,
  CornerUpLeft,
  GitBranch,
  Hourglass,
  Eye,
  EyeOff,
  MessageSquarePlus,
  Pencil,
  RotateCcw,
  Search,
  Undo2,
  UserRoundPen,
} from "lucide-react"
import { toast } from "sonner"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { NewTaskDialog } from "@/components/new-task-dialog"
import { PersonInput } from "@/components/person-input"
import { ReturnedBadge, StateBadge, StateIcon } from "@/components/state-badge"
import { Avatar, Person } from "@/components/member"
import { Loading } from "@/components/page"
import { Due, StageDots } from "@/components/task-card"
import { Progress } from "@/components/ui/progress"
import { useSession } from "@/lib/session"
import { t, tk } from "@/i18n"
import { post, showError, useLoad } from "@/lib/api"
import { fmtDur, fmtTime, stageSeconds } from "@/lib/format"
import type { Task, TaskBrief, TaskDetail } from "@/lib/types"
import { cn } from "@/lib/utils"

type Field = { key: string; label: string; kind: "text" | "person" | "stage" | "number" | "input"; required?: boolean; initial?: string }

function ActionDialog(props: {
  task: Task
  action: string
  title: string
  icon: ReactNode
  variant?: "default" | "outline" | "destructive" | "secondary"
  triggerClassName?: string
  fields: Field[]
  onDone: () => void
}) {
  const [open, setOpen] = useState(false)
  const init = () => Object.fromEntries(props.fields.map((f) => [f.key, f.initial ?? ""]))
  const [v, setV] = useState<Record<string, string>>(init)
  const earlier = props.task.stages.filter((s) => s.idx < props.task.stage)
  const submit = () => {
    const payload: Record<string, unknown> = {}
    for (const f of props.fields) {
      const val = v[f.key] ?? ""
      if (f.kind === "number") {
        if (val.trim() !== "") payload[f.key] = Number(val)
      } else if (f.kind === "input") {
        if (val.trim() !== "") payload[f.key] = val.trim()
      } else {
        payload[f.key] = val
      }
    }
    return post(`/api/tasks/${props.task.ref}/${props.action}`, payload)
      .then(() => {
        toast.success(props.title)
        setOpen(false)
        props.onDone()
      })
      .catch(showError)
  }
  const ready = props.fields.every((f) => !f.required || v[f.key]?.trim())
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (o) setV(init())
      }}
    >
      <DialogTrigger asChild>
        <Button size="sm" variant={props.triggerClassName ? "outline" : (props.variant ?? "outline")} className={props.triggerClassName}>
          {props.icon}
          {props.title}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          {props.fields.map((f) => (
            <div key={f.key} className="grid gap-2">
              <Label>{f.label}</Label>
              {f.kind === "text" && <Textarea value={v[f.key]} onChange={(e) => setV({ ...v, [f.key]: e.target.value })} rows={3} />}
              {f.kind === "input" && <input className="flex h-9 w-full rounded-md border bg-transparent px-3 py-1 text-sm shadow-xs" value={v[f.key]} onChange={(e) => setV({ ...v, [f.key]: e.target.value })} />}
              {f.kind === "number" && <input type="number" min={0} max={100} className="flex h-9 w-full rounded-md border bg-transparent px-3 py-1 text-sm shadow-xs" value={v[f.key]} onChange={(e) => setV({ ...v, [f.key]: e.target.value })} />}
              {f.kind === "person" && <PersonInput value={v[f.key]} onChange={(x) => setV({ ...v, [f.key]: x })} />}
              {f.kind === "stage" && (
                <Select value={v[f.key]} onValueChange={(x) => setV({ ...v, [f.key]: x })}>
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {earlier.map((s) => (
                      <SelectItem key={s.idx} value={s.name}>
                        {s.idx + 1}. {s.name} · {s.assignee}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
          ))}
        </div>
        <DialogFooter>
          <Button onClick={submit} variant={props.variant === "destructive" ? "destructive" : "default"} disabled={!ready}>
            {t("common.confirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function EditTaskDialog({ task, onDone }: { task: Task; onDone: () => void }) {
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState(task.title)
  const [description, setDescription] = useState(task.description ?? "")
  const [acText, setAcText] = useState(task.criteria.map((c) => c.text).join("\n"))
  const submit = () =>
    post(`/api/tasks/${task.ref}/edit`, {
      title: title.trim(),
      description,
      ac: acText.split("\n").map((s) => s.trim()).filter(Boolean),
      expected_updated_at: task.updated_at,
    })
      .then(() => {
        toast.success(t("action.edit"))
        setOpen(false)
        onDone()
      })
      .catch(showError)
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (o) {
          setTitle(task.title)
          setDescription(task.description ?? "")
          setAcText(task.criteria.map((c) => c.text).join("\n"))
        }
      }}
    >
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          <Pencil />
          {t("action.edit")}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("action.edit")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>{t("field.title")}</Label>
            <input className="flex h-9 w-full rounded-md border bg-transparent px-3 py-1 text-sm shadow-xs" value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div className="grid gap-2">
            <Label>{t("field.description")}</Label>
            <Textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={5} />
          </div>
          <div className="grid gap-2">
            <Label>{t("field.acLines")}</Label>
            <Textarea value={acText} onChange={(e) => setAcText(e.target.value)} rows={4} />
          </div>
        </div>
        <DialogFooter>
          <Button onClick={submit} disabled={!title.trim()}>
            {t("common.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Actions({ task, onDone }: { task: Task; onDone: () => void }) {
  const last = task.stage === task.stages.length - 1
  const next = task.stages[task.stage + 1]
  const prev = task.stages[task.stage - 1]
  if (task.state === "done" || task.state === "cancelled") {
    return (
      <div className="flex flex-wrap gap-2">
        <ActionDialog task={task} action="reopen" title={t("action.reopen")} icon={<RotateCcw />} fields={[{ key: "reason", label: t("field.reason"), kind: "text" }]} onDone={onDone} />
        <ActionDialog task={task} action="log" title={t("action.log")} icon={<MessageSquarePlus />} fields={[{ key: "content", label: t("field.content"), kind: "text", required: true }]} onDone={onDone} />
        <EditTaskDialog task={task} onDone={onDone} />
      </div>
    )
  }
  return (
    <div className="flex flex-wrap gap-2">
      {last ? (
        <ActionDialog task={task} action="pass" title={t("action.passLast")} variant="default" icon={<CheckCheck />} fields={[{ key: "result", label: t("field.conclusion"), kind: "text" }]} onDone={onDone} />
      ) : (
        <ActionDialog
          task={task}
          action="pass"
          title={t("action.pass")}
          variant="default"
          icon={<ArrowRightLeft />}
          fields={[
            { key: "result", label: t("field.result"), kind: "text" },
            { key: "to", label: `${t("field.nextAssignee")}（${next.name}）`, kind: "person", initial: next.assignee },
          ]}
          onDone={onDone}
        />
      )}
      {prev && (
        <ActionDialog
          task={task}
          action="reject"
          title={t("action.reject")}
          variant="destructive"
          triggerClassName="border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
          icon={<Undo2 />}
          fields={[
            { key: "reason", label: t("field.reason"), kind: "text", required: true },
            { key: "to", label: t("field.backTo"), kind: "stage", initial: prev.name },
          ]}
          onDone={onDone}
        />
      )}
      <ActionDialog
        task={task}
        action="return"
        title={t("action.return")}
        icon={<CornerUpLeft />}
        fields={[{ key: "reason", label: t("field.returnReason"), kind: "text", required: true }]}
        onDone={onDone}
      />
      {!last && <ActionDialog task={task} action="done" title={t("action.done")} icon={<Check />} fields={[{ key: "result", label: t("field.conclusion"), kind: "text" }]} onDone={onDone} />}
      {task.state === "waiting" ? (
        <ActionDialog task={task} action="reopen" title={t("action.resume")} icon={<CircleDot />} fields={[{ key: "reason", label: t("field.content"), kind: "text" }]} onDone={onDone} />
      ) : (
        <ActionDialog
          task={task}
          action="wait"
          title={t("action.wait")}
          icon={<Hourglass />}
          fields={[
            { key: "on", label: t("field.waitOn"), kind: "person" },
            { key: "for", label: t("field.waitFor"), kind: "text", required: true },
            { key: "next", label: t("field.next"), kind: "input" },
          ]}
          onDone={onDone}
        />
      )}
      <ActionDialog
        task={task}
        action="log"
        title={t("action.log")}
        icon={<MessageSquarePlus />}
        fields={[
          { key: "content", label: t("field.content"), kind: "text", required: true },
          { key: "progress", label: t("field.progress"), kind: "number" },
          { key: "next", label: t("field.next"), kind: "input" },
        ]}
        onDone={onDone}
      />
      <ActionDialog task={task} action="assign" title={t("action.assign")} icon={<UserRoundPen />} fields={[{ key: "to", label: t("field.to"), kind: "person", required: true }]} onDone={onDone} />
      <EditTaskDialog task={task} onDone={onDone} />
      <ActionDialog
        task={task}
        action="cancel"
        title={t("action.cancel")}
        variant="destructive"
        triggerClassName="border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
        icon={<Ban />}
        fields={[{ key: "reason", label: t("field.reason"), kind: "text", required: true }]}
        onDone={onDone}
      />
      <Button size="sm" variant="ghost" className="text-muted-foreground" onClick={() => post(`/api/tasks/${task.ref}/confidential`, { confidential: !task.confidential }).then(onDone).catch(showError)}>
        {task.confidential ? <Eye /> : <EyeOff />}
        {task.confidential ? t("task.confidentialOff") : t("task.confidentialOn")}
      </Button>
    </div>
  )
}

function Section({ title, children, extra, count }: { title: string; children: ReactNode; extra?: ReactNode; count?: string }) {
  return (
    <section className="grid min-w-0 grid-cols-1 gap-3 rounded-xl border bg-card p-4 shadow-xs sm:p-5">
      <div className="flex min-h-7 items-center gap-2">
        <h2 className="text-sm font-semibold">{title}</h2>
        {count && <span className="text-xs tabular-nums text-muted-foreground">{count}</span>}
        <div className="ml-auto">{extra}</div>
      </div>
      {children}
    </section>
  )
}

function Trail({ task }: { task: Task }) {
  return (
    <ol className="grid">
      {task.stages.map((s, i) => {
        const done = task.state === "done" || s.idx < task.stage
        const cur = task.state !== "done" && s.idx === task.stage
        return (
          <li key={s.idx} className="relative flex gap-3 pb-5 last:pb-0">
            {i < task.stages.length - 1 && <span className={cn("absolute top-7 bottom-1 left-[11px] w-px", done ? "bg-success/50" : "bg-border")} />}
            <span
              className={cn(
                "z-10 flex size-6 shrink-0 items-center justify-center rounded-full border text-xs font-medium tabular-nums",
                done && "border-success bg-success text-white dark:text-black",
                cur && "border-primary bg-primary text-primary-foreground ring-4 ring-primary/15",
                !done && !cur && "bg-card text-muted-foreground",
              )}
            >
              {done ? <Check className="size-3.5" /> : s.idx + 1}
            </span>
            <div className="grid min-w-0 flex-1 gap-1 pt-0.5">
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                <span className={cn("font-medium", !done && !cur && "text-muted-foreground")}>{s.name || t("task.assignee")}</span>
                <Person name={s.assignee} kind={s.assignee_kind} suffix={cur ? task.claimed_as : undefined} className="text-muted-foreground" avatarClassName="size-4 text-[9px]" />
                {(s.spent_seconds > 0 || s.entered_at) && <span className="text-xs tabular-nums text-muted-foreground">{fmtDur(stageSeconds(s.spent_seconds, s.entered_at))}</span>}
                {s.sent_back > 0 && (
                  <span className="inline-flex items-center gap-1 text-xs font-medium text-destructive">
                    <Undo2 className="size-3" />
                    {t("task.sentBack", { n: s.sent_back })}
                  </span>
                )}
              </div>
              {s.result && <p className="text-sm whitespace-pre-wrap text-muted-foreground">{s.result}</p>}
            </div>
          </li>
        )
      })}
    </ol>
  )
}

function BriefLink({ b, indent = 0, self }: { b: TaskBrief; indent?: number; self?: boolean }) {
  return (
    <Link
      to={`/tasks/${b.ref}`}
      title={b.title}
      style={{ paddingLeft: `min(22%, ${indent * 1.25 + 0.5}rem)` }}
      className={cn("flex min-w-0 items-center gap-2 rounded-md py-1.5 pr-2 text-sm transition-colors hover:bg-accent/60", self && "bg-accent font-medium")}
    >
      <StateIcon state={b.state} className="size-3.5" />
      <span className="shrink-0 font-mono text-xs text-muted-foreground">{b.ref}</span>
      <span className="min-w-0 flex-1 truncate">{b.stage_name ? `${b.title} · ${b.stage_name}` : b.title}</span>
      {b.returned && <ReturnedBadge />}
      <span className="hidden max-w-24 truncate text-xs text-muted-foreground sm:inline">{b.assignee}</span>
    </Link>
  )
}

function Meta({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div className={cn("grid min-w-0 gap-1", className)}>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-sm">{children}</dd>
    </div>
  )
}

const kindTone: Record<string, string> = {
  sent_back: "bg-destructive/10 text-destructive",
  returned: "bg-destructive/10 text-destructive",
  closed: "bg-success/12 text-success",
  cancelled: "bg-muted text-muted-foreground",
  concluded: "bg-success/12 text-success",
  checked: "bg-success/12 text-success",
  passed: "bg-primary/10 text-primary",
  waiting: "bg-warning/12 text-warning",
  reopened: "bg-warning/12 text-warning",
}

export function TaskPage() {
  const { ref } = useParams()
  return <TaskContent key={ref} />
}

function TaskContent() {
  const { ref = "" } = useParams()
  const { members } = useSession()
  const [offset, setOffset] = useState(0)
  const { data: d, reload } = useLoad<TaskDetail>(`/api/tasks/${encodeURIComponent(ref)}?records_offset=${offset}`)
  if (!d) return <Loading rows={3} />
  const stageName = (i?: number) => (i === undefined ? "" : d.stages[i]?.name || String(i + 1))
  const toggle = (idx: number, checked: boolean) =>
    post(`/api/tasks/${d.ref}/check`, { index: idx, undo: !checked })
      .then(reload)
      .catch(showError)
  const self: TaskBrief = { id: d.id, ref: d.ref, title: d.title, stage_name: d.stage_name, assignee: d.assignee, state: d.state }
  const links: [string, TaskBrief[] | string[]][] = [
    [t("task.dependsOn"), d.depends_on],
    [t("task.dependents"), d.dependents],
    [t("task.from"), d.from_task ? [d.from_task] : []],
    [t("task.discovered"), d.discovered],
  ]
  const cur = d.stages[d.stage]
  const checked = d.criteria.filter((c) => c.checked).length
  const returnNote = d.returned_at ? d.return_note : undefined
  return (
    <div className="grid min-w-0 grid-cols-1 gap-6 [overflow-wrap:anywhere]">
      <header className="grid gap-4">
        <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
          <Link className="transition-colors hover:text-foreground" to={`/projects/${encodeURIComponent(d.project)}`}>
            {d.project}
          </Link>
          <ChevronRight className="size-3.5 opacity-50" />
          <span className="font-mono">{d.ref}</span>
        </div>
        <div className="flex flex-wrap items-start gap-x-3 gap-y-2">
          <h1 className="min-w-0 flex-1 basis-64 text-2xl leading-tight font-semibold tracking-tight">{d.title}</h1>
          <div className="flex items-center gap-2 pt-1">
            {d.confidential && (
              <Badge variant="outline" className="font-normal text-muted-foreground">
                <EyeOff />
                {t("task.confidential")}
              </Badge>
            )}
            {d.returned_at && <ReturnedBadge />}
            <StateBadge state={d.state} />
          </div>
        </div>
        {d.state === "waiting" && (
          <div className="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/8 px-3.5 py-2.5 text-sm">
            <Hourglass className="mt-0.5 size-4 shrink-0 text-warning" />
            <div className="grid min-w-0 flex-1 gap-0.5">
              <span className="font-medium">
                {d.waiting_on ? t("task.waitingOn", { who: d.waiting_on }) : t("task.waiting")}
                {d.waiting_for && <span className="font-normal">：{d.waiting_for}</span>}
              </span>
              <span className={cn("text-xs tabular-nums", d.chase_at && new Date(d.chase_at) < new Date() ? "font-medium text-destructive" : "text-muted-foreground")}>
                {t("task.chaseAt", { time: fmtTime(d.chase_at) })}
              </span>
            </div>
          </div>
        )}
        {returnNote && (
          <div className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/8 px-3.5 py-2.5 text-sm">
            <CornerUpLeft className="mt-0.5 size-4 shrink-0 text-destructive" />
            <div className="grid min-w-0 flex-1 gap-0.5">
              <span className="font-medium">
                {returnNote.actor} {t("kind.returned")} · {fmtTime(returnNote.at)}
              </span>
              <p className="whitespace-pre-wrap">{returnNote.content}</p>
            </div>
          </div>
        )}
        {d.result && !returnNote && (
          <div className="flex items-start gap-2.5 rounded-lg border border-success/30 bg-success/8 px-3.5 py-2.5 text-sm">
            <CheckCheck className="mt-0.5 size-4 shrink-0 text-success" />
            <p className="whitespace-pre-wrap">{d.result}</p>
          </div>
        )}
        <dl className="grid grid-cols-2 gap-x-6 gap-y-3 rounded-xl border bg-card px-4 py-3 shadow-xs sm:flex sm:flex-wrap sm:gap-x-10">
          <Meta label={t("task.assignee")}>
            <Person name={d.assignee} kind={cur?.assignee_kind} suffix={d.claimed_as} />
          </Meta>
          <Meta label={t("task.requester")}>
            <Person name={d.requester} />
          </Meta>
          {d.due_at && (
            <Meta label={t("task.due")}>
              <Due task={d} className="text-sm" />
              {d.state === "done" && <span className="tabular-nums">{fmtTime(d.due_at)}</span>}
            </Meta>
          )}
          {d.stages.length > 1 && (
            <Meta label={t("task.stages")}>
              <StageDots task={d} className="h-5" />
            </Meta>
          )}
          {d.progress !== undefined && (
            <Meta label={t("task.progress")}>
              <span className="flex h-5 items-center gap-2 text-xs tabular-nums">
                <Progress value={d.progress} className="h-1.5 w-24 bg-border" />
                {d.progress}%
              </span>
            </Meta>
          )}
          {d.children_total > 0 && (
            <Meta label={t("task.childrenLabel")}>
              <span className="tabular-nums">
                {d.children_done}/{d.children_total}
                {d.children_returned > 0 && <span className="ml-2 text-destructive">{t("task.childrenReturned", { n: d.children_returned })}</span>}
              </span>
            </Meta>
          )}
        </dl>
        <Actions task={d} onDone={reload} />
      </header>

      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="grid min-w-0 grid-cols-1 content-start gap-4">
          {d.description && (
            <Section title={t("task.description")}>
              <p className="text-sm whitespace-pre-wrap leading-relaxed">{d.description}</p>
            </Section>
          )}
          {d.stages.length > 1 && (
            <Section title={t("task.stages")}>
              <Trail task={d} />
            </Section>
          )}
          {d.criteria.length > 0 && (
            <Section title={t("task.criteria")} count={`${checked}/${d.criteria.length}`}>
              <ul className="grid gap-1">
                {d.criteria.map((c) => (
                  <li key={c.idx} className="flex items-start gap-2.5 rounded-md px-1 py-1.5 text-sm">
                    <Checkbox id={`ac-${c.idx}`} checked={c.checked} onCheckedChange={(v) => toggle(c.idx, v === true)} className="mt-0.5 data-[state=checked]:border-success data-[state=checked]:bg-success data-[state=checked]:text-white dark:data-[state=checked]:text-black" />
                    <label htmlFor={`ac-${c.idx}`} className={cn("flex-1 cursor-pointer", c.checked && "text-muted-foreground line-through")}>
                      {c.text}
                    </label>
                    {c.checked && (
                      <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                        {c.checked_by} {fmtTime(c.checked_at)}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            </Section>
          )}
          <Section
            title={t("task.tree")}
            extra={
              <div className="flex gap-1">
                <NewTaskDialog
                  project={d.project}
                  parent={d.ref}
                  onCreated={reload}
                  trigger={
                    <Button size="sm" variant="ghost" className="h-7 px-2 text-muted-foreground">
                      <GitBranch />
                      {t("task.addChild")}
                    </Button>
                  }
                />
                <NewTaskDialog
                  project={d.project}
                  from={d.ref}
                  onCreated={reload}
                  trigger={
                    <Button size="sm" variant="ghost" className="h-7 px-2 text-muted-foreground">
                      <Search />
                      {t("task.addFound")}
                    </Button>
                  }
                />
              </div>
            }
          >
            <div className="-mx-2 grid min-w-0 grid-cols-1">
              {d.ancestors.map((a, i) => (
                <BriefLink key={a.id} b={a} indent={i} />
              ))}
              <BriefLink b={self} indent={d.ancestors.length} self />
              {d.children.map((c) => (
                <BriefLink key={c.id} b={c} indent={d.ancestors.length + (c.depth ?? 1)} />
              ))}
            </div>
          </Section>
          {links.map(([title, xs]) =>
            xs.length === 0 ? null : (
              <Section key={title} title={title}>
                <div className="-mx-2 grid min-w-0 grid-cols-1">
                  {xs.map((x) =>
                    typeof x === "string" ? (
                      <Link key={x} to={`/tasks/${x}`} className="rounded-md px-2 py-1.5 font-mono text-sm transition-colors hover:bg-accent/60">
                        {x}
                      </Link>
                    ) : (
                      <BriefLink key={x.id} b={x} />
                    ),
                  )}
                </div>
              </Section>
            ),
          )}
        </div>
        <Section title={t("task.history")} count={String(d.record_count ?? 0)}>
          <Days rows={d.records}>{(r) => (
              <li key={r.id} className="relative flex gap-3 pb-4 text-sm last:pb-0">
                <Avatar name={r.actor} kind={members.find((m) => m.name === r.actor)?.kind} className="z-10 size-6 text-[11px] ring-4 ring-card" />
                <div className="grid min-w-0 flex-1 gap-1">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                    <span className="text-sm font-medium text-foreground">
                      {r.actor}
                      {r.subagent && <span className="font-normal text-muted-foreground">/{r.subagent}</span>}
                    </span>
                    <span className={cn("rounded px-1.5 py-px font-medium", kindTone[r.kind] ?? "bg-muted text-muted-foreground")}>{tk(`kind.${r.kind}`) ?? r.kind}</span>
                    {r.from_stage !== undefined && r.to_stage !== undefined && (
                      <span>
                        {stageName(r.from_stage)} → {stageName(r.to_stage)}
                      </span>
                    )}
                    <span className="ml-auto tabular-nums">{fmtTime(r.at)}</span>
                  </div>
                  {r.content && <p className="break-words whitespace-pre-wrap">{r.content}</p>}
                </div>
              </li>
            )}</Days>
          <Pager offset={offset} total={d.record_count ?? 0} change={setOffset} />
        </Section>
      </div>
    </div>
  )
}
