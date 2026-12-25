import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { BrowserRouter, Navigate, Route, Routes, useParams } from "react-router"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { Shell } from "@/components/shell"
import { LoginPage } from "@/pages/login"
import { SetupPage } from "@/pages/setup"
import { Overview } from "@/pages/overview"
import { TasksPage } from "@/pages/tasks"
import { TaskPage } from "@/pages/task"
import { AdminPage } from "@/pages/admin"
import { SettingsPage } from "@/pages/settings"
import "./index.css"

const dark = window.matchMedia("(prefers-color-scheme: dark)")
const applyTheme = () => document.documentElement.classList.toggle("dark", dark.matches)
applyTheme()
dark.addEventListener("change", applyTheme)

function TeamRedirect() {
  const { name = "" } = useParams()
  return <Navigate to={name ? `/tasks?assignee=${encodeURIComponent(name)}` : "/"} replace />
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <TooltipProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/setup" element={<SetupPage />} />
          <Route element={<Shell />}>
            <Route index element={<Overview />} />
            <Route path="tasks" element={<TasksPage />} />
            <Route path="tasks/:ref" element={<TaskPage />} />
            <Route path="admin" element={<AdminPage />} />
            <Route path="settings" element={<SettingsPage />} />
            <Route path="office" element={<Navigate to="/" replace />} />
            <Route path="team" element={<Navigate to="/" replace />} />
            <Route path="team/:name" element={<TeamRedirect />} />
            <Route path="mine" element={<Navigate to="/tasks" replace />} />
            <Route path="waits" element={<Navigate to="/tasks?state=waiting" replace />} />
            <Route path="projects" element={<Navigate to="/tasks" replace />} />
            <Route path="projects/:name" element={<Navigate to="/tasks" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
      <Toaster position="top-center" />
    </TooltipProvider>
  </StrictMode>,
)
