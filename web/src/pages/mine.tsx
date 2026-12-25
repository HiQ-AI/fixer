import { useState } from "react"
import { Link } from "react-router"
import { Button } from "@/components/ui/button"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Days, Pager, TaskBrowser } from "@/components/task-page"
import { Loading } from "@/components/page"
import { t } from "@/i18n"
import { post, showError, useLoad } from "@/lib/api"
import { fmtTime } from "@/lib/format"

type Notice = { id: number; ref: string; title: string; body: string; at: string; from: string; read_at?: string }

function Notices() {
  const [offset, setOffset] = useState(0)
  const { data, reload } = useLoad<{ total?: number; items: Notice[] }>(`/api/notices?offset=${offset}`)
  if (!data) return <Loading />
  const markAllRead = () =>
    post("/api/notices/read", { all: true })
      .then(() => {
        window.dispatchEvent(new Event("fixer:notices-updated"))
        reload()
      })
      .catch(showError)
  const hasUnread = data.items.some((x) => !x.read_at)
  return <div className="rounded-xl border bg-card p-4">
    <div className="flex items-center justify-between gap-2 pb-2">
      <h2>{t('list.notices')} · {data.total ?? 0}</h2>
      {hasUnread && <Button size="sm" variant="outline" onClick={markAllRead}>{t('notices.markAllRead')}</Button>}
    </div>
    <Days rows={data.items}>{row => <li key={row.id} className="border-t py-3 text-sm [overflow-wrap:anywhere]">
      <div className="flex items-center gap-2">
        {!row.read_at && <span className="size-2 shrink-0 rounded-full bg-primary" />}
        <Link className="font-medium" to={`/tasks/${row.ref}`}>{row.ref}　{row.title}</Link>
      </div>
      <p className="text-muted-foreground">{row.from} · {fmtTime(row.at)}</p>
      <p className="whitespace-pre-wrap">{row.body}</p>
    </li>}</Days>
    <Pager total={data.total ?? 0} offset={offset} change={setOffset} />
  </div>
}

export function MinePage() {
  const tabs = { ready: t('mine.ready'), mine: t('nav.mine'), raised: t('mine.raised'), notices: t('list.notices') }
  return <Tabs defaultValue="ready" className="gap-5">
    <TabsList variant="line" className="h-auto flex-wrap gap-2">
      {Object.entries(tabs).map(([key, label]) => <TabsTrigger key={key} value={key}>{label}</TabsTrigger>)}
    </TabsList>
    {Object.keys(tabs).map(key => <TabsContent key={key} value={key}>
      {key === 'notices' ? <Notices /> : <TaskBrowser scope={key} />}
    </TabsContent>)}
  </Tabs>
}
