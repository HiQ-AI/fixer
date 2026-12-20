import { createContext, useContext, useEffect, useState, type ReactNode } from "react"
import { get, showError } from "@/lib/api"
import type { Member } from "@/lib/types"

type Session = { handlerUrl: string; me: Member; members: Member[]; reloadMembers: () => void }

const Ctx = createContext<Session | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<{ member: Member; handler_url: string }>()
  const me = session?.member
  const [members, setMembers] = useState<Member[]>([])
  const [n, setN] = useState(0)
  useEffect(() => {
    get<NonNullable<typeof session>>("/api/me").then(setSession).catch(showError)
  }, [])
  useEffect(() => {
    if (me) get<Member[]>("/api/members").then(setMembers).catch(showError)
  }, [me, n])
  if (!session || !me) return null
  return <Ctx.Provider value={{ handlerUrl: session.handler_url, me, members, reloadMembers: () => setN((x) => x + 1) }}>{children}</Ctx.Provider>
}

export function useSession() {
  const s = useContext(Ctx)
  if (!s) throw new Error("useSession outside SessionProvider")
  return s
}
