import { useState } from "react"
import { Link } from "react-router"
import { Avatar } from "@/components/member"
import { Loading } from "@/components/page"
import { Pager } from "@/components/task-page"
import { Input } from "@/components/ui/input"
import { Signal } from "@/design"
import { t } from "@/i18n"
import { useLoad } from "@/lib/api"
import { useSession } from "@/lib/session"
import type { Member } from "@/lib/types"

type Stats = { active: number; waiting: number; late: number; done: number; targets?: Record<string, boolean>; weeks: number[]; completed: number[] }
type Summary = { total: Stats; members: Record<number, Stats> }
const empty: Stats = { active: 0, waiting: 0, late: 0, done: 0, weeks: [0, 0, 0], completed: [0, 0, 0] }

function monday(offset: number) {
  const d = new Date()
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7) + offset * 7)
  d.setHours(0, 0, 0, 0)
  return d.toISOString()
}

function Trend({ stats }: { stats: Stats }) {
  const values = stats.weeks.map((n, i) => (n ? Math.round((100 * stats.completed[i]) / n) : null))
  const title = values.map((v, i) => [t("overview.weekBefore"), t("overview.previous"), t("overview.current")][i] + (v === null ? t("overview.noTasks") : `${v}%`)).join("，")
  return (
    <span className="fx-spark" title={title}>
      <svg viewBox="0 0 88 44" role="img" aria-label={title}>
        {values.map((v, i) => {
          if (v === null) return null
          const x = 8 + i * 36
          const y = 38 - v * 0.32
          const prev = values[i - 1]
          return (
            <g key={i}>
              {prev != null && <line x1={x - 36} y1={38 - prev * 0.32} x2={x} y2={y} stroke="var(--primary)" strokeWidth="2" />}
              <circle cx={x} cy={y} r="4" fill="var(--primary)" />
            </g>
          )
        })}
      </svg>
      {values[2] === null ? "—" : `${values[2]}%`}
    </span>
  )
}

export function Overview() {
  const { members } = useSession()
  const [search, setSearch] = useState("")
  const [offset, setOffset] = useState(0)
  const { data } = useLoad<Summary>("/api/overview?week=" + encodeURIComponent(monday(0)))
  if (!data) return <Loading />
  const { total, members: stats } = data
  const q = search.trim().toLowerCase()
  const match = (name: string) => name.toLowerCase().includes(q)
  const active = members.filter((m) => !m.disabled)
  const queue = active
    .filter((m) => m.kind !== "human" && match(m.name))
    .sort((a, b) => (stats[b.id]?.late ?? 0) - (stats[a.id]?.late ?? 0) || (stats[b.id]?.active ?? 0) - (stats[a.id]?.active ?? 0))
  const humans = active.filter((m) => m.kind === "human" && match(m.name))
  const visible = queue.slice(offset, offset + 20)

  const card = (m: Member) => {
    const stat = stats[m.id] ?? empty
    const targets = Object.keys(stat.targets ?? {})
      .map((x) => x || t("waits.other"))
      .join("、")
    return (
      <Link key={m.id} to={`/tasks?assignee=${encodeURIComponent(m.name)}`} className="fx-mate">
        <Avatar name={m.name} kind={m.kind} className="size-10" />
        <div className="min-w-0 break-words">
          <b>{m.name}</b>{" "}
          {m.kind === "service" && <span className="ml-1 rounded bg-muted px-1.5 py-0.5 text-[11px] font-normal text-muted-foreground">{t("member.service")}</span>}
          {targets && <span className="fx-arrow">{t("overview.await", { names: targets })}</span>}
          <small>
            {t("overview.work")} {stat.active}　<span className={stat.late ? "fx-late" : ""}>{t("overview.overdue")} {stat.late}</span>　{t("overview.done")} {stat.done}
          </small>
        </div>
        <Trend stats={stat} />
      </Link>
    )
  }

  return (
    <div className="grid min-w-0 grid-cols-1 gap-5">
      <h1 className="fx-page-title">{t("nav.overview")}</h1>
      <Signal
        items={[
          [t("overview.active"), total.active],
          [t("overview.late"), total.late],
          [t("overview.waiting"), total.waiting],
          [t("overview.done"), total.done],
        ]}
      />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">
          {t("overview.agents")} · {queue.length}
        </h2>
        <Input
          type="search"
          className="max-w-xs"
          placeholder={t("list.filter")}
          aria-label={t("list.filter")}
          value={search}
          onChange={(e) => {
            setSearch(e.target.value)
            setOffset(0)
          }}
        />
      </div>
      {queue.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">{t("list.empty")}</p>
      ) : (
        <div className="fx-paper fx-teams">{visible.map(card)}</div>
      )}
      <Pager offset={offset} total={queue.length} change={setOffset} />
      {humans.length > 0 && (
        <details className="rounded-xl border bg-card/50 px-4 py-3 text-sm">
          <summary className="cursor-pointer font-medium text-muted-foreground">
            {t("overview.humansReadonly")} · {humans.length}
          </summary>
          <div className="mt-3 flex flex-wrap gap-2">
            {humans.map((m) => (
              <span key={m.id} className="inline-flex items-center gap-2 rounded-full border bg-card px-3 py-1 text-xs text-muted-foreground">
                <Avatar name={m.name} kind="human" className="size-5 text-[10px]" />
                {m.name}
              </span>
            ))}
          </div>
        </details>
      )}
    </div>
  )
}
