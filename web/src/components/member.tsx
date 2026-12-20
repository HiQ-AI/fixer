import { useState } from "react"
import { useSession } from "@/lib/session"
import { cn } from "@/lib/utils"

export function Avatar({ name, kind, className }: { name: string; kind?: string; className?: string }) {
  const { members } = useSession()
  const avatar = members.find(m => m.name === name)?.avatar
  const [failed, setFailed] = useState<string>()
  return (
    <span
      aria-hidden
      className={cn(
        "inline-flex size-5 shrink-0 items-center justify-center text-[10px] font-semibold select-none",
        "overflow-hidden rounded-full",
        kind === "agent" ? "bg-primary/12 text-primary" : "bg-muted-foreground/15 text-foreground/75",
        className,
      )}
    >
      {avatar && avatar !== failed ? (
        <img src={avatar} alt="" className="size-full object-cover" referrerPolicy="no-referrer" onError={() => setFailed(avatar)} />
      ) : Array.from(name.trim())[0]?.toUpperCase()}
    </span>
  )
}

export function Person({ name, kind, suffix, className, avatarClassName }: { name: string; kind?: string; suffix?: string; className?: string; avatarClassName?: string }) {
  const { members } = useSession()
  const k = kind ?? members.find((m) => m.name === name)?.kind
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)}>
      <Avatar name={name} kind={k} className={avatarClassName} />
      <span className="truncate">
        {name}
        {suffix && <span className="text-muted-foreground">/{suffix}</span>}
      </span>
    </span>
  )
}
