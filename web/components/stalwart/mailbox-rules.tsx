"use client"

import { FieldScope } from "@/components/ui/field-scope"
import * as React from "react"
import { toast } from "sonner"

import { useRowDialog } from "@/components/row-dialogs"
import {
  getMailboxRules,
  saveMailboxRules,
} from "@/components/stalwart/actions"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import type { MailRules } from "@/lib/api"

const empty: MailRules = {
  vacation: { enabled: false, subject: "", text: "", fromDate: "", toDate: "" },
  forward: { enabled: false, to: [], keepCopy: true },
}

/** Abwesenheitsnotiz und Weiterleitung eines Postfachs, geöffnet aus dem Zeilenmenü. */
export function MailboxRulesDialog({
  id,
  email,
}: {
  id: string
  email: string
}) {
  const row = useRowDialog("rules")
  const open = row?.open ?? false
  const [rules, setRules] = React.useState<MailRules | null>(null)
  const [forwardTo, setForwardTo] = React.useState("")
  const [busy, setBusy] = React.useState(false)
  const loaded = React.useRef(false)

  React.useEffect(() => {
    if (!open) {
      loaded.current = false
      return
    }
    if (loaded.current) return
    loaded.current = true
    void getMailboxRules(id).then((res) => {
      const r = res ?? empty
      setRules(r)
      setForwardTo(r.forward.to.join("\n"))
    })
  }, [open, id])

  if (!row) return null
  const setVacation = (patch: Partial<MailRules["vacation"]>) =>
    setRules((r) => r && { ...r, vacation: { ...r.vacation, ...patch } })
  const setForward = (patch: Partial<MailRules["forward"]>) =>
    setRules((r) => r && { ...r, forward: { ...r.forward, ...patch } })

  async function save() {
    if (!rules) return
    setBusy(true)
    const res = await saveMailboxRules(id, {
      ...rules,
      forward: {
        ...rules.forward,
        to: forwardTo
          .split(/[\s,;]+/)
          .map((a) => a.trim())
          .filter(Boolean),
      },
    })
    setBusy(false)
    if (!res.ok) {
      toast.error(res.error || "Das hat nicht funktioniert.")
      return
    }
    toast.success("Regeln in Stalwart gespeichert.")
    row?.onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={row.onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Abwesenheit und Weiterleitung</DialogTitle>
          <DialogDescription>
            Für {email}. Manduo schreibt die Regeln als Sieve-Skript in das
            Postfach; eigene Sieve-Filter des Postfachs werden dabei
            deaktiviert.
          </DialogDescription>
        </DialogHeader>
        {!rules ? (
          <div className="flex justify-center py-8">
            <Spinner />
          </div>
        ) : (
          <div className="space-y-5">
            <section className="space-y-3">
              <label className="flex items-center justify-between gap-4">
                <span className="text-sm font-medium">Abwesenheitsnotiz</span>
                <Switch
                  checked={rules.vacation.enabled}
                  onCheckedChange={(v) => setVacation({ enabled: v === true })}
                />
              </label>
              {rules.vacation.enabled && (
                <div className="grid gap-3 sm:grid-cols-2">
                  <FieldScope className="space-y-1.5">
                    <Label>Von</Label>
                    <DateInput
                      value={rules.vacation.fromDate}
                      onValueChange={(v) => setVacation({ fromDate: v })}
                      placeholder="Ab sofort"
                    />
                  </FieldScope>
                  <FieldScope className="space-y-1.5">
                    <Label>Bis</Label>
                    <DateInput
                      value={rules.vacation.toDate}
                      onValueChange={(v) => setVacation({ toDate: v })}
                      placeholder="Offen"
                    />
                  </FieldScope>
                  <div className="space-y-1.5 sm:col-span-2">
                    <Label htmlFor={`vacation-subject-${id}`}>Betreff</Label>
                    <Input
                      id={`vacation-subject-${id}`}
                      maxLength={200}
                      value={rules.vacation.subject}
                      onChange={(e) => setVacation({ subject: e.target.value })}
                      placeholder="Abwesenheitsnotiz"
                    />
                  </div>
                  <div className="space-y-1.5 sm:col-span-2">
                    <Label htmlFor={`vacation-text-${id}`}>Text</Label>
                    <Textarea
                      id={`vacation-text-${id}`}
                      rows={4}
                      maxLength={4000}
                      value={rules.vacation.text}
                      onChange={(e) => setVacation({ text: e.target.value })}
                      placeholder="Vielen Dank für Ihre Nachricht. Ich bin bis … nicht im Büro."
                    />
                    <p className="text-xs text-muted-foreground">
                      Jeder Absender bekommt die Notiz höchstens einmal am Tag.
                    </p>
                  </div>
                </div>
              )}
            </section>
            <section className="space-y-3 pt-2">
              <label className="flex items-center justify-between gap-4">
                <span className="text-sm font-medium">Weiterleitung</span>
                <Switch
                  checked={rules.forward.enabled}
                  onCheckedChange={(v) => setForward({ enabled: v === true })}
                />
              </label>
              {rules.forward.enabled && (
                <div className="space-y-3">
                  <div className="space-y-1.5">
                    <Label htmlFor={`forward-to-${id}`}>Weiterleiten an</Label>
                    <Textarea
                      id={`forward-to-${id}`}
                      rows={2}
                      value={forwardTo}
                      onChange={(e) => setForwardTo(e.target.value)}
                      placeholder="kollegin@example.de"
                    />
                    <p className="text-xs text-muted-foreground">
                      Eine Adresse je Zeile, höchstens fünf.
                    </p>
                  </div>
                  <label className="flex items-center gap-2.5 text-sm">
                    <Checkbox
                      checked={rules.forward.keepCopy}
                      onCheckedChange={(v) =>
                        setForward({ keepCopy: v === true })
                      }
                    />
                    Kopie im Postfach behalten
                  </label>
                </div>
              )}
            </section>
          </div>
        )}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => row.onOpenChange(false)}
          >
            Abbrechen
          </Button>
          <Button onClick={save} disabled={busy || !rules}>
            {busy && <Spinner />} Speichern
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
