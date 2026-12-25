import { Ban, CircleCheck, CircleDot, CornerUpLeft, Hourglass } from "lucide-react"
import { t } from "@/i18n"
import type { TaskState } from "@/lib/types"
import { cn } from "@/lib/utils"

export const stateTone: Record<TaskState, string> = {
  open: "text-primary",
  waiting: "text-warning",
  done: "text-success",
  cancelled: "text-muted-foreground",
}

const tone: Record<TaskState, string> = {
  open: "bg-primary/10 text-primary",
  waiting: "bg-warning/12 text-warning",
  done: "bg-success/12 text-success",
  cancelled: "bg-muted text-muted-foreground",
}

const icons = { open: CircleDot, waiting: Hourglass, done: CircleCheck, cancelled: Ban }

export function StateIcon({ state, className }: { state: TaskState; className?: string }) {
  const Icon = icons[state]
  return <Icon aria-label={t(`state.${state}`)} className={cn("size-4 shrink-0", stateTone[state], className)} />
}

export function ReturnedBadge({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex h-5 shrink-0 items-center gap-1 rounded-full bg-destructive/10 px-2 text-xs font-medium whitespace-nowrap text-destructive", className)}>
      <CornerUpLeft className="size-3" />
      {t("task.returned")}
    </span>
  )
}

export function StateBadge({ state, className }: { state: TaskState; className?: string }) {
  const Icon = icons[state]
  return (
    <span className={cn("inline-flex h-5 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-medium whitespace-nowrap", tone[state], className)}>
      <Icon className="size-3" />
      {t(`state.${state}`)}
    </span>
  )
}
