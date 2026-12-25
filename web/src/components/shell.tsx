import { Link, NavLink, Outlet, useLocation } from "react-router"
import { Bell, LayoutDashboard, ListTodo, LogOut, Plus, Settings, UserCog } from "lucide-react"
import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { BrandMark } from "@/components/brand"
import { Avatar } from "@/components/member"
import { NewTaskDialog } from "@/components/new-task-dialog"
import { t } from "@/i18n"
import { get, post, showError } from "@/lib/api"
import { fmtTime } from "@/lib/format"
import { SessionProvider, useSession } from "@/lib/session"
import { cn } from "@/lib/utils"

type NoticeItem = { id: number; ref: string; title: string; body: string; at: string; from: string; read_at?: string }

function Nav({ mobile }: { mobile?: boolean }) {
  const { me } = useSession()
  const items = [
    { to: "/", icon: LayoutDashboard, label: t("nav.overview"), end: true },
    { to: "/tasks", icon: ListTodo, label: t("nav.tasks") },
    ...(me.is_admin ? [{ to: "/admin", icon: Settings, label: t("nav.admin") }] : []),
  ]
  return (
    <nav className={cn(mobile ? "grid auto-cols-fr grid-flow-col" : "flex items-center gap-0.5")}>
      {items.map(({ to, icon: Icon, label, end }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          className={({ isActive }) =>
            cn(
              "relative transition-colors",
              mobile
                ? "flex flex-col items-center gap-1 pt-2 pb-1.5 text-[11px] font-medium"
                : "inline-flex h-8 items-center gap-1.5 rounded-md px-2.5 text-sm font-medium",
              isActive
                ? mobile
                  ? "text-primary"
                  : "bg-accent text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )
          }
        >
          <Icon className={mobile ? "size-5" : "size-4"} />
          {label}
        </NavLink>
      ))}
    </nav>
  )
}

function NoticeBell() {
  const { pathname } = useLocation()
  const [unread, setUnread] = useState(0)
  const [open, setOpen] = useState(false)
  const [items, setItems] = useState<NoticeItem[]>([])
  const [loaded, setLoaded] = useState(false)

  const refreshUnread = () =>
    get<{ unread: number }>("/api/notices/unread")
      .then((r) => setUnread(r.unread))
      .catch(() => {})

  useEffect(() => {
    refreshUnread()
    window.addEventListener("fixer:notices-updated", refreshUnread)
    return () => window.removeEventListener("fixer:notices-updated", refreshUnread)
  }, [pathname])

  const loadList = () =>
    get<{ items: NoticeItem[] }>("/api/notices?offset=0")
      .then((r) => {
        setItems(r.items ?? [])
        setLoaded(true)
      })
      .catch(showError)

  const markAllRead = (e: React.MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    post("/api/notices/read", { all: true })
      .then(() => {
        setUnread(0)
        setItems((prev) => prev.map((x) => ({ ...x, read_at: x.read_at ?? new Date().toISOString() })))
        window.dispatchEvent(new Event("fixer:notices-updated"))
      })
      .catch(showError)
  }

  return (
    <DropdownMenu
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (o) loadList()
      }}
    >
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className="relative" aria-label={t("list.notices")}>
          <Bell className="size-4" />
          {unread > 0 && (
            <span className="absolute -top-0.5 -right-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] leading-4 font-semibold text-white tabular-nums">
              {unread > 99 ? "99+" : unread}
            </span>
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80 max-w-[calc(100vw-2rem)] p-0 sm:w-96">
        <div className="flex items-center justify-between border-b px-3 py-2">
          <span className="text-sm font-semibold">
            {t("list.notices")}
            {unread > 0 && <span className="ml-1.5 text-xs font-normal text-muted-foreground">({unread})</span>}
          </span>
          {unread > 0 && (
            <button type="button" onClick={markAllRead} className="text-xs font-medium text-primary hover:underline">
              {t("notices.markAllRead")}
            </button>
          )}
        </div>
        <div className="max-h-96 overflow-y-auto">
          {!loaded ? (
            <p className="px-3 py-6 text-center text-xs text-muted-foreground">…</p>
          ) : items.length === 0 ? (
            <p className="px-3 py-6 text-center text-xs text-muted-foreground">{t("list.empty")}</p>
          ) : (
            items.map((row) => (
              <DropdownMenuItem key={row.id} asChild className="cursor-pointer rounded-none border-b px-3 py-2.5 last:border-b-0">
                <Link to={`/tasks/${row.ref}`} className="flex flex-col items-start gap-1">
                  <div className="flex w-full items-center gap-1.5 text-sm font-medium">
                    {!row.read_at && <span className="size-2 shrink-0 rounded-full bg-primary" />}
                    <span className="shrink-0 font-mono text-xs text-muted-foreground">{row.ref}</span>
                    <span className="min-w-0 flex-1 truncate">{row.title}</span>
                  </div>
                  <div className="flex w-full items-center justify-between gap-2 text-xs text-muted-foreground">
                    <span className="truncate">{row.from}</span>
                    <span className="shrink-0 tabular-nums">{fmtTime(row.at)}</span>
                  </div>
                  {row.body && <p className="line-clamp-2 w-full text-xs text-muted-foreground">{row.body}</p>}
                </Link>
              </DropdownMenuItem>
            ))
          )}
        </div>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function UserMenu() {
  const { me } = useSession()
  const logout = () =>
    post("/api/auth/logout")
      .then(() => location.assign("/login"))
      .catch(showError)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className="rounded-full" aria-label={me.name}>
          <Avatar name={me.name} kind={me.kind} className="size-7 text-xs" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44">
        <DropdownMenuLabel className="flex items-center gap-2">
          <Avatar name={me.name} kind={me.kind} className="size-6 text-[11px]" />
          <span className="truncate">{me.name}</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/settings">
            <UserCog />
            {t("nav.settings")}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem onClick={logout}>
          <LogOut />
          {t("nav.logout")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Frame() {
  const { handlerUrl } = useSession()
  return (
    <div className="min-h-dvh pb-[calc(4rem+env(safe-area-inset-bottom))] lg:pb-0">
      <header className="sticky top-0 z-30 border-b bg-background/80 backdrop-blur-md">
        <div className="mx-auto flex h-14 max-w-[1248px] items-center gap-6 px-4 sm:px-6">
          <Link to="/" className="flex items-center gap-2 text-2xl font-bold tracking-tight">
            <BrandMark className="size-6" />
            {t("app.name")}
          </Link>
          <div className="hidden lg:block">
            <Nav />
          </div>
          <div className="ml-auto flex items-center gap-2">
            {handlerUrl && (
              <a className="text-sm text-muted-foreground hover:text-foreground" href={handlerUrl}>
                Handler ↗
              </a>
            )}
            <NewTaskDialog
              trigger={
                <Button size="sm" aria-label={t("nav.new")}>
                  <Plus />
                  <span className="hidden sm:inline">{t("nav.new")}</span>
                </Button>
              }
            />
            <NoticeBell />
            <UserMenu />
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-[1248px] px-4 py-6 sm:px-6 sm:py-8">
        <Outlet />
      </main>
      <div className="fixed inset-x-0 bottom-0 z-30 border-t bg-background/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-md lg:hidden">
        <Nav mobile />
      </div>
    </div>
  )
}

export function Shell() {
  return (
    <SessionProvider>
      <Frame />
    </SessionProvider>
  )
}
