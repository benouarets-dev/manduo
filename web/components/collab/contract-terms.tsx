"use client"

import { FieldScope } from "@/components/ui/field-scope"
import { CalendarClockIcon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  deleteContractTerms,
  saveContractTerms,
  setContractCancelled,
} from "./contract-terms-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { DateInput } from "@/components/ui/date-input"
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"
import type { ContractTerms, ContractTermsInput } from "@/lib/api"
import { formatDate } from "@/lib/dates"

const renewals = [
  { value: "0", label: "Keine, Vertrag endet" },
  { value: "1", label: "1 Monat" },
  { value: "3", label: "3 Monate" },
  { value: "6", label: "6 Monate" },
  { value: "12", label: "12 Monate" },
  { value: "24", label: "24 Monate" },
  { value: "36", label: "36 Monate" },
]

const units = [
  { value: "days", label: "Tage" },
  { value: "weeks", label: "Wochen" },
  { value: "months", label: "Monate" },
]

/** Kurzstatus für den Seitenkopf: kündbar bis …, gekündigt zum …, beendet. */
/** ISO-Datum plus Tage, ohne die aktuelle Uhrzeit zu lesen. */
function plusDays(iso: string, days: number) {
  const d = new Date(`${iso}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

export function ContractTermsBadge({
  terms,
  today,
}: {
  terms: ContractTerms | null
  today: string
}) {
  if (!terms) return null
  if (terms.status === "ended")
    return <Badge variant="secondary">Vertrag beendet</Badge>
  if (terms.status === "cancelled")
    return (
      <Badge variant="secondary">
        Gekündigt{terms.endDate ? ` zum ${formatDate(terms.endDate)}` : ""}
      </Badge>
    )
  if (!terms.endDate) return <Badge variant="secondary">Unbefristet</Badge>
  const deadline = terms.noticeDeadline ?? terms.endDate
  const soon = deadline <= plusDays(today, 45)
  return (
    <Badge variant={soon ? "warning" : "secondary"}>
      {terms.renewalMonths > 0
        ? `Kündbar bis ${formatDate(deadline)}`
        : `Läuft bis ${formatDate(terms.endDate)}`}
    </Badge>
  )
}

/** Laufzeit, automatische Verlängerung und Kündigungsfrist eines Vertrags pflegen. */
export function ContractTermsDialog({
  documentId,
  terms,
}: {
  documentId: string
  terms: ContractTerms | null
}) {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const [errors, setErrors] = React.useState<Record<string, string>>({})
  const initial: ContractTermsInput = terms ?? {
    startDate: new Date().toISOString().slice(0, 10),
    endDate: null,
    renewalMonths: 12,
    noticePeriod: 3,
    noticeUnit: "months",
    reminderDays: 30,
    note: "",
  }
  const [form, setForm] = React.useState<ContractTermsInput>(initial)
  const set = (patch: Partial<ContractTermsInput>) =>
    setForm((f) => ({ ...f, ...patch }))

  async function act(
    fn: () => Promise<{
      ok?: boolean
      error?: string
      errors?: Record<string, string>
    }>,
    success: string
  ) {
    setBusy(true)
    const res = await fn()
    setBusy(false)
    if (!res.ok) {
      setErrors(res.errors ?? {})
      toast.error(res.error || "Das hat nicht funktioniert.")
      return
    }
    toast.success(success)
    setOpen(false)
    router.refresh()
  }

  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          setForm(initial)
          setErrors({})
          setOpen(true)
        }}
      >
        <CalendarClockIcon aria-hidden /> Laufzeit
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Laufzeit und Kündigung</DialogTitle>
            <DialogDescription>
              Manduo erinnert vor Ablauf der Kündigungsfrist und verlängert den
              Vertrag automatisch, wenn er nicht gekündigt wurde.
            </DialogDescription>
          </DialogHeader>
          <form
            id="contract-terms"
            className="grid gap-4 sm:grid-cols-2"
            onSubmit={(e) => {
              e.preventDefault()
              void act(
                () =>
                  saveContractTerms(documentId, {
                    ...form,
                    endDate: form.endDate || null,
                  }),
                "Laufzeit gespeichert."
              )
            }}
          >
            <FieldScope className="space-y-1.5">
              <Label>Beginn</Label>
              <DateInput
                value={form.startDate}
                onValueChange={(v) => set({ startDate: v })}
                required
              />
              {errors.startDate && (
                <p className="text-xs text-destructive">{errors.startDate}</p>
              )}
            </FieldScope>
            <FieldScope className="space-y-1.5">
              <Label>Laufzeitende</Label>
              <DateInput
                value={form.endDate ?? ""}
                onValueChange={(v) => set({ endDate: v || null })}
                placeholder="Unbefristet"
              />
              {errors.endDate && (
                <p className="text-xs text-destructive">{errors.endDate}</p>
              )}
            </FieldScope>
            <FieldScope className="space-y-1.5 sm:col-span-2">
              <Label>Automatische Verlängerung</Label>
              <Select
                value={String(form.renewalMonths)}
                onValueChange={(v) => v && set({ renewalMonths: Number(v) })}
                items={renewals}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {renewals.map((r) => (
                    <SelectItem key={r.value} value={r.value}>
                      {r.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {errors.renewalMonths && (
                <p className="text-xs text-destructive">
                  {errors.renewalMonths}
                </p>
              )}
            </FieldScope>
            <div className="space-y-1.5">
              <Label htmlFor="notice-period">Kündigungsfrist</Label>
              <div className="flex gap-2">
                <Input
                  id="notice-period"
                  type="number"
                  min={0}
                  max={365}
                  value={form.noticePeriod}
                  onChange={(e) =>
                    set({ noticePeriod: Number(e.target.value) || 0 })
                  }
                  className="w-20"
                />
                <Select
                  value={form.noticeUnit}
                  onValueChange={(v) =>
                    v &&
                    set({ noticeUnit: v as ContractTermsInput["noticeUnit"] })
                  }
                  items={units}
                >
                  <SelectTrigger className="flex-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {units.map((u) => (
                      <SelectItem key={u.value} value={u.value}>
                        {u.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <p className="text-xs text-muted-foreground">zum Laufzeitende</p>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="reminder-days">Erinnerung</Label>
              <div className="flex items-center gap-2">
                <Input
                  id="reminder-days"
                  type="number"
                  min={0}
                  max={365}
                  value={form.reminderDays}
                  onChange={(e) =>
                    set({ reminderDays: Number(e.target.value) || 0 })
                  }
                  className="w-20"
                />
                <span className="text-sm text-muted-foreground">
                  Tage vor der Frist
                </span>
              </div>
            </div>
            <div className="space-y-1.5 sm:col-span-2">
              <Label htmlFor="terms-note">Notiz</Label>
              <Textarea
                id="terms-note"
                rows={2}
                maxLength={2000}
                value={form.note}
                onChange={(e) => set({ note: e.target.value })}
                placeholder="z. B. Kündigung nur schriftlich per Einschreiben"
              />
            </div>
          </form>
          <DialogFooter className="sm:justify-between">
            <div className="flex gap-2">
              {terms && (
                <Button
                  type="button"
                  variant="ghost"
                  disabled={busy}
                  onClick={() =>
                    act(
                      () => deleteContractTerms(documentId),
                      "Laufzeit entfernt."
                    )
                  }
                >
                  Entfernen
                </Button>
              )}
              {terms && terms.status !== "ended" && (
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    act(
                      () =>
                        setContractCancelled(
                          documentId,
                          terms.status === "active"
                        ),
                      terms.status === "active"
                        ? "Als gekündigt markiert."
                        : "Kündigung zurückgenommen."
                    )
                  }
                >
                  {terms.status === "active"
                    ? "Als gekündigt markieren"
                    : "Kündigung zurücknehmen"}
                </Button>
              )}
            </div>
            <Button type="submit" form="contract-terms" disabled={busy}>
              {busy && <Spinner />} Speichern
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Anstehende Kündigungsfristen und Vertragsenden für die Dokumentenliste. */
export function UpcomingContracts({
  items,
  today,
}: {
  items: ContractTerms[]
  today: string
}) {
  const horizon = plusDays(today, 90)
  const upcoming = items.filter((t) => {
    const date =
      t.status === "cancelled" ? t.endDate : (t.noticeDeadline ?? t.endDate)
    return date && date <= horizon
  })
  if (upcoming.length === 0) return null
  return (
    <div className="rounded-xl border bg-card">
      <div className="flex items-center gap-2 border-b px-4 py-2.5 text-sm font-medium">
        <CalendarClockIcon
          className="size-4 text-muted-foreground"
          aria-hidden
        />
        Anstehende Vertragsfristen
      </div>
      <ul className="divide-y">
        {upcoming.map((t) => (
          <li key={t.documentId}>
            <Link
              href={`/documents/${t.documentId}`}
              className="flex items-center gap-3 px-4 py-2.5 text-sm hover:bg-muted/40"
            >
              <span className="min-w-0 flex-1 truncate">
                <span className="font-medium">{t.document}</span>
                {t.customer && (
                  <span className="text-muted-foreground"> · {t.customer}</span>
                )}
              </span>
              <ContractTermsBadge terms={t} today={today} />
            </Link>
          </li>
        ))}
      </ul>
    </div>
  )
}
