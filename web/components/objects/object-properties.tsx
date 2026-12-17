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
  /** Für schmale Detail-Panels (Ticket, Projekt). */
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
    return canManage ? (
      <Link
        href="/settings?tab=data-model"
        className="inline-flex w-fit items-center gap-1.5 rounded-md px-1.5 py-1 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
      >
        <PlusIcon aria-hidden className="size-4" />
        Eigenschaft hinzufügen
      </Link>
    ) : null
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
  return (
    <PropertiesPanel
      object={object}
      id={id}
      fields={fields}
      initial={values.values}
      labels={labels}
      compact={compact}
    />
  )
}
