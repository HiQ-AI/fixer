import { useEffect, useState } from "react"
import { KeyRound, Loader2, LogIn } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { AuthFrame } from "@/components/auth-frame"
import { t } from "@/i18n"
import { get, post, showError } from "@/lib/api"
import type { Providers } from "@/lib/types"

const inDingTalk = /DingTalk/i.test(navigator.userAgent)

async function dingtalkInApp(corpId: string) {
  const dd = await import("dingtalk-jsapi")
  const { code } = await dd.runtime.permission.requestAuthCode({ corpId })
  await post("/api/auth/dingtalk/inapp", { code })
  location.replace("/")
}

export function LoginPage() {
  const [p, setP] = useState<Providers>()
  const [token, setToken] = useState("")
  const [auto, setAuto] = useState(false)

  useEffect(() => {
    const err = new URLSearchParams(location.search).get("error")
    if (err) showError(err)
    get<Providers>("/api/auth/providers")
      .then((pr) => {
        setP(pr)
        if (inDingTalk && pr.dingtalk && pr.corp_id) {
          setAuto(true)
          dingtalkInApp(pr.corp_id).catch((e) => {
            setAuto(false)
            showError(e)
          })
        }
      })
      .catch(showError)
  }, [])

  const [busy, setBusy] = useState(false)
  const tokenLogin = () => {
    setBusy(true)
    post("/api/auth/token", { token })
      .then(() => location.replace("/"))
      .catch((e) => {
        setBusy(false)
        showError(e)
      })
  }

  const sso = p?.dingtalk || p?.oidc
  return (
    <AuthFrame title={t("login.title")}>
      {auto && (
        <p className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" />
          {t("login.inapp")}
        </p>
      )}
      {p?.needs_setup && <p className="rounded-lg bg-warning/10 px-3 py-2 text-sm text-warning">{t("login.setupHint")}</p>}
      {p?.dingtalk && (
        <Button asChild size="lg" className="h-12">
          <a href="/auth/dingtalk">
            <LogIn />
            {t("login.dingtalk")}
          </a>
        </Button>
      )}
      {p?.oidc && (
        <Button asChild size="lg" variant={p.dingtalk ? "outline" : "default"}>
          <a href="/auth/oidc">
            <LogIn />
            {t("login.oidc", { name: p.oidc })}
          </a>
        </Button>
      )}
      <details open={!sso}>
        <summary className="cursor-pointer text-center text-sm text-muted-foreground">{t("login.tokenSubmit")}</summary>
      <form
        className="mt-4 grid gap-3"
        onSubmit={(e) => {
          e.preventDefault()
          tokenLogin()
        }}
      >
        <div className="grid gap-2">
          <Label htmlFor="login-token">{t("login.token")}</Label>
          <Input id="login-token" type="password" autoComplete="current-password" className="h-10 font-mono" value={token} onChange={(e) => setToken(e.target.value)} />
        </div>
        <Button type="submit" size="lg" variant={sso ? "outline" : "default"} disabled={!token || busy}>
          {busy ? <Loader2 className="animate-spin" /> : <KeyRound />}
          {t("login.tokenSubmit")}
        </Button>
      </form>
      </details>
    </AuthFrame>
  )
}
