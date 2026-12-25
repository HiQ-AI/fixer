import { useEffect, useState, type ReactNode } from "react"
import { useNavigate } from "react-router"
import { Loader2, Plus, X } from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import { PersonInput } from "@/components/person-input"
import { t } from "@/i18n"
import { get, post, showError } from "@/lib/api"
import { useSession } from "@/lib/session"
import type { Project, Task, Template } from "@/lib/types"

type Mode = "single" | "stages" | "template"
type Row = { name: string; who: string }

export function NewTaskDialog(props: { project?: string; parent?: string; from?: string; trigger: ReactNode; onCreated?: (t: Task) => void }) {
  const { me, members } = useSession()
  const defaultAssignee = () => {
    if (me.kind !== "human") return me.name
    const owned = members.find((m) => !m.disabled && m.kind === "agent" && m.owner_id === me.id)
    if (owned) return owned.name
    return members.find((m) => !m.disabled && m.kind === "agent")?.name ?? ""
  }
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [projects, setProjects] = useState<Project[]>([])
  const [templates, setTemplates] = useState<Template[]>([])
  const [project, setProject] = useState(props.project ?? "")
  const [title, setTitle] = useState("")
  const [description, setDescription] = useState("")
  const [mode, setMode] = useState<Mode>("single")
  const [to, setTo] = useState(defaultAssignee)
  const [rows, setRows] = useState<Row[]>([{ name: "", who: "" }])
  const [template, setTemplate] = useState("")
  const [ac, setAc] = useState<string[]>([])
  const [due, setDue] = useState("")
  const [confidential, setConfidential] = useState(false)
  const [parent, setParent] = useState(props.parent ?? "")
  const [from, setFrom] = useState(props.from ?? "")
  const [after, setAfter] = useState("")
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (open) get<{ projects: Project[] }>("/api/projects").then((r) => setProjects(r.projects)).catch(showError)
  }, [open])

  const category = projects.find((p) => p.name === project)?.category ?? ""
  useEffect(() => {
    if (!open || !project) return
    get<Template[]>(`/api/templates?category=${encodeURIComponent(category)}`).then(setTemplates).catch(showError)
  }, [open, project, category])

  const pickTemplate = (name: string) => {
    setTemplate(name)
    const tpl = templates.find((x) => x.name === name)
    setRows(tpl ? tpl.stages.map((s) => ({ name: s, who: "" })) : [])
  }

  const switchMode = (m: Mode) => {
    setMode(m)
    if (m === "stages") setRows([{ name: "", who: "" }])
    if (m === "template") pickTemplate(template)
  }

  const submit = async () => {
    setBusy(true)
    try {
      const body: Record<string, unknown> = {
        project,
        title,
        description,
        due,
        parent,
        from,
        ac: ac.filter((x) => x.trim()),
        after: after.split(/\s+/).filter(Boolean),
        confidential,
      }
      if (mode === "single") body.to = to
      if (mode === "stages") body.stages = rows
      if (mode === "template") {
        body.template = template
        body.who = Object.fromEntries(rows.filter((r) => r.who).map((r) => [r.name, r.who]))
      }
      const task = await post<Task>("/api/tasks", body)
      toast.success(t("new.created", { ref: task.ref }))
      setOpen(false)
      setTitle("")
      setDescription("")
      setAc([])
      setConfidential(false)
      if (props.onCreated) props.onCreated(task)
      else navigate(`/tasks/${task.ref}`)
    } catch (e) {
      showError(e)
    } finally {
      setBusy(false)
    }
  }

  const setRow = (i: number, patch: Partial<Row>) => setRows(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>{props.trigger}</DialogTrigger>
      <DialogContent className="gap-5 sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("new.title")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>{t("new.project")}</Label>
            <Select value={project} onValueChange={setProject}>
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {projects.map((p) => (
                  <SelectItem key={p.id} value={p.name}>
                    {p.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="nt-title">{t("new.name")}</Label>
            <Input id="nt-title" className="h-10 text-base" value={title} onChange={(e) => setTitle(e.target.value)} autoFocus />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="nt-desc">{t("new.description")}</Label>
            <Textarea id="nt-desc" rows={3} value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>
          <div className="grid gap-3 rounded-lg border bg-muted/30 p-3">
          <Tabs value={mode} onValueChange={(v) => switchMode(v as Mode)}>
            <TabsList className="w-full">
              <TabsTrigger value="single">{t("new.mode.single")}</TabsTrigger>
              <TabsTrigger value="stages">{t("new.mode.stages")}</TabsTrigger>
              <TabsTrigger value="template">{t("new.mode.template")}</TabsTrigger>
            </TabsList>
          </Tabs>
          {mode === "single" && (
            <div className="grid gap-2 [&_input]:bg-background">
              <Label>{t("new.assignee")}</Label>
              <PersonInput value={to} onChange={setTo} />
            </div>
          )}
          {mode === "template" && (
            <Select value={template} onValueChange={pickTemplate}>
              <SelectTrigger className="w-full bg-background">
                <SelectValue placeholder={t("new.template")} />
              </SelectTrigger>
              <SelectContent>
                {templates.map((x) => (
                  <SelectItem key={x.id} value={x.name}>
                    {x.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          {mode !== "single" && (
            <ol className="grid gap-2">
              {rows.map((r, i) => (
                <li key={i} className="flex items-center gap-2">
                  <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-background text-[11px] font-medium tabular-nums text-muted-foreground ring-1 ring-border">{i + 1}</span>
                  <Input className="min-w-0 flex-1 bg-background" placeholder={t("new.stageName")} value={r.name} readOnly={mode === "template"} onChange={(e) => setRow(i, { name: e.target.value })} />
                  <div className="min-w-0 flex-1 [&_input]:bg-background">
                    <PersonInput value={r.who} placeholder={t("new.assignee")} onChange={(v) => setRow(i, { who: v })} />
                  </div>
                  {mode === "stages" && (
                    <Button variant="ghost" size="icon" className="size-8 text-muted-foreground" aria-label={t("common.delete")} onClick={() => setRows(rows.filter((_, j) => j !== i))} disabled={rows.length === 1}>
                      <X />
                    </Button>
                  )}
                </li>
              ))}
              {mode === "stages" && (
                <Button variant="ghost" size="sm" className="justify-self-start text-muted-foreground" onClick={() => setRows([...rows, { name: "", who: "" }])}>
                  <Plus />
                  {t("new.addStage")}
                </Button>
              )}
            </ol>
          )}
          </div>
          <div className="grid gap-2">
            <Label>{t("new.ac")}</Label>
            {ac.map((c, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input value={c} onChange={(e) => setAc(ac.map((x, j) => (j === i ? e.target.value : x)))} autoFocus={i === ac.length - 1 && !c} />
                <Button variant="ghost" size="icon" className="size-8 text-muted-foreground" aria-label={t("common.delete")} onClick={() => setAc(ac.filter((_, j) => j !== i))}>
                  <X />
                </Button>
              </div>
            ))}
            <Button variant="ghost" size="sm" className="-ml-2 justify-self-start text-muted-foreground" onClick={() => setAc([...ac, ""])}>
              <Plus />
              {t("new.addAc")}
            </Button>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="nt-due">{t("new.due")}</Label>
              <Input id="nt-due" type="date" value={due} onChange={(e) => setDue(e.target.value)} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="nt-parent">{t("new.parent")}</Label>
              <Input id="nt-parent" value={parent} placeholder={t("common.optional")} onChange={(e) => setParent(e.target.value)} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="nt-from">{t("new.from")}</Label>
              <Input id="nt-from" value={from} placeholder={t("common.optional")} onChange={(e) => setFrom(e.target.value)} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="nt-after">{t("new.after")}</Label>
              <Input id="nt-after" value={after} placeholder={t("common.optional")} onChange={(e) => setAfter(e.target.value)} />
            </div>
          </div>
          <label className="flex w-fit cursor-pointer items-center gap-2 text-sm">
            <Checkbox checked={confidential} onCheckedChange={(v) => setConfidential(v === true)} />
            {t("new.confidential")}
          </label>
        </div>
        <DialogFooter>
          <Button onClick={submit} disabled={busy || !project || !title.trim()}>
            {busy && <Loader2 className="animate-spin" />}
            {t("common.create")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
