import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { BrowserRouter, Route, Routes } from "react-router"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { Shell } from "@/components/shell"
import { LoginPage } from "@/pages/login"
import { SetupPage } from "@/pages/setup"
import { Overview, MemberTasks } from "@/pages/overview"
import { MinePage } from "@/pages/mine"
import { TasksPage } from "@/pages/tasks"
import { ProjectsPage } from "@/pages/projects"
import { ProjectPage } from "@/pages/project"
import { WaitsPage } from "@/pages/waits"
import { TaskPage } from "@/pages/task"
import { AdminPage } from "@/pages/admin"
import { SettingsPage } from "@/pages/settings"
import "./index.css"

const dark = window.matchMedia("(prefers-color-scheme: dark)")
const applyTheme = () => document.documentElement.classList.toggle("dark", dark.matches)
applyTheme()
dark.addEventListener("change", applyTheme)

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <TooltipProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/setup" element={<SetupPage />} />
          <Route element={<Shell />}>
            <Route index element={<Overview />} />
            <Route path="mine" element={<MinePage />} />
            <Route path="tasks" element={<TasksPage />} />
            <Route path="team" element={<Overview view="team" />} />
            <Route path="team/:name" element={<MemberTasks />} />
            <Route path="office" element={<Overview view="office" />} />
            <Route path="projects" element={<ProjectsPage />} />
            <Route path="projects/:name" element={<ProjectPage />} />
            <Route path="waits" element={<WaitsPage />} />
            <Route path="tasks/:ref" element={<TaskPage />} />
            <Route path="admin" element={<AdminPage />} />
            <Route path="settings" element={<SettingsPage />} />
          </Route>
        </Routes>
      </BrowserRouter>
      <Toaster position="top-center" />
    </TooltipProvider>
  </StrictMode>,
)
