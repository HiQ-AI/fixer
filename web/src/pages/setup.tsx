import { useState } from "react"
import { Button } from "@/components/ui/button"
import { AuthFrame } from "@/components/auth-frame"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { t } from "@/i18n"
import { post, showError } from "@/lib/api"

export function SetupPage() {
  const [name, setName] = useState("")
  const token = new URLSearchParams(location.search).get("token") ?? ""
  const submit = () =>
    post("/api/setup", { token, name: name.trim() })
      .then(() => location.replace("/admin"))
      .catch(showError)
  return (
    <AuthFrame title={t("setup.title")}>
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <div className="grid gap-2">
          <Label htmlFor="setup-name">{t("setup.name")}</Label>
          <Input id="setup-name" className="h-10" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        </div>
        <Button type="submit" size="lg" disabled={!name.trim()}>
          {t("setup.submit")}
        </Button>
      </form>
    </AuthFrame>
  )
}
