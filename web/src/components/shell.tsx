import { Link, NavLink, Outlet, useLocation } from "react-router"
import { LayoutDashboard, ListTodo, Users, Building2, FolderKanban, Hourglass, Inbox, LogOut, Plus, Settings, UserCog } from "lucide-react"
import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { BrandMark } from "@/components/brand"
import { Avatar } from "@/components/member"
import { NewTaskDialog } from "@/components/new-task-dialog"
import { t } from "@/i18n"
import { get, post, showError } from "@/lib/api"
import { SessionProvider, useSession } from "@/lib/session"
import { cn } from "@/lib/utils"

function Nav({ mobile, unread = 0 }: { mobile?: boolean; unread?: number }) {
  const { me } = useSession()
  const items = [
    { to: "/", icon: LayoutDashboard, label: t("nav.overview"), end: true },
    { to: "/mine", icon: Inbox, label: t("nav.mine"), badge: unread },
    { to: "/tasks", icon: ListTodo, label: t("nav.tasks") },
    { to: "/team", icon: Users, label: t("nav.team") },
    { to: "/office", icon: Building2, label: t("nav.office") },
    { to: "/projects", icon: FolderKanban, label: t("nav.projects") },
    { to: "/waits", icon: Hourglass, label: t("nav.waits") },
    ...(me.is_admin ? [{ to: "/admin", icon: Settings, label: t("nav.admin") }] : []),
  ]
  return (
    <nav className={cn(mobile ? "grid auto-cols-fr grid-flow-col" : "flex items-center gap-0.5")}>
      {items.map(({ to, icon: Icon, label, end, badge }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          className={({ isActive }) =>
            cn(
              "relative transition-colors",
              mobile
                ? "flex flex-col items-center gap-1 pt-2 pb-1.5 text-[11px] font-medium"
                : "inline-flex h-8 items-center gap-1.5 rounded-md px-2 text-sm font-medium",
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
          {!!badge && badge > 0 && (
            <span className="ml-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] leading-4 font-semibold text-white tabular-nums">
              {badge > 99 ? "99+" : badge}
            </span>
          )}
        </NavLink>
      ))}
    </nav>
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
  const { pathname } = useLocation()
  const [unread, setUnread] = useState(0)
  useEffect(() => {
    let alive = true
    const refresh = () => get<{ unread: number }>("/api/notices/unread").then((r) => alive && setUnread(r.unread)).catch(() => {})
    refresh()
    window.addEventListener("fixer:notices-updated", refresh)
    return () => {
      alive = false
      window.removeEventListener("fixer:notices-updated", refresh)
    }
  }, [pathname])
  return (
    <div className="min-h-dvh pb-[calc(4rem+env(safe-area-inset-bottom))] lg:pb-0">
      <header className="sticky top-0 z-30 border-b bg-background/80 backdrop-blur-md">
        <div className="mx-auto flex h-14 max-w-[1248px] items-center gap-6 px-4 sm:px-6">
          <Link to="/" className="flex items-center gap-2 text-2xl font-bold tracking-tight">
            <BrandMark className="size-6" />
            {t("app.name")}
          </Link>
          <div className="hidden lg:block">
            <Nav unread={unread} />
          </div>
          <div className="ml-auto flex items-center gap-2">
            {handlerUrl && <a className="text-sm" href={handlerUrl}>Handler ↗</a>}
            <NewTaskDialog
              trigger={
                <Button size="sm" aria-label={t("nav.new")}>
                  <Plus />
                  <span className="hidden sm:inline">{t("nav.new")}</span>
                </Button>
              }
            />
            <UserMenu />
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-[1248px] px-4 py-6 sm:px-6 sm:py-8">
        <Outlet />
      </main>
      <div className="fixed inset-x-0 bottom-0 z-30 border-t bg-background/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-md lg:hidden">
        <Nav mobile unread={unread} />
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
