"use client"

import { ArchiveIcon, ArchiveRestoreIcon, XIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { bulkArchive, type BulkEntity } from "@/components/bulk-actions"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Spinner } from "@/components/ui/spinner"

type Selection = {
  selected: Set<string>
  toggle: (id: string, on: boolean) => void
  setAll: (ids: string[], on: boolean) => void
  clear: () => void
}

const BulkContext = React.createContext<Selection | null>(null)

/** Mehrfachauswahl einer Liste: Checkboxen in der Tabelle, Aktionen in der Leiste darüber. */
export function BulkSelection({ children }: { children: React.ReactNode }) {
  const [selected, setSelected] = React.useState<Set<string>>(() => new Set())
  const value = React.useMemo<Selection>(
    () => ({
      selected,
      toggle: (id, on) =>
        setSelected((s) => {
          const next = new Set(s)
          if (on) next.add(id)
          else next.delete(id)
          return next
        }),
      setAll: (ids, on) =>
        setSelected((s) => {
          const next = new Set(s)
          for (const id of ids) {
            if (on) next.add(id)
            else next.delete(id)
          }
          return next
        }),
      clear: () => setSelected(new Set()),
    }),
    [selected]
  )
  return <BulkContext.Provider value={value}>{children}</BulkContext.Provider>
}

export function RowCheckbox({ id, label }: { id: string; label?: string }) {
  const bulk = React.useContext(BulkContext)
  if (!bulk) return null
  return (
    <Checkbox
      aria-label={label ? `${label} auswählen` : "Auswählen"}
      checked={bulk.selected.has(id)}
      onCheckedChange={(v) => bulk.toggle(id, v === true)}
    />
  )
}

export function SelectAllCheckbox({ ids }: { ids: string[] }) {
  const bulk = React.useContext(BulkContext)
  if (!bulk) return null
  const count = ids.filter((id) => bulk.selected.has(id)).length
  return (
    <Checkbox
      aria-label="Alle auswählen"
      checked={count > 0 && count === ids.length}
      indeterminate={count > 0 && count < ids.length}
      onCheckedChange={(v) => bulk.setAll(ids, v === true)}
    />
  )
}

/** Aktuelle Auswahl der umgebenden `BulkSelection` (oder `null` außerhalb). */
export function useBulkSelection() {
  return React.useContext(BulkContext)
}

/**
 * Rahmen einer Sammelleiste: sagt die Auswahl an (die Ansage bleibt immer
 * eingehängt), zeigt die Anzahl, die Aktionen und „Auswahl aufheben“.
 */
export function BulkBarFrame({
  noun,
  children,
}: {
  /** Einzahl und Mehrzahl, etwa ["Kunde", "Kunden"]. */
  noun: [string, string]
  children: React.ReactNode
}) {
  const bulk = React.useContext(BulkContext)
  if (!bulk) return null
  const n = bulk.selected.size
  const name = n === 1 ? noun[0] : noun[1]
  const status = (
    <span role="status" className="sr-only">
      {n > 0 ? `${n} ${name} ausgewählt` : ""}
    </span>
  )
  if (n === 0) return <>{status}</>
  return (
    <>
      {status}
      <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-sm">
        <span aria-hidden className="font-medium tabular-nums">
          {n} {name} ausgewählt
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {children}
          <Button size="sm" variant="ghost" onClick={bulk.clear}>
            <XIcon aria-hidden /> Auswahl aufheben
          </Button>
        </div>
      </div>
    </>
  )
}

/**
 * Leiste mit Sammelaktionen, sichtbar sobald etwas ausgewählt ist. Archivieren lässt sich über
 * den Hinweis rückgängig machen.
 */
export function BulkBar({
  entity,
  noun,
  archived = false,
}: {
  entity: BulkEntity
  /** Einzahl und Mehrzahl, etwa ["Kunde", "Kunden"]. */
  noun: [string, string]
  /** In der Archiv-Ansicht wird wiederhergestellt statt archiviert. */
  archived?: boolean
}) {
  const bulk = React.useContext(BulkContext)
  const router = useRouter()
  const [busy, setBusy] = React.useState(false)
  const ids = bulk ? [...bulk.selected] : []
  const n = ids.length
  const name = n === 1 ? noun[0] : noun[1]

  async function run(archive: boolean, undo = false) {
    setBusy(true)
    const res = await bulkArchive(entity, ids, archive)
    setBusy(false)
    if (res.error) {
      toast.error(res.error)
      return
    }
    bulk?.clear()
    router.refresh()
    if (undo) return
    toast(`${n} ${name} ${archive ? "archiviert" : "wiederhergestellt"}.`, {
      action: {
        label: "Rückgängig",
        onClick: () => {
          void bulkArchive(entity, ids, !archive).then((r) => {
            if (r.error) toast.error(r.error)
            router.refresh()
          })
        },
      },
    })
  }

  return (
    <BulkBarFrame noun={noun}>
      <Button
        size="sm"
        variant="outline"
        disabled={busy}
        onClick={() => run(!archived)}
      >
        {busy ? (
          <Spinner />
        ) : archived ? (
          <ArchiveRestoreIcon aria-hidden />
        ) : (
          <ArchiveIcon aria-hidden />
        )}
        {archived ? "Wiederherstellen" : "Archivieren"}
      </Button>
    </BulkBarFrame>
  )
}
