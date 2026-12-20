import "./design.css"

export function Signal({ items }: { items: [string, number][] }) {
  return <div className="fx-signal">
    {items.map(([label, value]) => <div key={label}><span>{label}</span><strong>{value}</strong></div>)}
    <Relay />
  </div>
}

export function Relay() {
  return <svg viewBox="0 0 460 180" fill="none" stroke="var(--glow)" strokeWidth="2" aria-hidden="true"><g opacity=".32"><path d="M38 0v56q0 26 26 26h330q28 0 28 28v70M0 157h228q26 0 26-26V0M90 0v134q0 25 25 25h345M195 0v180M360 0v180"/></g><path d="M0 115h110q30 0 30-30V66q0-30 30-30h86q24 0 42 18l38 38q15 15 30 0l94-94" strokeWidth="5"/><path d="M80 180v-26q0-24 24-24h106q22 0 22-22V94q0-22 22-22h206" opacity=".62"/><g fill="var(--ink)" strokeWidth="4"><circle cx="77" cy="115" r="7"/><circle cx="195" cy="36" r="7"/><circle cx="316" cy="72" r="7"/><circle cx="408" cy="50" r="7"/></g></svg>
}
