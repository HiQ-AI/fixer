import { Pager } from "@/components/task-page"
import { useEffect, useMemo, useState, type ReactNode } from "react"
import { createColumnHelper, flexRender, getCoreRowModel, useReactTable } from "@tanstack/react-table"
import { Bot, Building2, ChevronDown, ChevronRight, Copy, KeyRound, Loader2, MoreHorizontal, Pencil, Plus, RefreshCw, Trash2, User } from "lucide-react"
import { Navigate } from "react-router"
import { toast } from "sonner"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { PersonInput } from "@/components/person-input"
import { Avatar } from "@/components/member"
import { cn } from "@/lib/utils"
import { t } from "@/i18n"
import { api, get, post, showError, useLoad } from "@/lib/api"
import { fmtTime } from "@/lib/format"
import { useSession } from "@/lib/session"
import type { ConfigView, Member, Token } from "@/lib/types"

export function TokenReveal({ token, onClose }: { token: string; onClose: () => void }) {
  const cmd = t("admin.tokenLogin", { server: location.origin, token })
  const copy = (s: string) => navigator.clipboard.writeText(s).then(() => toast.success(t("common.copied")), showError)
  return (
    <Dialog open={!!token} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <KeyRound className="size-4 text-warning" />
            {t("admin.tokenOnce")}
          </DialogTitle>
        </DialogHeader>
        <div className="grid gap-3">
          <div className="flex gap-2">
            <Input readOnly value={token} className="font-mono text-xs" onFocus={(e) => e.currentTarget.select()} />
            <Button variant="outline" size="icon" aria-label={t("common.copy")} onClick={() => copy(token)}>
              <Copy />
            </Button>
          </div>
          <div className="flex gap-2">
            <code className="flex min-w-0 flex-1 items-center overflow-x-auto rounded-md bg-muted px-3 py-2 font-mono text-xs whitespace-nowrap">{cmd}</code>
            <Button variant="outline" size="icon" aria-label={t("common.copy")} onClick={() => copy(cmd)}>
              <Copy />
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

export function Tokens({ path, onToken }: { path: string; onToken: (t: string) => void }) {
  const [tokens, setTokens] = useState<Token[]>([])
  const [label, setLabel] = useState("")
  const load = () => get<Token[]>(path).then(setTokens).catch(showError)
  useEffect(() => {
    load()
  }, [path])
  const create = () =>
    post<{ token: string }>(path, { label })
      .then((r) => {
        setLabel("")
        onToken(r.token)
        load()
      })
      .catch(showError)
  const revoke = (id: number) => api("DELETE", `/api/tokens/${id}`).then(load).catch(showError)
  return (
    <div className="grid gap-3">
      {tokens.length > 0 && (
        <div className="divide-y rounded-lg border">
          {tokens.map((tk) => (
            <div key={tk.id} className="flex items-center gap-3 px-3 py-2 text-sm">
              <KeyRound className="size-4 shrink-0 text-muted-foreground" />
              <div className="grid min-w-0 flex-1">
                <span className="truncate font-medium">{tk.label || `#${tk.id}`}</span>
                <span className="text-xs tabular-nums text-muted-foreground">
                  {t("admin.lastUsed")} {tk.last_used_at ? fmtTime(tk.last_used_at) : t("common.none")}
                </span>
              </div>
              <Button variant="ghost" size="icon" className="size-8 text-muted-foreground hover:text-destructive" onClick={() => revoke(tk.id)} title={t("admin.revoke")} aria-label={t("admin.revoke")}>
                <Trash2 className="size-3.5" />
              </Button>
            </div>
          ))}
        </div>
      )}
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          create()
        }}
      >
        <Input aria-label={t("admin.tokenLabel")} placeholder={t("admin.tokenLabel")} value={label} onChange={(e) => setLabel(e.target.value)} />
        <Button type="submit" variant="outline">
          <Plus />
          {t("admin.newToken")}
        </Button>
      </form>
    </div>
  )
}

function AddMember({ kind, onDone, onToken }: { kind: Member["kind"]; onDone: () => void; onToken: (t: string) => void }) {
  const [open, setOpen] = useState(false)
  const [name, setName] = useState("")
  const [owner, setOwner] = useState("")
  const submit = () =>
    post<{ member: Member; token: string }>("/api/admin/members", { kind, name: name.trim(), owner: kind === "agent" ? owner : "" })
      .then((r) => {
        setOpen(false)
        setName("")
        setOwner("")
        onDone()
        if (r.token) onToken(r.token)
      })
      .catch(showError)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant={kind === "agent" ? "default" : "outline"}>
          {kind === "agent" ? <Bot /> : <User />}
          {kind === "service" ? t("admin.addService") : kind === "agent" ? t("admin.addAgent") : t("admin.addHuman")}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{kind === "service" ? t("admin.addService") : kind === "agent" ? t("admin.addAgent") : t("admin.addHuman")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label htmlFor="am-name">{t("admin.name")}</Label>
            <Input id="am-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          {kind === "agent" && (
            <div className="grid gap-2">
              <Label htmlFor="am-owner">{t("admin.owner")}</Label>
              <PersonInput id="am-owner" kind="human" value={owner} onChange={setOwner} />
            </div>
          )}
        </div>
        <DialogFooter>
          <Button onClick={submit} disabled={!name.trim()}>
            {t("common.create")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

type OrgDept = { id: number; name: string }
type OrgUser = { userid: string; name: string }
type OrgLevel = { departments: OrgDept[]; users: OrgUser[] }

function SyncDingTalk({ onDone }: { onDone: () => void }) {
  const { members } = useSession()
  const [open, setOpen] = useState(false)
  const [levels, setLevels] = useState<Record<number, OrgLevel>>({})
  const [expanded, setExpanded] = useState<Set<number>>(new Set([1]))
  const [depts, setDepts] = useState<Set<number>>(new Set())
  const [users, setUsers] = useState<Set<string>>(new Set())
  const [busy, setBusy] = useState(false)
  const imported = useMemo(() => new Set(members.map((m) => m.dingtalk_userid).filter(Boolean)), [members])
  const load = (id: number) => {
    if (levels[id]) return
    get<OrgLevel>(`/api/admin/sync/dingtalk?dept=${id}`)
      .then((l) => setLevels((v) => ({ ...v, [id]: l })))
      .catch(showError)
  }
  useEffect(() => {
    if (open) load(1)
  }, [open])
  const toggle = <T,>(set: Set<T>, v: T, apply: (s: Set<T>) => void) => {
    const next = new Set(set)
    if (next.has(v)) next.delete(v)
    else next.add(v)
    apply(next)
  }
  const expand = (id: number) => {
    toggle(expanded, id, setExpanded)
    load(id)
  }
  const submit = async () => {
    setBusy(true)
    try {
      const r = await post<{ seen: number; created: number; updated: number }>("/api/admin/sync/dingtalk", { departments: [...depts], users: [...users] })
      toast.success(t("admin.synced", { seen: r.seen, created: r.created, updated: r.updated }))
      setOpen(false)
      setDepts(new Set())
      setUsers(new Set())
      onDone()
    } catch (err) {
      showError(err)
    } finally {
      setBusy(false)
    }
  }
  const level = (id: number, depth: number, inherited: boolean): ReactNode => {
    const l = levels[id]
    if (!l) return <Loader2 className="size-4 animate-spin text-muted-foreground" style={{ marginLeft: depth * 20 }} />
    return (
      <>
        {l.departments.map((d) => {
          const checked = inherited || depts.has(d.id)
          return (
            <div key={`d${d.id}`} className="grid gap-1">
              <div className="flex items-center gap-2 text-sm" style={{ paddingLeft: depth * 20 }}>
                <Button variant="ghost" size="icon" className="size-6" onClick={() => expand(d.id)}>
                  {expanded.has(d.id) ? <ChevronDown /> : <ChevronRight />}
                </Button>
                <Checkbox checked={checked} disabled={inherited} onCheckedChange={() => toggle(depts, d.id, setDepts)} />
                <Building2 className="size-4 text-muted-foreground" />
                <span>{d.name}</span>
              </div>
              {expanded.has(d.id) && level(d.id, depth + 1, checked)}
            </div>
          )
        })}
        {l.users.map((u) => (
          <label key={`u${id}-${u.userid}`} className="flex items-center gap-2 text-sm" style={{ paddingLeft: depth * 20 + 32 }}>
            <Checkbox checked={inherited || users.has(u.userid)} disabled={inherited} onCheckedChange={() => toggle(users, u.userid, setUsers)} />
            <User className="size-4 text-muted-foreground" />
            <span>{u.name}</span>
            {imported.has(u.userid) && <Badge variant="secondary">{t("admin.imported")}</Badge>}
          </label>
        ))}
      </>
    )
  }
  const count = depts.size + users.size
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          <RefreshCw />
          {t("admin.syncDingTalk")}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("admin.syncPick")}</DialogTitle>
        </DialogHeader>
        <div className="grid max-h-[60vh] gap-1 overflow-y-auto">{level(1, 0, false)}</div>
        <DialogFooter>
          <Button onClick={() => void submit()} disabled={!count || busy}>
            {t("admin.syncImport", { n: count })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

type MemberDialog = { kind: "tokens" | "rename" | "agent" | "delete"; member: Member }

function MemberDialogs({ dialog, onClose, onToken }: { dialog?: MemberDialog; onClose: () => void; onToken: (t: string) => void }) {
  const { reloadMembers } = useSession()
  const [value, setValue] = useState("")
  useEffect(() => setValue(dialog?.kind === "rename" ? dialog.member.name : ""), [dialog])
  if (!dialog) return null
  const m = dialog.member
  const done = () => {
    reloadMembers()
    onClose()
  }
  const run = (p: Promise<unknown>) => p.then(done).catch(showError)
  const forms = {
    rename: {
      title: `${t("admin.rename")} · ${m.name}`,
      body: <Input aria-label={t("admin.newName")} value={value} onChange={(e) => setValue(e.target.value)} autoFocus />,
      submit: () => run(api("PATCH", `/api/admin/members/${m.id}`, { name: value.trim() })),
      disabled: !value.trim() || value.trim() === m.name,
      label: t("common.save"),
    },
    agent: {
      title: `${t("admin.toAgent")} · ${m.name}`,
      body: (
        <div className="grid gap-2">
          <Label htmlFor="kind-owner">{t("admin.owner")}</Label>
          <PersonInput id="kind-owner" kind="human" value={value} onChange={setValue} />
        </div>
      ),
      submit: () => run(api("PATCH", `/api/admin/members/${m.id}`, { kind: "agent", owner: value.trim() })),
      disabled: !value.trim(),
      label: t("common.confirm"),
    },
    delete: {
      title: t("admin.deleteMember"),
      body: <p className="text-sm">{t("admin.deleteConfirm", { name: m.name })}</p>,
      submit: () => run(api("DELETE", `/api/admin/members/${m.id}`)),
      disabled: false,
      label: t("common.delete"),
    },
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        {dialog.kind === "tokens" ? (
          <>
            <DialogHeader>
              <DialogTitle>{`${t("admin.tokens")} · ${m.name}`}</DialogTitle>
            </DialogHeader>
            <Tokens path={`/api/admin/members/${m.id}/tokens`} onToken={onToken} />
          </>
        ) : (
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault()
              void forms[dialog.kind as keyof typeof forms].submit()
            }}
          >
            <DialogHeader>
              <DialogTitle>{forms[dialog.kind as keyof typeof forms].title}</DialogTitle>
            </DialogHeader>
            {forms[dialog.kind as keyof typeof forms].body}
            <DialogFooter>
              <Button type="submit" variant={dialog.kind === "delete" ? "destructive" : "default"} disabled={forms[dialog.kind as keyof typeof forms].disabled}>
                {forms[dialog.kind as keyof typeof forms].label}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

const col = createColumnHelper<Member>()

function Members({ onToken }: { onToken: (t: string) => void }) {
  const { me, members, reloadMembers } = useSession()
  const [dialog, setDialog] = useState<MemberDialog>()
  const patch = (m: Member, body: Record<string, unknown>) => api("PATCH", `/api/admin/members/${m.id}`, body).then(reloadMembers).catch(showError)
  const columns = useMemo(
    () => [
      col.accessor("name", {
        header: t("admin.name"),
        cell: (c) => (
          <span className="inline-flex items-center gap-2.5 whitespace-nowrap">
            <Avatar name={c.getValue()} kind={c.row.original.kind} className="size-7 text-xs" />
            <span className="grid">
              <span className="font-medium">{c.getValue()}</span>
              {c.row.original.kind === "service" && <span className="text-xs text-muted-foreground">{t("member.service")}</span>}
              {c.row.original.kind === "agent" && (
                <span className="text-xs text-muted-foreground">{[t("member.agent"), c.row.original.owner].filter(Boolean).join(" · ")}</span>
              )}
            </span>
          </span>
        ),
      }),
      col.accessor("is_admin", {
        header: t("admin.isAdmin"),
        cell: (c) =>
          c.row.original.kind === "human" && <Switch checked={c.getValue()} disabled={c.row.original.id === me.id} onCheckedChange={(v) => patch(c.row.original, { is_admin: v })} />,
      }),
      col.accessor("disabled", {
        header: t("admin.disabled"),
        cell: (c) => <Switch checked={c.getValue()} disabled={c.row.original.id === me.id} onCheckedChange={(v) => patch(c.row.original, { disabled: v })} />,
      }),
      col.display({
        id: "actions",
        header: "",
        cell: (c) => {
          const m = c.row.original
          const bound = m.kind === "human" && (!!m.dingtalk_userid || !!m.oidc_bound)
          const open = (kind: MemberDialog["kind"]) => setDialog({ kind, member: m })
          return (
            <span className="flex items-center justify-end gap-1">
              <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => open("tokens")}>
                <KeyRound />
                {t("admin.tokens")}
              </Button>
              <DropdownMenu modal={false}>
                <DropdownMenuTrigger asChild>
                  <Button variant="ghost" size="icon" className="size-8 text-muted-foreground" title={t("admin.more")} aria-label={t("admin.more")}>
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {!bound && !m.disabled && (
                    <DropdownMenuItem onClick={() => open("rename")}>
                      <Pencil />
                      {t("admin.rename")}
                    </DropdownMenuItem>
                  )}
                  {m.id !== me.id && m.kind !== "agent" && (
                    <DropdownMenuItem onClick={() => open("agent")}>
                      <Bot />
                      {t("admin.toAgent")}
                    </DropdownMenuItem>
                  )}
                  {m.id !== me.id && m.kind !== "service" && !bound && (
                    <DropdownMenuItem onClick={() => patch(m, { kind: "service" })}>
                      {t("admin.toService")}
                    </DropdownMenuItem>
                  )}
                  {m.kind !== "human" && (
                    <DropdownMenuItem onClick={() => patch(m, { kind: "human" })}>
                      <User />
                      {t("admin.toHuman")}
                    </DropdownMenuItem>
                  )}
                  {m.deletable && (
                    <DropdownMenuItem variant="destructive" onClick={() => open("delete")}>
                      <Trash2 />
                      {t("admin.deleteMember")}
                    </DropdownMenuItem>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            </span>
          )
        },
      }),
    ],
    [me.id],
  )
  const [search, setSearch] = useState("")
  const [offset, setOffset] = useState(0)
  const filtered = useMemo(() => members.filter((m) => m.name.toLowerCase().includes(search.toLowerCase())), [members, search])
  const table = useReactTable({ data: filtered, columns, getCoreRowModel: getCoreRowModel(), autoResetPageIndex: false })
  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <AddMember kind="agent" onDone={reloadMembers} onToken={onToken} />
        <AddMember kind="service" onDone={reloadMembers} onToken={onToken} />
        <AddMember kind="human" onDone={reloadMembers} onToken={onToken} />
        <SyncDingTalk onDone={reloadMembers} />
        <span className="ml-auto text-sm tabular-nums text-muted-foreground">{t("admin.count", { n: members.length })}</span>
      </div>
      <div className="overflow-hidden rounded-xl border bg-card shadow-xs">
        <Input type="search" placeholder={t("list.filter")} value={search} onChange={e => { setSearch(e.target.value); setOffset(0) }} />
        <Table>
          <TableHeader className="bg-muted/40">
            {table.getHeaderGroups().map((hg) => (
              <TableRow key={hg.id} className="hover:bg-transparent">
                {hg.headers.map((h) => (
                  <TableHead key={h.id} className={cn("h-9 px-4 text-xs", h.column.id !== "name" && h.column.id !== "actions" && "w-20 text-center sm:w-24")}>
                    {flexRender(h.column.columnDef.header, h.getContext())}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {table.getRowModel().rows.slice(offset, offset + 20).map((r) => (
              <TableRow key={r.id} className={cn(r.original.disabled && "opacity-55")}>
                {r.getVisibleCells().map((c) => (
                  <TableCell key={c.id} className={cn("px-4 py-2.5", c.column.id !== "name" && c.column.id !== "actions" && "text-center")}>
                    {flexRender(c.column.columnDef.cell, c.getContext())}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <Pager offset={offset} total={table.getRowModel().rows.length} change={setOffset} />
      </div>
      <MemberDialogs dialog={dialog} onClose={() => setDialog(undefined)} onToken={onToken} />
    </div>
  )
}

function ConfigForm() {
  const [c, setC] = useState<ConfigView>()
  useEffect(() => {
    get<ConfigView>("/api/admin/config").then(setC).catch(showError)
  }, [])
  if (!c) return null
  const save = () =>
    api<ConfigView>("PUT", "/api/admin/config", c)
      .then((v) => {
        setC(v)
        toast.success(t("admin.saved"))
      })
      .catch(showError)
  const input = (label: string, value: string | number, set: (v: string) => void, opts?: { secret?: boolean; isSet?: boolean; num?: boolean }) => (
    <div className="grid gap-1.5">
      <Label className="text-xs font-normal text-muted-foreground">{label}</Label>
      <Input
        type={opts?.secret ? "password" : opts?.num ? "number" : "text"}
        value={value === 0 && opts?.num ? "" : value}
        placeholder={opts?.isSet ? t("admin.secretSet") : ""}
        onChange={(e) => set(e.target.value)}
      />
    </div>
  )
  return (
    <div className="grid gap-4">
      <Card className="gap-4 py-5">
        <CardContent className="grid gap-4 px-5">
          {input(t("admin.baseURL"), c.base_url, (v) => setC({ ...c, base_url: v }))}
          <div className="grid gap-1.5">
            <span className="text-xs text-muted-foreground">{t("admin.callbacks")}</span>
            <div className="grid gap-1">
              {c.callback_urls.map((u) => (
                <code key={u} className="rounded-md bg-muted px-2.5 py-1.5 font-mono text-xs break-all">
                  {u}
                </code>
              ))}
            </div>
          </div>
          <div className="grid gap-1.5">
            <span className="text-xs text-muted-foreground">{t("admin.configFile")}</span>
            <code className="rounded-md bg-muted px-2.5 py-1.5 font-mono text-xs break-all">{c.config_path}</code>
          </div>
        </CardContent>
      </Card>
      <div className="grid gap-4 md:grid-cols-2">
        <Card className="gap-4 py-5">
          <CardHeader className="px-5">
            <CardTitle className="text-sm">{t("admin.dingtalk")}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3 px-5">
            {input(t("cfg.clientId"), c.dingtalk.client_id, (v) => setC({ ...c, dingtalk: { ...c.dingtalk, client_id: v } }))}
            {input(t("cfg.clientSecret"), c.dingtalk.client_secret, (v) => setC({ ...c, dingtalk: { ...c.dingtalk, client_secret: v } }), { secret: true, isSet: c.dingtalk.client_secret_set })}
            {input(t("cfg.corpId"), c.dingtalk.corp_id, (v) => setC({ ...c, dingtalk: { ...c.dingtalk, corp_id: v } }))}
            {input(t("cfg.agentId"), c.dingtalk.agent_id, (v) => setC({ ...c, dingtalk: { ...c.dingtalk, agent_id: Number(v) || 0 } }), { num: true })}
          </CardContent>
        </Card>
        <Card className="gap-4 py-5">
          <CardHeader className="px-5">
            <CardTitle className="text-sm">{t("admin.oidc")}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3 px-5">
            {input(t("cfg.oidcName"), c.oidc.name, (v) => setC({ ...c, oidc: { ...c.oidc, name: v } }))}
            {input(t("cfg.issuer"), c.oidc.issuer, (v) => setC({ ...c, oidc: { ...c.oidc, issuer: v } }))}
            {input(t("cfg.clientId"), c.oidc.client_id, (v) => setC({ ...c, oidc: { ...c.oidc, client_id: v } }))}
            {input(t("cfg.clientSecret"), c.oidc.client_secret, (v) => setC({ ...c, oidc: { ...c.oidc, client_secret: v } }), { secret: true, isSet: c.oidc.client_secret_set })}
          </CardContent>
        </Card>
        <Card className="gap-4 py-5">
          <CardHeader className="px-5">
            <CardTitle className="text-sm">{t("admin.webhook")}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3 px-5">{input(t("cfg.webhookURL"), c.webhook.url, (v) => setC({ ...c, webhook: { url: v } }))}</CardContent>
        </Card>
      </div>
      <div className="sticky bottom-[calc(4.5rem+env(safe-area-inset-bottom))] flex justify-end sm:bottom-4">
        <Button className="shadow-lg" onClick={save}>
          {t("common.save")}
        </Button>
      </div>
    </div>
  )
}

function ProjectsTab() {
  const { data, reload } = useLoad<{ projects: { id: number; name: string; category: string; owner: string; goal: string; done: number; total: number }[] }>("/api/projects")
  const [name, setName] = useState("")
  const [category, setCategory] = useState("")
  const [goal, setGoal] = useState("")
  const create = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    post("/api/projects", { name: name.trim(), category: category.trim(), goal: goal.trim() })
      .then(() => {
        setName("")
        setCategory("")
        setGoal("")
        toast.success(t("admin.saved"))
        reload()
      })
      .catch(showError)
  }
  return (
    <div className="grid gap-5">
      <form onSubmit={create} className="grid gap-3 rounded-xl border bg-card p-4 sm:grid-cols-[1fr_10rem_1fr_auto]">
        <Input placeholder={t("projects.name")} value={name} onChange={(e) => setName(e.target.value)} />
        <Input placeholder={t("projects.category")} value={category} onChange={(e) => setCategory(e.target.value)} />
        <Input placeholder={t("projects.goal")} value={goal} onChange={(e) => setGoal(e.target.value)} />
        <Button type="submit" disabled={!name.trim()}>{t("projects.new")}</Button>
      </form>
      <div className="divide-y overflow-hidden rounded-xl border bg-card">
        {(data?.projects ?? []).map((p) => (
          <div key={p.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm">
            <div className="grid min-w-0 gap-0.5">
              <span className="font-medium">{p.name}{p.category && <span className="ml-2 text-xs font-normal text-muted-foreground">{p.category}</span>}</span>
              {p.goal && <span className="text-xs text-muted-foreground">{p.goal}</span>}
            </div>
            <span className="text-xs tabular-nums text-muted-foreground">{p.done}/{p.total}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function AdminPage() {
  const { me } = useSession()
  const [token, setToken] = useState("")
  if (!me.is_admin) return <Navigate to="/settings" replace />
  return (
    <>
      <Tabs defaultValue="members" className="gap-5">
        <TabsList variant="line" className="h-auto w-full justify-start gap-6 border-b p-0">
          <TabsTrigger value="members" className="h-9 flex-none px-0 pb-2 text-[15px] data-[state=active]:font-semibold">
            {t("admin.members")}
          </TabsTrigger>
          <TabsTrigger value="projects" className="h-9 flex-none px-0 pb-2 text-[15px] data-[state=active]:font-semibold">
            {t("projects.list")}
          </TabsTrigger>
          <TabsTrigger value="config" className="h-9 flex-none px-0 pb-2 text-[15px] data-[state=active]:font-semibold">
            {t("admin.config")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="members">
          <Members onToken={setToken} />
        </TabsContent>
        <TabsContent value="projects">
          <ProjectsTab />
        </TabsContent>
        <TabsContent value="config">
          <ConfigForm />
        </TabsContent>
      </Tabs>
      <TokenReveal token={token} onClose={() => setToken("")} />
    </>
  )
}
