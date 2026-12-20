import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { t } from "@/i18n"

export class ApiError extends Error {
  code: string
  status: number
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, "network", t("errors.network"))
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && !location.pathname.startsWith("/login") && !location.pathname.startsWith("/setup")) {
      location.assign("/login")
    }
    throw new ApiError(res.status, data.error ?? "internal", data.message ?? t("errors.internal"))
  }
  return data as T
}

export const get = <T,>(path: string) => api<T>("GET", path)
export const post = <T,>(path: string, body: unknown = {}) => api<T>("POST", path, body)

export function showError(e: unknown) {
  toast.error(e instanceof Error ? e.message : String(e))
}

export function useLoad<T>(path: string | null) {
  const [data, setData] = useState<T>()
  const [n, setN] = useState(0)
  useEffect(() => {
    if (!path) return
    let alive = true
    get<T>(path)
      .then((d) => alive && setData(d))
      .catch((e) => alive && showError(e))
    return () => {
      alive = false
    }
  }, [path, n])
  const reload = useCallback(() => setN((x) => x + 1), [])
  return { data, reload }
}
