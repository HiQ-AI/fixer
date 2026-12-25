import { useId } from "react"
import { Input } from "@/components/ui/input"
import { useSession } from "@/lib/session"

export function PersonInput(props: { value: string; onChange: (v: string) => void; placeholder?: string; id?: string; kind?: "assignable" | "human" | "all" }) {
  const { members } = useSession()
  const list = useId()
  const kind = props.kind ?? "assignable"
  const options = members.filter((m) => {
    if (m.disabled) return false
    if (kind === "human") return m.kind === "human"
    if (kind === "all") return true
    return m.kind !== "human"
  })
  return (
    <>
      <Input id={props.id} list={list} value={props.value} placeholder={props.placeholder} autoComplete="off" onChange={(e) => props.onChange(e.target.value)} />
      <datalist id={list}>
        {options.map((m) => (
          <option key={m.id} value={m.name} />
        ))}
      </datalist>
    </>
  )
}
