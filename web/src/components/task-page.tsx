import { useState, type ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from "@/components/ui/select"
import { Loading } from "@/components/page"
import { TaskList } from "@/components/task-card"
import { useLoad } from "@/lib/api"
import { useSession } from "@/lib/session"
import { t } from "@/i18n"
import type { Project, Task, ReadyItem } from "@/lib/types"

export function Pager({ offset, total, change }: { offset: number; total: number; change: (n: number) => void }) {
  if (total <= 20 && !offset) return null
  return <div className="flex items-center justify-center gap-4 py-3 text-sm tabular-nums">
    <Button variant="outline" size="sm" disabled={!offset} onClick={() => change(offset - 20)}>{t('list.prev')}</Button>
    {Math.min(offset + 1, total)}–{Math.min(offset + 20, total)} / {total}
    <Button variant="outline" size="sm" disabled={offset + 20 >= total} onClick={() => change(offset + 20)}>{t('list.next')}</Button>
  </div>
}

export function Days<T extends { at: string }>({ rows, children }: { rows: T[]; children: (r: T, i: number) => ReactNode }) {
  const days = new Map<string, T[]>()
  for (const row of rows) {
    const day = new Date(row.at).toLocaleDateString()
    if (!days.has(day)) days.set(day, [])
    days.get(day)!.push(row)
  }
  return <>{[...days].map(([day, items], i) => <details key={day} open={i === 0} className="min-w-0">
    <summary className="cursor-pointer py-2 text-sm font-medium text-muted-foreground">{day} · {items.length}</summary>
    <ol className="grid min-w-0 grid-cols-1 gap-2">{items.map(children)}</ol>
  </details>)}</>
}

type Page = { rows: Task[]; reasons?: Record<number, ReadyItem['reason']>; counts: Record<string, number>; total: number }

export function TaskBrowser({ scope = '', project = '', assignee = '', state: initialState = '', search: initialSearch = '', children }: {
  scope?: string; project?: string; assignee?: string; state?: string; search?: string; children?: (tasks: Task[], done: boolean) => ReactNode
}) {
  const { members } = useSession()
  const { data: catalog } = useLoad<{ projects: Project[] }>('/api/projects')
  const [filters, set] = useState({ scope, project, assignee, offset: 0, state: initialState || (scope === 'waits' ? 'waiting' : 'active'), search: initialSearch, since: '' })
  const change = (key: string, value: string) => set({ ...filters, offset: 0, [key]: value })
  const { data } = useLoad<Page>('/api/task-page?' + new URLSearchParams({ ...filters, offset: String(filters.offset) }))
  function select(key: 'assignee' | 'project' | 'since', label: string, choices: [string, string][]) {
    return <Select value={filters[key] || 'all'} onValueChange={v => change(key, v === 'all' ? '' : v)}>
      <SelectTrigger aria-label={label} className="max-w-full"><SelectValue /></SelectTrigger>
      <SelectContent><SelectItem value="all">{label}</SelectItem>{choices.map(([value, text]) => <SelectItem key={value} value={value}>{text}</SelectItem>)}</SelectContent>
    </Select>
  }
  const states = scope === 'waits' ? ['waiting', 'late'] : ['active', 'late', 'open', 'waiting', 'done', 'cancelled']
  const labels: Record<string, string> = { active: t('overview.active'), late: t('overview.late'), open: t('state.open'), waiting: t('state.waiting'), done: t('board.done'), cancelled: t('board.cancelled') }
  const showProjectFilter = (catalog?.projects.length ?? 0) >= 2
  return <div className="grid min-w-0 grid-cols-1 gap-4">
    <div className="flex flex-wrap gap-2">
      {states.map(state => <Button key={state} size="sm" variant={filters.state === state ? 'default' : 'outline'} aria-pressed={filters.state === state} onClick={() => change('state', state)}>{labels[state]} {data?.counts[state]}</Button>)}
    </div>
    <div className="flex flex-wrap gap-2">
      <Input type="search" className="min-w-40 flex-1" placeholder={t('list.search')} aria-label={t('list.search')} value={filters.search} onChange={e => change('search', e.target.value)} />
      {scope !== 'mine' && select('assignee', t('list.assignee'), members.filter(m => !m.disabled && m.kind !== 'human').map(m => [m.name, m.name]))}
      {showProjectFilter && select('project', t('list.projects'), (catalog?.projects ?? []).map(p => [String(p.id), p.name]))}
      {select('since', t('list.time'), [7, 30, 90].map(days => [new Date(new Date().setHours(0, 0, 0, 0) - (days - 1) * 86400000).toISOString(), t('list.updated', { days })]))}
    </div>
    {!data ? <Loading /> : children ? children(data.rows, filters.state === 'done') : <TaskList tasks={data.rows.map(row => data.reasons ? { ...row, reason: data.reasons[row.id] } : row)} showProject={showProjectFilter} />}
    {data && <Pager offset={filters.offset} total={data.total} change={offset => set({ ...filters, offset })} />}
  </div>
}
