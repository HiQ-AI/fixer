import { TaskBrowser } from "@/components/task-page"
import { Link } from "react-router"
import { BellRing, Clock, Hourglass } from "lucide-react"
import { Empty } from "@/components/page"
import { Avatar, Person } from "@/components/member"
import { useSession } from "@/lib/session"
import { t } from "@/i18n"
import { fmtTime, label } from "@/lib/format"
import type { Task } from "@/lib/types"
import { cn } from "@/lib/utils"

export function WaitsPage() {
  return <TaskBrowser scope="waits">{tasks => <WaitGroups data={tasks} />}</TaskBrowser>
}

function WaitGroups({ data }: { data: Task[] }) {
  const { me } = useSession()
  if (data.length === 0) return <Empty icon={Hourglass} />
  const groups = new Map<string, Task[]>()
  if (data.some((x) => x.waiting_on === me.name)) groups.set(me.name, [])
  for (const x of data) groups.set(x.waiting_on ?? "", [...(groups.get(x.waiting_on ?? "") ?? []), x])
  return (
    <div className="grid items-start gap-4 md:grid-cols-2">
      {[...groups.entries()].map(([who, tasks]) => (
        <section key={who} className={cn("overflow-hidden rounded-xl border bg-card shadow-xs", who === me.name && "border-warning/50")}>
          <header className="flex items-center gap-2 border-b bg-muted/40 px-4 py-2.5 text-sm font-semibold">
            {who ? <Person name={who} avatarClassName="size-6 text-[11px]" /> : (
              <span className="inline-flex items-center gap-2">
                <Avatar name={t("waits.other")} className="size-6 text-[11px]" />
                {t("waits.other")}
              </span>
            )}
            <span className="ml-auto rounded-full bg-muted px-2 text-xs font-medium tabular-nums text-muted-foreground">{tasks.length}</span>
          </header>
          <div className="divide-y">
            {tasks.map((x) => {
              const overdue = x.chase_at && new Date(x.chase_at) < new Date()
              return (
                <Link key={x.id} to={`/tasks/${x.ref}`} className="grid gap-1.5 px-4 py-3 text-sm transition-colors hover:bg-accent/60">
                  <div className="flex items-start gap-2">
                    <span className="min-w-0 flex-1 [overflow-wrap:anywhere] font-medium leading-snug">{x.waiting_for || t("task.waiting")}</span>
                    <span className={cn("inline-flex shrink-0 items-center gap-1 text-xs tabular-nums", overdue ? "font-medium text-destructive" : "text-muted-foreground")}>
                      {overdue ? <BellRing className="size-3.5" /> : <Clock className="size-3.5" />}
                      {t("task.chaseAt", { time: fmtTime(x.chase_at) })}
                    </span>
                  </div>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                    <Person name={x.assignee} kind={x.stages[x.stage]?.assignee_kind} avatarClassName="size-4 text-[9px]" />
                    <span className="min-w-0 truncate">
                      <span className="font-mono">{x.ref}</span> {label(x)}
                    </span>
                  </div>
                </Link>
              )
            })}
          </div>
        </section>
      ))}
    </div>
  )
}
