import { PlusIcon } from "lucide-react"
import Link from "next/link"

import type { DataObject, ObjectValues } from "@/components/objects/actions"
import { PropertiesPanel } from "@/components/objects/properties-panel"
import { recordLabel, type RecordChoice } from "@/components/objects/records"
import { api } from "@/lib/api"

/**
 * Eigene Felder eines Datensatzes auf seiner Detailseite (offenes Datenmodell). Ohne Felder sehen
 * Inhaber und Admins einen dezenten Einstieg, sie anzulegen; alle anderen sehen nichts.
 */
export async function ObjectProperties({
  object,
  id,
  canManage = false,
  compact = false,
}: {
  object: string
  id: string
  canManage?: boolean
  /**
   * Für die Detail-Panels rechts (Ticket, Projekt, Kunde, Beleg): bringt Trennlinie und
   * Überschrift „Weitere Felder“ selbst mit und rendert ohne Inhalt gar nichts.
   */
  compact?: boolean
}) {
  const [objects, values] = await Promise.all([
    api<{ items: DataObject[] }>("/v1/objects").catch(() => null),
    api<{ values: ObjectValues }>(
      `/v1/objects/${encodeURIComponent(object)}/records/${encodeURIComponent(id)}/values`
    ).catch(() => null),
  ])
  const fields = objects?.items.find((o) => o.key === object)?.fields ?? []
  if (fields.length === 0 || !values) {
    const hint = canManage ? (
      <Link
        href="/settings?tab=data-model"
        className="inline-flex w-fit items-center gap-1.5 rounded-md px-1.5 py-1 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
      >
        <PlusIcon aria-hidden className="size-4" />
        Eigenschaft hinzufügen
      </Link>
    ) : null
    return compact && hint ? <PanelSection>{hint}</PanelSection> : hint
  }
  const labels: Record<string, RecordChoice> = {}
  await Promise.all(
    fields
      .filter(
        (f) => f.type === "relation" && typeof values.values[f.key] === "string"
      )
      .map(async (f) => {
        labels[f.key] = await recordLabel(
          f.target ?? "",
          values.values[f.key] as string
        )
      })
  )
  const panel = (
    <PropertiesPanel
      object={object}
      id={id}
      fields={fields}
      initial={values.values}
      labels={labels}
      compact={compact}
    />
  )
  return compact ? <PanelSection>{panel}</PanelSection> : panel
}

function PanelSection({ children }: { children: React.ReactNode }) {
  return (
    <div className="border-t px-2.5 pt-2 pb-2">
      <h3 className="px-1.5 pb-1 text-xs font-medium text-muted-foreground">
        Weitere Felder
      </h3>
      {children}
    </div>
  )
}
