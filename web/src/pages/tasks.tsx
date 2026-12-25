import { PageTitle } from "@/components/page"
import { TaskBrowser } from "@/components/task-page"
import { t } from "@/i18n"

export function TasksPage() {
  return (
    <div className="grid min-w-0 grid-cols-1 gap-6">
      <PageTitle>{t("nav.tasks")}</PageTitle>
      <TaskBrowser scope="all" />
    </div>
  )
}
