"use client"

import { ImportIcon } from "lucide-react"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import { importCrmPackage } from "@/components/crm/actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import type { Schemas } from "@/lib/api"

const salesTemplate = {
  format: 1,
  key: "sales",
  version: 1,
  name: "Vertriebschancen",
  tables: [
    {
      key: "opportunities",
      groupBy: "stage",
      name: "Vertriebschancen",
      description: "Chancen vom Erstkontakt bis zum Abschluss verfolgen.",
      fields: [
        {
          key: "customer",
          name: "Kunde",
          type: "relation",
          target: "customers",
          required: true,
        },
        {
          key: "stage",
          name: "Phase",
          type: "select",
          required: true,
          options: [
            "Erstkontakt",
            "Qualifiziert",
            "Angebot",
            "Gewonnen",
            "Verloren",
          ],
        },
        { key: "value", name: "Auftragswert in EUR", type: "number" },
        { key: "follow_up", name: "Wiedervorlage", type: "date" },
        { key: "quote", name: "Angebot", type: "relation", target: "quotes" },
        { key: "order", name: "Auftrag", type: "relation", target: "orders" },
        {
          key: "invoice",
          name: "Rechnung",
          type: "relation",
          target: "invoices",
        },
      ],
    },
  ],
} satisfies Schemas["CRMManifest"]

export function PackageImport({ showTemplate }: { showTemplate: boolean }) {
  const id = useId()
  const [dialog, setDialog] = useState(false)
  const [source, setSource] = useState("")
  const [error, setError] = useState("")
  const [pending, startTransition] = useTransition()

  function open(source: string) {
    setSource(source)
    setError("")
    setDialog(true)
  }

  return (
    <>
      {showTemplate && (
        <Button
          variant="outline"
          onClick={() => open(JSON.stringify(salesTemplate, null, 2))}
        >
          Vertriebsvorlage
        </Button>
      )}
      <Button onClick={() => open("")}>
        <ImportIcon aria-hidden /> Paket importieren
      </Button>
      <Dialog
        open={dialog}
        onOpenChange={(open) => {
          if (!pending) setDialog(open)
        }}
      >
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>CRM-Paket importieren</DialogTitle>
            <DialogDescription>
              Importiere Tabellen, Felder, Relationen und Plugins aus einer
              JSON-Datei.
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(event) => {
              event.preventDefault()
              startTransition(async () => {
                const result = await importCrmPackage(source)
                if (result.error) {
                  setError(result.errors?.crm || result.error)
                  return
                }
                toast.success("CRM-Paket installiert.")
                setDialog(false)
              })
            }}
            className="space-y-4"
          >
            <div className="space-y-2">
              <Label htmlFor={`${id}-file`}>JSON-Datei</Label>
              <Input
                id={`${id}-file`}
                type="file"
                accept=".json,application/json"
                disabled={pending}
                onChange={async (event) => {
                  const file = event.target.files?.[0]
                  if (!file) return
                  if (file.size > 200_000) {
                    setError("Die Datei darf höchstens 200 KB groß sein.")
                    return
                  }
                  try {
                    setSource(await file.text())
                    setError("")
                  } catch {
                    setError("Die Datei konnte nicht gelesen werden.")
                  }
                }}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${id}-source`}>Paketdefinition</Label>
              <Textarea
                id={`${id}-source`}
                value={source}
                onChange={(event) => setSource(event.target.value)}
                maxLength={200_000}
                rows={13}
                spellCheck={false}
                required
                readOnly={pending}
                className="max-h-[45dvh] font-mono text-xs"
              />
            </div>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <DialogFooter>
              <Button type="submit" disabled={pending || !source.trim()}>
                {pending ? "Importiere …" : "Installieren"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
