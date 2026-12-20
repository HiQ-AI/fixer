import { zhCN, type Key } from "./zh-CN"

const dict: Record<string, string> = zhCN

export function t(key: Key, vars?: Record<string, string | number>): string {
  let s = dict[key] ?? key
  if (vars) {
    for (const [k, v] of Object.entries(vars)) s = s.replaceAll(`{${k}}`, String(v))
  }
  return s
}

export function tk(key: string): string | undefined {
  return dict[key]
}
