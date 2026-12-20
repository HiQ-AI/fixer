import type { ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import { Inbox } from "lucide-react"
import { Skeleton } from "@/components/ui/skeleton"
import { t } from "@/i18n"
import { cn } from "@/lib/utils"

export function Loading({ rows = 4, className }: { rows?: number; className?: string }) {
  return (
    <div aria-busy className={cn("grid gap-3", className)}>
      <Skeleton className="h-7 w-48" />
      <div className="divide-y rounded-xl border bg-card">
        {Array.from({ length: rows }, (_, i) => (
          <div key={i} className="grid gap-2 p-4">
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-3 w-1/3" />
          </div>
        ))}
      </div>
    </div>
  )
}

export function Empty({ icon: Icon = Inbox, children, className }: { icon?: LucideIcon; children?: ReactNode; className?: string }) {
  return (
    <div className={cn("flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed px-4 py-12 text-sm text-muted-foreground", className)}>
      <Icon className="size-6 opacity-50" />
      {children ?? t("common.empty")}
    </div>
  )
}

export function PageTitle({ children, className }: { children: ReactNode; className?: string }) {
  return <h1 className={cn("text-xl font-semibold tracking-tight", className)}>{children}</h1>
}
