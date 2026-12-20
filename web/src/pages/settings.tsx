import { useEffect, useState } from "react"
import { Check, Link2 } from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Avatar } from "@/components/member"
import { Loading, PageTitle } from "@/components/page"
import { TokenReveal, Tokens } from "@/pages/admin"
import { t, tk } from "@/i18n"
import { api, get, post, showError } from "@/lib/api"
import type { Member, Providers } from "@/lib/types"

const inDingTalk = /DingTalk/i.test(navigator.userAgent)

async function bindDingTalk(corpId: string) {
  if (!inDingTalk) {
    location.assign("/auth/dingtalk?bind=1")
    return false
  }
  const dd = await import("dingtalk-jsapi")
  const { code } = await dd.runtime.permission.requestAuthCode({ corpId })
  await post("/api/auth/dingtalk/inapp", { code, bind: true })
  return true
}

export function SettingsPage() {
  const [me, setMe] = useState<Member>()
  const [p, setP] = useState<Providers>()
  const [name, setName] = useState("")
  const [token, setToken] = useState("")
  const load = () =>
    get<{ member: Member }>("/api/me")
      .then((r) => {
        setMe(r.member)
        setName(r.member.name)
      })
      .catch(showError)
  useEffect(() => {
    const q = new URLSearchParams(location.search)
    const err = q.get("error")
    if (err) showError(tk(`errors.${err}`) ?? err)
    if (q.get("bound")) toast.success(t("settings.boundOK"))
    if (err || q.get("bound")) history.replaceState(null, "", "/settings")
    load()
    get<Providers>("/api/auth/providers").then(setP).catch(showError)
  }, [])
  if (!me) return <Loading rows={2} />
  const bound = !!me.dingtalk_userid || !!me.oidc_bound
  const rename = () =>
    api("PATCH", `/api/admin/members/${me.id}`, { name: name.trim() })
      .then(() => location.reload())
      .catch(showError)
  const dingtalk = () =>
    bindDingTalk(p?.corp_id ?? "")
      .then((done) => {
        if (!done) return
        toast.success(t("settings.boundOK"))
        load()
      })
      .catch(showError)
  const identity = (label: string, isBound: boolean, bind: () => void, action: string) => (
    <div className="flex min-h-12 items-center justify-between gap-2 px-4 py-2 text-sm">
      <span className="font-medium">{label}</span>
      {isBound ? (
        <span className="inline-flex items-center gap-1 text-success">
          <Check className="size-4" />
          {t("settings.bound")}
        </span>
      ) : (
        <Button size="sm" variant="outline" onClick={bind}>
          <Link2 />
          {action}
        </Button>
      )}
    </div>
  )
  return (
    <div className="mx-auto grid w-full max-w-2xl gap-5">
      <div className="flex items-center gap-3">
        <Avatar name={me.name} kind={me.kind} className="size-12 text-lg" />
        <div className="grid min-w-0">
          <PageTitle className="truncate">{me.name}</PageTitle>
          {me.email && <span className="truncate text-sm text-muted-foreground">{me.email}</span>}
        </div>
      </div>
      <Card className="gap-3 py-5">
        <CardHeader className="px-5">
          <CardTitle className="text-sm">{t("settings.name")}</CardTitle>
        </CardHeader>
        <CardContent className="px-5">
          {bound || me.kind !== "human" ? (
            <p className="text-sm">{me.name}</p>
          ) : (
            <form
              className="flex gap-2"
              onSubmit={(e) => {
                e.preventDefault()
                rename()
              }}
            >
              <Input aria-label={t("settings.name")} value={name} onChange={(e) => setName(e.target.value)} />
              <Button type="submit" disabled={!name.trim() || name.trim() === me.name}>
                {t("common.save")}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
      {(p?.dingtalk || p?.oidc) && (
        <Card className="gap-3 py-5">
          <CardHeader className="px-5">
            <CardTitle className="text-sm">{t("settings.identities")}</CardTitle>
          </CardHeader>
          <CardContent className="mx-5 divide-y rounded-lg border px-0">
            {p.dingtalk && identity(t("settings.dingtalk"), !!me.dingtalk_userid, dingtalk, t("settings.bindDingTalk"))}
            {p.oidc && identity(p.oidc, !!me.oidc_bound, () => location.assign("/auth/oidc?bind=1"), t("settings.bindOIDC", { name: p.oidc }))}
          </CardContent>
        </Card>
      )}
      <Card className="gap-3 py-5">
        <CardHeader className="px-5">
          <CardTitle className="text-sm">{t("settings.tokens")}</CardTitle>
        </CardHeader>
        <CardContent className="px-5">
          <Tokens path="/api/me/tokens" onToken={setToken} />
        </CardContent>
      </Card>
      <TokenReveal token={token} onClose={() => setToken("")} />
    </div>
  )
}
