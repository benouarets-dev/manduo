"use client"

import { usePathname, useRouter } from "next/navigation"

import { Button } from "@/components/ui/button"
import { DateInput } from "@/components/ui/date-input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

type Values = { from: string; to: string; action: string; userId: string }

/** Filter des Protokolls; jede Änderung landet in der Adresse und lädt die Liste neu. */
export function AuditFilters({
  values,
  areas,
  actors,
}: {
  values: Values
  areas: [string, string][]
  actors: { id: string; name: string }[]
}) {
  const router = useRouter()
  const pathname = usePathname()
  const apply = (patch: Partial<Values>) => {
    const next = { ...values, ...patch }
    const params = new URLSearchParams({ tab: "audit" })
    for (const [k, v] of Object.entries(next)) if (v) params.set(k, v)
    router.push(`${pathname}?${params}`)
  }
  const areaItems = [
    { value: "all", label: "Alle Bereiche" },
    ...areas.map(([value, label]) => ({ value, label })),
  ]
  const actorItems = [
    { value: "all", label: "Alle Mitarbeiter" },
    ...actors.map((a) => ({ value: a.id, label: a.name })),
  ]
  const filtered = Object.values(values).some(Boolean)

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Select
        value={values.action || "all"}
        onValueChange={(v) => apply({ action: v && v !== "all" ? v : "" })}
        items={areaItems}
      >
        <SelectTrigger aria-label="Bereich" className="w-48">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {areaItems.map((i) => (
            <SelectItem key={i.value} value={i.value}>
              {i.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select
        value={values.userId || "all"}
        onValueChange={(v) => apply({ userId: v && v !== "all" ? v : "" })}
        items={actorItems}
      >
        <SelectTrigger aria-label="Mitarbeiter" className="w-48">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {actorItems.map((i) => (
            <SelectItem key={i.value} value={i.value}>
              {i.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <DateInput
        className="w-40"
        value={values.from}
        onValueChange={(v) => apply({ from: v })}
        placeholder="Von"
      />
      <DateInput
        className="w-40"
        value={values.to}
        onValueChange={(v) => apply({ to: v })}
        placeholder="Bis"
      />
      {filtered && (
        <Button
          variant="ghost"
          onClick={() => router.push(`${pathname}?tab=audit`)}
        >
          Filter zurücksetzen
        </Button>
      )}
    </div>
  )
}
