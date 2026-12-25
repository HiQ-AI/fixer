import { useState } from "react"
import { Link, useParams } from "react-router"
import { ChevronRight, Hourglass, Plus, Trash2, Undo2 } from "lucide-react"
import { toast } from "sonner"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Progress } from "@/components/ui/progress"
import { Switch } from "@/components/ui/switch"
import { NewTaskDialog } from "@/components/new-task-dialog"
import { Due, StageDots } from "@/components/task-card"
import { Person } from "@/components/member"
import { Loading, PageTitle } from "@/components/page"
import { StateIcon } from "@/components/state-badge"
import { t } from "@/i18n"
import { api, post, showError, useLoad } from "@/lib/api"
import { pct } from "@/lib/format"
import type { Board, Project, Task, Template } from "@/lib/types"
import { cn } from "@/lib/utils"

function BoardCard({ task }: { task: Task }) {
  const cur = task.stages[task.stage]
  return (
    <Link to={`/tasks/${task.ref}`} className="grid min-w-0 grid-cols-1 gap-2 rounded-lg border bg-card p-3 text-sm shadow-xs transition-[border-color,box-shadow] hover:border-primary/40 hover:shadow-sm">
      <div className="flex items-start gap-2">
        <StateIcon state={task.state} className="mt-0.5 size-3.5" />
        <span className={cn("min-w-0 flex-1 [overflow-wrap:anywhere] leading-snug font-medium", task.state === "done" && "font-normal text-muted-foreground")}>{task.title}</span>
      </div>
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground">
        <span className="font-mono">{task.ref}</span>
        <Person name={task.assignee} kind={cur?.assignee_kind} avatarClassName="size-4 text-[9px]" />
        {task.state === "waiting" && (
          <span className="inline-flex min-w-0 items-center gap-1 text-warning">
            <Hourglass className="size-3 shrink-0" />
            <span className="truncate">{task.waiting_on ?? t("task.waiting")}</span>
          </span>
        )}
        <Due task={task} />
        {cur && cur.sent_back > 0 && task.state !== "done" && (
          <span className="inline-flex items-center gap-1 font-medium text-destructive">
            <Undo2 className="size-3" />
            {t("task.sentBack", { n: cur.sent_back })}
          </span>
        )}
      </div>
      {task.stages.length > 1 && task.state !== "done" && <StageDots task={task} />}
    </Link>
  )
}

function Column({ title, tasks, done }: { title: string; tasks: Task[]; done?: boolean }) {
  return (
    <div className={cn("flex min-w-0 grow basis-72 shrink-0 snap-start flex-col gap-2 rounded-xl p-2", done ? "bg-muted/30" : "bg-muted/70")}>
      <div className="flex h-7 items-center gap-2 px-1.5 text-sm font-semibold">
        <span className={cn("size-2 rounded-full", done ? "bg-success" : tasks.length ? "bg-primary" : "bg-muted-foreground/40")} />
        {title}
        <span className="ml-auto text-xs font-medium tabular-nums text-muted-foreground">{tasks.length}</span>
      </div>
      {tasks.length === 0 && <div className="h-16 rounded-lg border border-dashed border-muted-foreground/20" />}
      {tasks.map((x) => (
        <BoardCard key={x.id} task={x} />
      ))}
    </div>
  )
}

function Templates({ category }: { category: string }) {
  const { data, reload } = useLoad<Template[]>(`/api/templates?category=${encodeURIComponent(category)}`)
  const [open, setOpen] = useState(false)
  const [name, setName] = useState("")
  const [stages, setStages] = useState("")
  const [scoped, setScoped] = useState(true)
  const submit = () =>
    post<Template>("/api/templates", { name, category: scoped ? category : "", stages: stages.split(/\s+/).filter(Boolean) })
      .then((tpl) => {
        toast.success(tpl.name)
        setOpen(false)
        setName("")
        setStages("")
        reload()
      })
      .catch(showError)
  const remove = (id: number) => api("DELETE", `/api/templates/${id}`).then(reload).catch(showError)
  return (
    <section className="grid gap-2">
      <div className="flex items-center justify-between">
        <h2 className="font-semibold">{t("board.templates")}</h2>
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger asChild>
            <Button size="sm" variant="outline">
              <Plus />
              {t("board.newTemplate")}
            </Button>
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("board.newTemplate")}</DialogTitle>
            </DialogHeader>
            <div className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="tpl-name">{t("template.name")}</Label>
                <Input id="tpl-name" value={name} onChange={(e) => setName(e.target.value)} />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="tpl-stages">{t("template.stages")}</Label>
                <Input id="tpl-stages" value={stages} onChange={(e) => setStages(e.target.value)} />
              </div>
              {category && (
                <div className="flex items-center gap-2">
                  <Switch id="tpl-scope" checked={scoped} onCheckedChange={setScoped} />
                  <Label htmlFor="tpl-scope">{scoped ? category : t("template.global")}</Label>
                </div>
              )}
            </div>
            <DialogFooter>
              <Button onClick={submit} disabled={!name.trim() || !stages.trim()}>
                {t("common.create")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>
      <div className="grid gap-2 sm:grid-cols-2">
        {data?.map((tpl) => (
          <div key={tpl.id} className="group flex items-start gap-3 rounded-lg border bg-card p-3 text-sm shadow-xs">
            <div className="grid min-w-0 flex-1 gap-1.5">
              <div className="flex items-center gap-2">
                <span className="font-medium">{tpl.name}</span>
                <Badge variant="secondary" className="font-normal text-muted-foreground">{tpl.category || t("template.global")}</Badge>
              </div>
              <ol className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                {tpl.stages.map((st, i) => (
                  <li key={i} className="inline-flex items-center gap-1">
                    {i > 0 && <ChevronRight className="size-3 opacity-50" />}
                    <span className="rounded bg-muted px-1.5 py-0.5">{st}</span>
                  </li>
                ))}
              </ol>
            </div>
            <Button variant="ghost" size="icon" className="size-7 text-muted-foreground hover:text-destructive" aria-label={t("common.delete")} onClick={() => remove(tpl.id)}>
              <Trash2 className="size-3.5" />
            </Button>
          </div>
        ))}
      </div>
    </section>
  )
}

export function ProjectPage() {
  const { name = "" } = useParams()
  const { data } = useLoad<{ projects: Project[] }>("/api/projects")
  const [version, refresh] = useState(0)
  const [state, setState] = useState<"active" | "done" | "cancelled">("active")
  const [search, setSearch] = useState("")
  const p = data?.projects.find(item => item.name === name || String(item.id) === name)
  const { data: board } = useLoad<Board>(p ? `/api/projects/${encodeURIComponent(p.name)}?v=${version}` : null)
  if (!data) return <Loading />
  if (!p) return <PageTitle>{t("list.empty")}</PageTitle>
  const q = search.trim().toLowerCase()
  const allTasks = (board?.tasks ?? []).filter(x => {
    if (state === "active" && (x.state === "done" || x.state === "cancelled")) return false
    if (state === "done" && x.state !== "done") return false
    if (state === "cancelled" && x.state !== "cancelled") return false
    if (!q) return true
    return x.ref.toLowerCase().includes(q) || x.title.toLowerCase().includes(q) || (x.description ?? "").toLowerCase().includes(q)
  })
  const cols = state === "active"
    ? [...new Set([...(board?.columns ?? []), ...allTasks.map(x => x.stage_name)])].filter(c => c !== undefined)
    : []
  return (
    <div className="grid min-w-0 grid-cols-1 gap-8">
      <header className="grid gap-3">
        <div className="flex flex-wrap items-start gap-x-3 gap-y-2">
          <div className="grid min-w-0 flex-1 gap-1.5">
            <div className="flex flex-wrap items-center gap-2">
              <PageTitle>{p.name}</PageTitle>
              {p.category && <Badge variant="secondary" className="font-normal">{p.category}</Badge>}
            </div>
            {p.goal && <p className="text-sm text-muted-foreground">{p.goal}</p>}
          </div>
          <NewTaskDialog
            project={p.name}
            onCreated={() => refresh(v => v + 1)}
            trigger={
              <Button size="sm">
                <Plus />
                {t("nav.new")}
              </Button>
            }
          />
        </div>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-muted-foreground">
          <Person name={p.owner} />
          <span className="flex items-center gap-2">
            <Progress value={pct(p.done, p.total)} className="h-1.5 w-32 bg-border sm:w-48" />
            <span className="text-xs tabular-nums">
              {p.done}/{p.total}
            </span>
          </span>
        </div>
      </header>
      <div className="grid min-w-0 grid-cols-1 gap-4">
        <div className="flex flex-wrap items-center gap-2">
          {(["active", "done", "cancelled"] as const).map(s => (
            <Button key={s} size="sm" variant={state === s ? "default" : "outline"} onClick={() => setState(s)}>
              {s === "active" ? t("overview.active") : s === "done" ? t("board.done") : t("board.cancelled")}
            </Button>
          ))}
          <Input type="search" className="min-w-44 flex-1 max-w-sm" placeholder={t("list.search")} value={search} onChange={e => setSearch(e.target.value)} />
        </div>
        {!board ? <Loading /> : (
          <div className="flex min-w-0 snap-x items-start gap-3 overflow-x-auto pb-2">
            {state === "done" ? <Column title={t("board.done")} tasks={allTasks} done /> :
             state === "cancelled" ? <Column title={t("board.cancelled")} tasks={allTasks} done /> :
             cols.map(c => <Column key={c} title={c || t("board.single")} tasks={allTasks.filter(x => x.stage_name === c)} />)}
            {allTasks.length === 0 && state === "active" && cols.length === 0 && <p className="py-4 text-muted-foreground">{t("list.empty")}</p>}
          </div>
        )}
      </div>
      <Templates category={p.category} />
    </div>
  )
}
