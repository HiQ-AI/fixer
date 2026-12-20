import { t } from "@/i18n"

export function fmtTime(s?: string) {
  if (!s) return ""
  const d = new Date(s)
  const pad = (n: number) => String(n).padStart(2, "0")
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function fmtDur(seconds: number) {
  const m = Math.floor(seconds / 60)
  const h = Math.floor(m / 60)
  const d = Math.floor(h / 24)
  if (d > 0) return [t("time.d", { n: d }), h % 24 ? t("time.h", { n: h % 24 }) : ""].filter(Boolean).join(" ")
  if (h > 0) return [t("time.h", { n: h }), m % 60 ? t("time.m", { n: m % 60 }) : ""].filter(Boolean).join(" ")
  return t("time.m", { n: m })
}

export function since(s: string) {
  return Math.max(0, (Date.now() - new Date(s).getTime()) / 1000)
}

export function stageSeconds(spent: number, entered?: string) {
  return spent + (entered ? since(entered) : 0)
}

export function label(task: { title: string; stage_name: string }) {
  return task.stage_name ? `${task.title} · ${task.stage_name}` : task.title
}

export function pct(done: number, total: number) {
  return total === 0 ? 0 : Math.round((done / total) * 100)
}
