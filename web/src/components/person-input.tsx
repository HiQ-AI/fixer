import { useId } from "react"
import { Input } from "@/components/ui/input"
import { useSession } from "@/lib/session"

export function PersonInput(props: { value: string; onChange: (v: string) => void; placeholder?: string; id?: string }) {
  const { members } = useSession()
  const list = useId()
  return (
    <>
      <Input id={props.id} list={list} value={props.value} placeholder={props.placeholder} autoComplete="off" onChange={(e) => props.onChange(e.target.value)} />
      <datalist id={list}>
        {members.filter((m) => !m.disabled && m.kind !== "service").map((m) => (
          <option key={m.id} value={m.name} />
        ))}
      </datalist>
    </>
  )
}
