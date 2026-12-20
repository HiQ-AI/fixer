import type { ReactNode } from "react"
import { Relay } from "@/design"
import { BrandMark } from "@/components/brand"

export function AuthFrame({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="grid min-h-dvh place-items-center bg-linear-to-br from-primary/10 via-background to-background px-5 py-10">
      <section className="w-full max-w-md overflow-hidden rounded-3xl border bg-card text-card-foreground shadow-xl shadow-primary/5">
        <div className="relative isolate flex min-h-36 items-center gap-3 overflow-hidden bg-primary/5 px-7 [--glow:var(--primary)] [--ink:var(--card)] [&>svg:last-child]:absolute [&>svg:last-child]:-right-28 [&>svg:last-child]:-z-10 [&>svg:last-child]:w-80 [&>svg:last-child]:opacity-50">
          <BrandMark className="size-9" />
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          <Relay />
        </div>
        <div className="grid gap-4 p-7 sm:p-9">{children}</div>
      </section>
    </main>
  )
}
