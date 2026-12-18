"use client"

import { ArchiveIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { BulkBarFrame, useBulkSelection } from "@/components/bulk-selection"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

import { archiveRecords } from "./bulk-actions"

/**
 * Sammelleiste der Tabellenansicht: archiviert die ausgewählten Datensätze. Die Ansicht zeigt nur
 * aktive Datensätze; „Rückgängig“ im Hinweis stellt sie wieder her.
 */
export function DatabaseBulkBar({
  object,
  noun,
}: {
  object: string
  /** Einzahl und Mehrzahl, etwa ["Projekt", "Projekte"]. */
  noun: [string, string]
}) {
  const bulk = useBulkSelection()
  const router = useRouter()
  const [busy, setBusy] = React.useState(false)

  async function archive() {
    if (!bulk) return
    const ids = [...bulk.selected]
    const n = ids.length
    const name = n === 1 ? noun[0] : noun[1]
    setBusy(true)
    const res = await archiveRecords(object, ids, true)
    setBusy(false)
    if (res.error) {
      toast.error(res.error)
      return
    }
    bulk.clear()
    router.refresh()
    toast(`${n} ${name} archiviert.`, {
      action: {
        label: "Rückgängig",
        onClick: () => {
          void archiveRecords(object, ids, false).then((r) => {
            if (r.error) toast.error(r.error)
            else toast(`${n} ${name} wiederhergestellt.`)
            router.refresh()
          })
        },
      },
    })
  }

  return (
    <BulkBarFrame noun={noun}>
      <Button size="sm" variant="outline" disabled={busy} onClick={archive}>
        {busy ? <Spinner /> : <ArchiveIcon aria-hidden />}
        Archivieren
      </Button>
    </BulkBarFrame>
  )
}
