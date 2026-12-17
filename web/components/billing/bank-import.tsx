"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  ChevronDownIcon,
  FileUpIcon,
  PlusIcon,
  SparklesIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  autoMatchBankTransactions,
  importBankStatement,
  type BankImportResult,
} from "./bank-actions"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import type { PaymentAccount } from "@/lib/api"

function summary(r: BankImportResult) {
  const parts = [
    `${r.imported} ${r.imported === 1 ? "Umsatz" : "Umsätze"} importiert`,
  ]
  const created = r.accounts.filter((a) => a.created)
  if (created.length > 0)
    parts.push(
      `${created.length === 1 ? "Konto" : "Konten"} angelegt: ${created.map((a) => a.name).join(", ")}`
    )
  if (r.matched > 0) parts.push(`${r.matched} automatisch zugeordnet`)
  if (r.transfers > 0)
    parts.push(
      `${r.transfers} ${r.transfers === 1 ? "Umbuchung" : "Umbuchungen"} zwischen Unterkonten`
    )
  if (r.duplicates > 0) parts.push(`${r.duplicates} schon vorhanden`)
  if (r.skipped > 0) parts.push(`${r.skipped} vorgemerkt, nicht übernommen`)
  if (r.invalid > 0)
    parts.push(
      `${r.invalid} ${r.invalid === 1 ? "Zeile" : "Zeilen"} nicht lesbar`
    )
  if (r.foreign > 0) parts.push(`${r.foreign} in Fremdwährung übersprungen`)
  return parts.join(" · ")
}

/**
 * Kopfaktionen der Zahlungen: „Buchung erfassen“ mit Dropdown für den Kontoauszug-Import
 * (CAMT) und die automatische Zuordnung offener Umsätze.
 */
export function BankHeaderActions({
  accounts,
  onCreate,
}: {
  accounts: PaymentAccount[]
  onCreate: () => void
}) {
  const router = useRouter()
  const bankAccounts = accounts.filter(
    (a) => a.accountType === "bank" || a.accountType === "online"
  )
  const choices = bankAccounts.length > 0 ? bankAccounts : accounts
  const [open, setOpen] = React.useState(false)
  // „auto“: Die IBAN aus der Datei bestimmt das Konto, fehlende Konten werden angelegt.
  const [accountId, setAccountId] = React.useState("auto")
  const accountItems = [
    { value: "auto", label: "Automatisch über die IBAN" },
    ...choices.map((a) => ({ value: a.id, label: a.name })),
  ]
  const [file, setFile] = React.useState<File | null>(null)
  const [autoMatch, setAutoMatch] = React.useState(true)
  const [busy, setBusy] = React.useState(false)

  async function runAutoMatch() {
    setBusy(true)
    const res = await autoMatchBankTransactions()
    setBusy(false)
    if (!res.ok) {
      toast.error(res.error)
      return
    }
    toast.success(
      res.matched > 0
        ? `${res.matched} ${res.matched === 1 ? "Umsatz" : "Umsätze"} zugeordnet.`
        : "Keine eindeutige Zuordnung gefunden."
    )
    router.refresh()
  }

  async function submitImport(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!file) return
    const form = new FormData()
    form.set("file", file)
    form.set("paymentAccountId", accountId)
    if (autoMatch) form.set("autoMatch", "on")
    setBusy(true)
    const res = await importBankStatement(form)
    setBusy(false)
    if (!res.ok) {
      toast.error(res.error)
      return
    }
    toast.success(summary(res.result))
    setOpen(false)
    setFile(null)
    router.refresh()
  }

  return (
    <>
      <ButtonGroup aria-label="Buchungen">
        <Button onClick={onCreate}>
          <PlusIcon aria-hidden /> Buchung erfassen
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                size="icon"
                className="w-8 border-l! border-primary-foreground/20"
                aria-label="Weitere Aktionen für Buchungen"
              >
                <ChevronDownIcon aria-hidden />
              </Button>
            }
          />
          <DropdownMenuContent align="end" className="min-w-64">
            <DropdownMenuItem onClick={onCreate}>
              <PlusIcon aria-hidden /> Buchung erfassen
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setOpen(true)}>
              <FileUpIcon aria-hidden /> Kontoauszug importieren
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem disabled={busy} onClick={runAutoMatch}>
              <SparklesIcon aria-hidden /> Offene automatisch zuordnen
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>
      <Dialog
        open={open}
        onOpenChange={(value) => {
          setOpen(value)
          if (!value) setFile(null)
        }}
      >
        <DialogContent className="sm:max-w-lg">
          <form onSubmit={submitImport} className="contents">
            <DialogHeader>
              <DialogTitle>Kontoauszug importieren</DialogTitle>
              <DialogDescription>
                Lade den Auszug aus deinem Online-Banking hoch, als CAMT
                (camt.052, camt.053, camt.054) oder CSV. Die IBAN in der Datei
                bestimmt das Konto; fehlt es noch, wird es angelegt. Bereits
                importierte Umsätze werden übersprungen.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-4">
              <FieldScope className="space-y-1.5">
                <Label>Zahlungskonto</Label>
                <Select
                  value={accountId}
                  onValueChange={(v) => v && setAccountId(v)}
                  items={accountItems}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="auto">
                      Automatisch über die IBAN
                    </SelectItem>
                    {choices.map((a) => (
                      <SelectItem key={a.id} value={a.id}>
                        {a.name}
                        {a.iban && (
                          <span className="ml-2 text-xs text-muted-foreground">
                            {a.iban}
                          </span>
                        )}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <p className="text-xs text-muted-foreground">
                  Ein gewähltes Konto gilt nur für Dateien ohne IBAN, etwa
                  manche CSV-Exporte.
                </p>
              </FieldScope>
              <div className="space-y-1.5">
                <Label htmlFor="bank-import-file">Datei</Label>
                <label
                  htmlFor="bank-import-file"
                  className="flex cursor-pointer items-center gap-3 rounded-lg border border-dashed p-4 text-sm hover:bg-muted/40"
                >
                  <FileUpIcon
                    className="size-5 text-muted-foreground"
                    aria-hidden
                  />
                  <span className="min-w-0 flex-1 truncate">
                    {file ? file.name : "CAMT (.xml) oder CSV auswählen …"}
                  </span>
                </label>
                <input
                  id="bank-import-file"
                  type="file"
                  accept=".xml,.csv,.txt,application/xml,text/xml,text/csv"
                  className="sr-only"
                  onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                />
              </div>
              <label className="flex items-start gap-2.5 text-sm">
                <Checkbox
                  checked={autoMatch}
                  onCheckedChange={(v) => setAutoMatch(v === true)}
                  className="mt-0.5"
                />
                <span>
                  Zahlungen automatisch zuordnen
                  <span className="block text-xs text-muted-foreground">
                    Nur eindeutige Fälle: Rechnungsnummer im Verwendungszweck
                    oder genau eine offene Rechnung mit passendem Betrag und
                    Kundennamen. Die Rechnung gilt danach als bezahlt.
                  </span>
                </span>
              </label>
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={busy || !file}>
                {busy ? <Spinner /> : <FileUpIcon aria-hidden />} Importieren
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
