"use client"

import { useRouter } from "next/navigation"
import Link from "next/link"
import { useState, type FormEvent } from "react"
import { toast } from "sonner"

import { OptionSelect } from "@/components/option-select"
import { saveMailboxPackage } from "@/components/stalwart/actions"
import { mailboxBillingCycles, packageBillingPeriodNote } from "@/components/stalwart/mailbox-cells"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { DateInput } from "@/components/ui/date-input"
import { Label } from "@/components/ui/label"
import type {
  StalwartMailbox,
  StalwartMailboxPackageInput,
  StalwartPackage,
} from "@/lib/api"

export function MailboxPackageDialog({
  mailbox,
  packages,
  onClose,
}: {
  mailbox: StalwartMailbox
  packages: StalwartPackage[]
  onClose: () => void
}) {
  const router = useRouter()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const [selected, setSelected] = useState(mailbox.package?.packageId ?? "")

  async function save(input: StalwartMailboxPackageInput | null) {
    if (!mailbox.customerId) return
    setError("")
    setPending(true)
    try {
      const result = await saveMailboxPackage(
        mailbox.id,
        mailbox.customerId,
        input
      )
      if (!result.ok) {
        setError(result.error)
        return
      }
      toast.success(
        input ? "Postfachpaket gespeichert." : "Paketzuordnung gelöst."
      )
      onClose()
      router.refresh()
    } finally {
      setPending(false)
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    void save({
      packageId: selected,
      startsOn: String(values.get("startsOn") ?? ""),
      endsOn: String(values.get("endsOn") ?? "") || null,
      nextPaymentOn: String(values.get("nextPaymentOn") ?? "") || null,
    })
  }

  const eligiblePackages = packages.filter(
    (p) => p.service === "E-Mail" && p.kind === "mailbox" && p.mailboxCount > 0
  )
  const selectedPackage = eligiblePackages.find((item) => item.id === selected)
  return (
    <Dialog open onOpenChange={(open) => !open && !pending && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Paket und Laufzeit</DialogTitle>
          <DialogDescription>{mailbox.email}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="mailbox-package">Postfachpaket</Label>
            <OptionSelect
              id="mailbox-package"
              value={selected}
              onValueChange={(value) => setSelected(value)}
              required
            >
              <option value="">Paket auswählen</option>
              {eligiblePackages.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} · {mailboxBillingCycles[p.billingCycle]}
                </option>
              ))}
            </OptionSelect>
            {eligiblePackages.length === 0 ? (
              <Link
                href="/packages"
                className="text-xs text-kumo-link hover:underline"
              >
                Postfachpakete anlegen
              </Link>
            ) : (
              <p className="text-xs text-muted-foreground">
                Manduo nutzt zuerst einen freien Platz in einem vorhandenen
                Kundenpaket. Ist keiner frei, wird ein Kundenpaket hinzugefügt.
                {selectedPackage && <> {packageBillingPeriodNote[selectedPackage.billingCycle]}</>}
              </p>
            )}
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="mailbox-start">Vertragsbeginn</Label>
              <DateInput
                id="mailbox-start"
                name="startsOn"
                defaultValue={mailbox.package?.startsOn ?? ""}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="mailbox-end">Vertragsende</Label>
              <DateInput
                id="mailbox-end"
                name="endsOn"
                defaultValue={mailbox.package?.endsOn ?? ""}
              />
              <p className="text-xs text-muted-foreground">
                Leer lassen für eine unbefristete Laufzeit.
              </p>
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="mailbox-due">Manuelle Fälligkeit</Label>
            <DateInput
              id="mailbox-due"
              name="nextPaymentOn"
              defaultValue={mailbox.package?.nextPaymentOn ?? ""}
            />
            <p className="text-xs text-muted-foreground">
              Bei automatischer Abrechnung ergibt sich die Fälligkeit aus
              Vertragsbeginn und Zahlungsziel.
            </p>
          </div>
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            {mailbox.package && (
              <Button
                type="button"
                variant="ghost"
                disabled={pending}
                onClick={() => void save(null)}
              >
                Zuordnung lösen
              </Button>
            )}
            <Button
              type="submit"
              disabled={
                !eligiblePackages.some((p) => p.id === selected) || pending
              }
            >
              Speichern
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
