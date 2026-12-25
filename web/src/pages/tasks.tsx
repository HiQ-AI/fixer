import { useSearchParams } from "react-router"
import { PageTitle } from "@/components/page"
import { TaskBrowser } from "@/components/task-page"
import { t } from "@/i18n"

export function TasksPage() {
  const [params] = useSearchParams()
  const assignee = params.get("assignee") ?? ""
  const project = params.get("project") ?? ""
  const state = params.get("state") ?? ""
  const search = params.get("search") ?? ""
  return (
    <div className="grid min-w-0 grid-cols-1 gap-5">
      <PageTitle>{assignee ? `${t("nav.tasks")} · ${assignee}` : t("nav.tasks")}</PageTitle>
      <TaskBrowser key={`${assignee}|${project}|${state}|${search}`} scope="all" assignee={assignee} project={project} state={state} search={search} />
    </div>
  )
}
