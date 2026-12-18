"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { ScanLineIcon, XIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

/** Kopfzeile des Beleg-Studios mit Titel, Scan-Status und Speichern-Aktionen. */
export function ExpenseStudioHeader({
  isEdit,
  voucherType,
  scanning,
  saving,
  onClose,
  onSubmit,
}: {
  isEdit: boolean
  voucherType: "expense" | "income"
  scanning: boolean
  saving: boolean
  onClose: () => void
  onSubmit: (targetStatus: "draft" | "paid") => void
}) {
  return (
    <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b bg-background px-5">
      <div className="flex min-w-0 items-center gap-3">
        <div className="flex size-8 items-center justify-center rounded-lg bg-muted text-foreground dark:text-muted-foreground">
          <ScanLineIcon className="size-4" />
        </div>
        <h2 className="truncate text-base font-semibold">
          {isEdit
            ? "Beleg bearbeiten"
            : voucherType === "income"
              ? "Neue Einnahme"
              : "Neue Ausgabe"}
        </h2>
        {scanning && (
          <Badge variant="secondary" className="gap-1.5">
            <Spinner className="size-3" />
            Beleg wird ausgelesen…
          </Badge>
        )}
      </div>

      <div className="flex items-center gap-2">
        <Button
          type="button"
          variant="ghost"
          disabled={saving}
          onClick={onClose}
        >
          Verwerfen
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={saving || scanning}
          onClick={() => onSubmit("draft")}
        >
          Als Entwurf speichern
        </Button>
        <Button
          type="button"
          disabled={saving || scanning}
          onClick={() => onSubmit("paid")}
        >
          {saving ? (
            <>
              <Spinner />
              Speichere…
            </>
          ) : (
            "Fertigstellen"
          )}
        </Button>
        <DialogPrimitive.Close
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Schließen"
            />
          }
        >
          <XIcon aria-hidden className="size-4" />
        </DialogPrimitive.Close>
      </div>
    </header>
  )
}
