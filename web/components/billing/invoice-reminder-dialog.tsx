"use client"

import { useId, useState } from "react"

import { ActionForm, SubmitButton } from "@/components/action-form"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Switch } from "@/components/ui/switch"

import { createInvoiceReminder } from "./actions"

export function InvoiceReminderDialog({
  invoiceId,
  invoiceNumber,
  level,
  label,
  canAddDefaultCharge,
}: {
  invoiceId: string
  invoiceNumber: string
  level: number
  label: string
  canAddDefaultCharge: boolean
}) {
  const [open, setOpen] = useState(false)
  const [includeDefaultCharge, setIncludeDefaultCharge] = useState(false)
  const switchId = useId()
  const hintId = useId()

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (next) setIncludeDefaultCharge(false)
        setOpen(next)
      }}
    >
      <DialogTrigger render={<Button size="sm" />}>
        {label} erstellen
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{label} erstellen</DialogTitle>
          <DialogDescription>
            Manduo erstellt ein PDF zur Rechnung {invoiceNumber}. Du kannst es
            anschließend herunterladen.
          </DialogDescription>
        </DialogHeader>
        <ActionForm
          action={createInvoiceReminder.bind(null, invoiceId, level)}
          onSuccess={() => setOpen(false)}
          submit="PDF erstellen"
          footer={
            <DialogFooter>
              <DialogClose render={<Button type="button" variant="outline" />}>
                Abbrechen
              </DialogClose>
              <SubmitButton pendingLabel="Wird erstellt …">
                PDF erstellen
              </SubmitButton>
            </DialogFooter>
          }
        >
          {canAddDefaultCharge && (
            <div className="flex items-center gap-4 rounded-lg border p-3">
              <div className="flex-1">
                <label
                  id={`${switchId}-label`}
                  htmlFor={switchId}
                  className="font-medium"
                >
                  Verzugspauschale von 40,00 € hinzufügen
                </label>
                <p id={hintId} className="mt-1 text-xs text-muted-foreground">
                  Aktiviere den Schalter, wenn der Geschäftskunde bereits im
                  Zahlungsverzug ist (§ 288 Abs. 5 BGB).
                </p>
              </div>
              <Switch
                id={switchId}
                aria-labelledby={`${switchId}-label`}
                aria-describedby={hintId}
                checked={includeDefaultCharge}
                onCheckedChange={setIncludeDefaultCharge}
              />
              <input
                type="hidden"
                name="includeDefaultCharge"
                value={String(includeDefaultCharge)}
              />
            </div>
          )}
        </ActionForm>
      </DialogContent>
    </Dialog>
  )
}
