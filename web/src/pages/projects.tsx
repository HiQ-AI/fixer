import { Pager } from "@/components/task-page"
import { useMemo, useState } from "react"
import { Link } from "react-router"
import { createColumnHelper, flexRender, getCoreRowModel, getSortedRowModel, useReactTable, type SortingState } from "@tanstack/react-table"
import { ArrowDown, ArrowUp, ArrowUpDown, FolderKanban, Plus } from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Progress } from "@/components/ui/progress"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { PersonInput } from "@/components/person-input"
import { Person } from "@/components/member"
import { Empty, Loading, PageTitle } from "@/components/page"
import { t } from "@/i18n"
import { pct } from "@/lib/format"
import { post, showError, useLoad } from "@/lib/api"
import { useSession } from "@/lib/session"
import type { Category, Project } from "@/lib/types"
import { cn } from "@/lib/utils"

function Ratio({ done, total }: { done: number; total: number }) {
  return (
    <div className="flex items-center gap-2">
      <Progress value={pct(done, total)} className="h-1.5 w-16 bg-border sm:w-24" />
      <span className="text-xs tabular-nums text-muted-foreground">
        {done}/{total}
      </span>
    </div>
  )
}

function NewProject({ onCreated }: { onCreated: () => void }) {
  const { me } = useSession()
  const [open, setOpen] = useState(false)
  const [f, setF] = useState({ name: "", category: "", owner: me.name, goal: "" })
  const submit = () =>
    post<Project>("/api/projects", f)
      .then((p) => {
        toast.success(p.name)
        setOpen(false)
        setF({ name: "", category: "", owner: me.name, goal: "" })
        onCreated()
      })
      .catch(showError)
  const field = (k: keyof typeof f, label: string) => (
    <div className="grid gap-2">
      <Label htmlFor={`np-${k}`}>{label}</Label>
      {k === "owner" ? (
        <PersonInput id={`np-${k}`} value={f.owner} onChange={(v) => setF({ ...f, owner: v })} />
      ) : (
        <Input id={`np-${k}`} value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} />
      )}
    </div>
  )
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          <Plus />
          <span className="hidden sm:inline">{t("projects.new")}</span>
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("projects.new")}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          {field("name", t("projects.name"))}
          {field("category", t("projects.category"))}
          {field("owner", t("projects.owner"))}
          {field("goal", t("projects.goal"))}
        </div>
        <DialogFooter>
          <Button onClick={submit} disabled={!f.name.trim()}>
            {t("common.create")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

const col = createColumnHelper<Project>()

export function ProjectsPage() {
  const { data, reload } = useLoad<{ projects: Project[]; categories: Category[] }>("/api/projects")
  const [search, setSearch] = useState("")
  const [offset, setOffset] = useState(0)
  const [sorting, setSorting] = useState<SortingState>([])
  const columns = useMemo(
    () => [
      col.accessor("name", {
        header: t("projects.name"),
        cell: (c) => (
          <Link className="font-medium transition-colors hover:text-primary" to={`/projects/${encodeURIComponent(c.getValue())}`}>
            {c.getValue()}
          </Link>
        ),
      }),
      col.accessor("category", { header: t("projects.category"), cell: (c) => <span className="text-muted-foreground">{c.getValue() || t("common.none")}</span> }),
      col.accessor("owner", { header: t("projects.owner"), cell: (c) => <Person name={c.getValue()} /> }),
      col.accessor((p) => pct(p.done, p.total), {
        id: "progress",
        header: t("projects.progress"),
        cell: (c) => <Ratio done={c.row.original.done} total={c.row.original.total} />,
      }),
      col.accessor("goal", { header: t("projects.goal"), cell: (c) => <span className="line-clamp-1 text-muted-foreground">{c.getValue()}</span> }),
    ],
    [],
  )
  const table = useReactTable({
    data: data?.projects.filter(p => `${p.name} ${p.owner} ${p.category}`.toLowerCase().includes(search.toLowerCase())) ?? [],
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  })
  if (!data) return <Loading />
  const hidden = (id: string) => (id === "goal" ? "hidden lg:table-cell" : id === "owner" || id === "category" ? "hidden sm:table-cell" : "")
  return (
    <div className="grid gap-8">
      {data.categories.length > 0 && (
        <section className="grid grid-cols-2 gap-3 md:grid-cols-4">
          {data.categories.map((c) => (
            <div key={c.name} className="grid gap-3 rounded-xl border bg-card p-4 shadow-xs">
              <div className="flex items-baseline justify-between gap-2">
                <span className="truncate text-sm font-medium">{c.name || t("projects.uncategorized")}</span>
                <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{t("projects.count", { n: c.projects })}</span>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-semibold tabular-nums tracking-tight">{pct(c.done, c.total)}%</span>
                <span className="text-xs tabular-nums text-muted-foreground">
                  {c.done}/{c.total}
                </span>
              </div>
              <Progress value={pct(c.done, c.total)} className="h-1.5 bg-border" />
            </div>
          ))}
        </section>
      )}
      <section className="grid gap-3">
        <div className="flex items-center justify-between">
          <PageTitle className="text-lg">{t("projects.list")}</PageTitle>
          <NewProject onCreated={reload} />
        </div>
        <Input type="search" placeholder={t("list.filter")} value={search} onChange={e => { setSearch(e.target.value); setOffset(0) }} />
        {data.projects.length === 0 ? (
          <Empty icon={FolderKanban} />
        ) : (
          <div className="overflow-hidden rounded-xl border bg-card shadow-xs">
            <Table>
              <TableHeader className="bg-muted/40">
                {table.getHeaderGroups().map((hg) => (
                  <TableRow key={hg.id} className="hover:bg-transparent">
                    {hg.headers.map((h) => {
                      const dir = h.column.getIsSorted()
                      const Icon = dir === "asc" ? ArrowUp : dir === "desc" ? ArrowDown : ArrowUpDown
                      return (
                        <TableHead key={h.id} className={cn("h-9 px-4 text-xs", hidden(h.column.id))}>
                          <button className="inline-flex items-center gap-1 hover:text-foreground" onClick={h.column.getToggleSortingHandler()}>
                            {flexRender(h.column.columnDef.header, h.getContext())}
                            <Icon className={cn("size-3", !dir && "opacity-40")} />
                          </button>
                        </TableHead>
                      )
                    })}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody>
                {table.getRowModel().rows.slice(offset, offset + 20).map((r) => (
                  <TableRow key={r.id}>
                    {r.getVisibleCells().map((c) => (
                      <TableCell key={c.id} className={cn("px-4 py-3", hidden(c.column.id))}>
                        {flexRender(c.column.columnDef.cell, c.getContext())}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pager offset={offset} total={table.getRowModel().rows.length} change={setOffset} />
          </div>
        )}
      </section>
    </div>
  )
}
