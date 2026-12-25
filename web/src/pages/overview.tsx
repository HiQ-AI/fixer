import { t } from "@/i18n"
import { Link, useParams } from "react-router"
import { Avatar } from "@/components/member"
import { Loading } from "@/components/page"
import { useState } from "react"
import { Pager, TaskBrowser } from "@/components/task-page"
import { Input } from "@/components/ui/input"
import { Signal } from "@/design"
import { useLoad } from "@/lib/api"
import { useSession } from "@/lib/session"
import type { Member, Project } from "@/lib/types"

type Stats = { active: number; waiting: number; late: number; done: number; targets?: Record<string, boolean>; people?: Record<string, boolean>; weeks: number[]; completed: number[] }
type Summary = { total: Stats; members: Record<number, Stats>; projects: Record<number, Stats> }
const empty: Stats = { active: 0, waiting: 0, late: 0, done: 0, weeks: [0, 0, 0], completed: [0, 0, 0] }

function monday(offset: number) {
  const d = new Date()
  d.setDate(d.getDate() - (d.getDay() + 6) % 7 + offset * 7)
  d.setHours(0, 0, 0, 0)
  return d.toISOString()
}

function Trend({ stats }: { stats: Stats }) {
  const values = stats.weeks.map((n, i) => n ? Math.round(100 * stats.completed[i] / n) : null)
  const title = values.map((v, i) => [t("overview.weekBefore"), t("overview.previous"), t("overview.current")][i] + (v === null ? t("overview.noTasks") : `${v}%`)).join("，")
  return <span className="fx-spark" title={title}>
    <svg viewBox="0 0 88 44" role="img" aria-label={title}>{values.map((v, i) => {
      if (v === null) return null
      const x = 8 + i * 36, y = 38 - v * .32, prev = values[i - 1]
      return <g key={i}>{prev != null && <line x1={x - 36} y1={38 - prev * .32} x2={x} y2={y} stroke="var(--primary)" strokeWidth="2" />}<circle cx={x} cy={y} r="4" fill="var(--primary)" /></g>
    })}</svg>{values[2] === null ? '—' : `${values[2]}%`}
  </span>
}

export function Overview({ view = 'home' }: { view?: 'home' | 'team' | 'office' }) {
  const { members } = useSession()
  const [search, setSearch] = useState('')
  const [offset, setOffset] = useState(0)
  const [projectOffset, setProjectOffset] = useState(0)
  const { data } = useLoad<Summary>('/api/overview?week=' + encodeURIComponent(monday(0)))
  const { data: catalog } = useLoad<{ projects: Project[] }>(view === 'home' ? '/api/projects' : null)
  if (!data || (view === 'home' && !catalog)) return <Loading />
  const { total, members: stats } = data
  const match = (name: string) => name.toLowerCase().includes(search.trim().toLowerCase())
  const activeMembers = members.filter(m => !m.disabled)
  const agents = activeMembers.filter(m => m.kind === 'agent')
  const services = activeMembers.filter(m => m.kind === 'service')
  const humans = activeMembers.filter(m => m.kind === 'human')
  const people = [...agents, ...services]
  const list = (view === 'home' ? agents : people).filter(m => match(m.name)).sort((a, b) => (stats[b.id]?.late ?? 0) - (stats[a.id]?.late ?? 0) || (stats[b.id]?.active ?? 0) - (stats[a.id]?.active ?? 0))
  const visible = list.slice(offset, offset + 20)
  const searchBox = <Input type="search" className="mb-3 max-w-sm" placeholder={t('list.filter')} aria-label={t('list.filter')} value={search} onChange={e => { setSearch(e.target.value); setOffset(0); setProjectOffset(0) }} />
  const pager = <Pager offset={offset} total={list.length} change={setOffset} />
  const projects = catalog?.projects.filter(p => match(p.name)) ?? []
  function card(m: Member) {
    const stat = stats[m.id] ?? empty
    const { active, late, done } = stat
    const targets = Object.keys(stat.targets ?? {}).map(x => x || t('waits.other')).join('、')
    const path = `/team/${encodeURIComponent(m.name)}`
    if (view === 'office') return <Link key={m.id} to={path} className="fx-desk">
      <svg viewBox="0 0 160 125" aria-hidden="true"><path fill="#60938b" d="M10 60v30l70 34 70-34V60Z"/><path fill="#fff" d="M10 60 80 25 150 60 80 95Z"/><path fill="#183f46" d="M32 48V11l49 24v38Z"/><circle cx="112" cy="26" r="18" fill="#edb98d"/><path fill="#00796b" d="M92 52q20-28 40 0l-21 12Z"/></svg>
      <strong>{m.name}</strong>{t("overview.work")} {active} {targets && `→ ${t("overview.await", { names: targets })}`}</Link>
    return <Link className="fx-mate" key={m.id} to={path}>
      <Avatar name={m.name} kind={m.kind} className="size-10" />
      <div className="min-w-0 break-words"><b>{m.name}</b> {targets && <span className="fx-arrow">{t("overview.await", { names: targets })}</span>}
        <small>{t("overview.work")} {active}　<span className={late ? 'fx-late' : ''}>{t("overview.overdue")} {late}</span>　{t("overview.done")} {done}</small>
      </div><Trend stats={stat} />
    </Link>
  }
  if (view !== 'home') return <>
    <h1 className="fx-page-title">{view === 'office' ? t('nav.office') : t('overview.board')} · {list.length}</h1>
    {searchBox}
    {(['agent', 'service'] as const).map(kind => {
      const items = visible.filter(m => m.kind === kind)
      if (kind === 'service' && items.length === 0) return null
      return <section key={kind}>
        <div className="fx-heading"><h2>{kind === 'agent' ? t('overview.agents') : t('overview.services')} · {list.filter(m => m.kind === kind).length}</h2></div>
        <div className={view === 'office' ? 'fx-desks' : 'fx-paper fx-teams'}>{items.map(card)}</div>
      </section>
    })}{pager}
    {view === 'team' && humans.length > 0 && (
      <section className="mt-6">
        <div className="fx-heading"><h2>{t('overview.humansReadonly')} · {humans.filter(m => match(m.name)).length}</h2></div>
        <div className="flex flex-wrap gap-2">
          {humans.filter(m => match(m.name)).map(m => (
            <span key={m.id} className="inline-flex items-center gap-2 rounded-full border bg-card px-3 py-1 text-xs text-muted-foreground">
              <Avatar name={m.name} kind="human" className="size-5 text-[10px]" />
              {m.name}
            </span>
          ))}
        </div>
      </section>
    )}
  </>
  return <><h1 className="fx-page-title">{t("overview.title")}</h1>
    <Signal items={[[t("overview.active"), total.active], [t("overview.waiting"), total.waiting], [t("overview.late"), total.late], [t("overview.done"), total.done]]} />
    <div className="mt-4">{searchBox}</div><div className="fx-pair"><div><div className="fx-heading"><h2>{t("overview.projects")}</h2><Link to="/projects">{t("overview.allProjects")} ↗</Link></div>
      <div className="fx-paper">{projects.slice(projectOffset, projectOffset + 20).map(p => {
        const { active, waiting, late, done, people: ids } = data.projects[p.id] ?? empty
        return <Link key={p.id} className="fx-proj" to={`/projects/${encodeURIComponent(p.name)}`}>
          <strong className="break-all">{p.name}</strong><div className="fx-faces">{people.filter(m => ids?.[m.id]).slice(0, 4).map(m => <Avatar key={m.id} name={m.name} kind={m.kind} className="fx-face" />)}</div>
          <div><small>{t("overview.ongoing")} {active - waiting}　{t("overview.wait")} {waiting}　<span className={late ? 'fx-late' : ''}>{t("overview.overdue")} {late}</span></small>
            <div className="fx-rail"><i style={{flex: done}} /><i style={{flex: active}} /></div></div><small>{t("overview.done")} {done}</small>
        </Link>
      })}</div><Pager offset={projectOffset} total={projects.length} change={setProjectOffset} /></div>
      <div><div className="fx-heading"><h2>{t("overview.agents")}</h2><Link to="/team">{t("overview.allMembers")}　{people.length} ↗</Link></div><div className="fx-paper">{visible.map(card)}</div>{pager}</div>
    </div></>
}

export function MemberTasks() {
  const { name } = useParams()
  return <><Link to="/team">‹ {t("overview.board")}</Link><h1 className="fx-page-title">{name}</h1><TaskBrowser key={name} assignee={name} /></>
}
