"use client"

import { HardDriveIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import { MailCartSummary } from "@/components/stalwart/mail-cart"
import { storageInterval } from "@/components/stalwart/mail-storage-checkout"
import { formatMB } from "@/components/stalwart/mailbox-cells"
import { requestMailboxStorage } from "@/components/stalwart/portal-mail-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import type { MailRowDialogControls } from "@/components/stalwart/mail-row-actions"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { Schemas } from "@/lib/api"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"

const emptyCatalog: Record<
  Exclude<Schemas["PortalMailStorage"]["availability"], "available">,
  string
> = {
  disconnected: "Für dieses Kundenportal ist kein Mailserver verbunden.",
  externally_billed:
    "Die Abrechnung läuft über sevDesk. Speichererweiterungen können über die Verwaltung gebucht werden.",
  no_offers:
    "Für dieses Kundenportal ist noch kein buchbares Speicherpaket hinterlegt.",
}

function mailboxBlocker(
  mailbox: Schemas["StalwartMailbox"]
): string | undefined {
  if (mailbox.status !== "active") return "Postfach nicht aktiv"
  if (mailbox.quotaMb <= 0) return "Kein Speicherlimit gemeldet"
}

export function StorageCart({
  mailboxes,
  storage,
  rowDialog,
}: {
  mailboxes: Schemas["StalwartMailbox"][]
  storage: Schemas["PortalMailStorage"]
  rowDialog?: MailRowDialogControls
}) {
  const router = useRouter()
  const id = useId()
  const [open, setOpen] = useState(false)
  const [mailboxId, setMailboxId] = useState("")
  const [packageId, setPackageId] = useState("")
  const [error, setError] = useState("")
  const [pending, start] = useTransition()

  const label = "Speicher anfragen"
  const mailbox = mailboxes.find((item) => item.id === mailboxId)
  const offer = storage.offers.find((item) => item.id === packageId)
  const blocker =
    storage.availability !== "available"
      ? emptyCatalog[storage.availability]
      : mailbox
        ? mailboxBlocker(mailbox)
        : undefined

  function changeOpen(value: boolean) {
    if (pending) return
    setOpen(value)
    const availableMailboxes = mailboxes.filter((item) => !mailboxBlocker(item))
    setMailboxId(
      (mailboxes.length === 1
        ? mailboxes[0]
        : availableMailboxes.length === 1
          ? availableMailboxes[0]
          : undefined
      )?.id ?? ""
    )
    setPackageId("")
    setError("")
  }

  function next() {
    if (!offer || !mailbox || blocker) return
    start(async () => {
      setError("")
      const result = await requestMailboxStorage(mailbox.id, offer.id)
      if (!result.ok) {
        setError(result.error)
        return
      }
      setOpen(false)
      toast.success("Speicheranfrage eingereicht.")
      router.refresh()
    })
  }

  return (
    <Dialog handle={rowDialog?.handle} open={open} onOpenChange={changeOpen}>
      {!rowDialog && (
        <DialogTrigger render={<Button variant="outline" />}>
          <HardDriveIcon aria-hidden />
          {label}
        </DialogTrigger>
      )}
      <DialogContent finalFocus={rowDialog?.finalFocus} className="max-h-[90dvh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{label}</DialogTitle>
          <DialogDescription>
            Wähle ein Speicherpaket für deine Anfrage.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
          <div className="min-w-0 space-y-4">
            {mailboxes.length > 1 ? (
              <div className="space-y-2">
                <Label htmlFor={`${id}-mailbox`}>Postfach</Label>
                <Select
                  value={mailboxId}
                  onValueChange={(value) => {
                    setMailboxId(value ?? "")
                    setError("")
                  }}
                >
                  <SelectTrigger id={`${id}-mailbox`} className="w-full">
                    <SelectValue placeholder="Postfach auswählen" />
                  </SelectTrigger>
                  <SelectContent>
                    {mailboxes.map((option) => {
                      const reason = mailboxBlocker(option)
                      return (
                        <SelectItem value={option.id} key={option.id}>
                          {option.email}
                          {reason ? ` · ${reason}` : ""}
                        </SelectItem>
                      )
                    })}
                  </SelectContent>
                </Select>
              </div>
            ) : (
              mailbox && (
                <div>
                  <p className="text-xs text-muted-foreground">Postfach</p>
                  <p className="text-sm font-medium break-words">
                    {mailbox.email}
                  </p>
                </div>
              )
            )}
            {blocker || !mailboxes.length ? (
              <p className="rounded-lg border p-3 text-sm text-muted-foreground">
                {blocker ||
                  "Deinem Kundenkonto ist kein passendes Postfach zugeordnet."}
              </p>
            ) : (
              <fieldset className="space-y-2">
                <legend className="mb-2 text-sm font-medium">
                  Speicherpaket
                </legend>
                {storage.offers.map((item) => (
                  <label
                    key={item.id}
                    className="flex cursor-pointer items-start gap-3 rounded-lg border bg-card px-3 py-2.5 hover:bg-muted/40 has-checked:border-primary has-checked:bg-primary/5"
                  >
                    <input
                      type="radio"
                      name={`${id}-package`}
                      checked={packageId === item.id}
                      onChange={() => {
                        setPackageId(item.id)
                        setError("")
                      }}
                      className="mt-1 accent-primary"
                    />
                    <span className="flex min-w-0 flex-1 flex-wrap justify-between gap-x-3 gap-y-1 text-sm">
                      <span className="min-w-0 break-words">
                        <strong className="font-medium">{item.name}</strong>
                        <span className="block text-xs text-muted-foreground">
                          +{formatMB(item.quotaMb)}
                        </span>
                      </span>
                      <span className="text-right tabular-nums">
                        {formatCents(item.displayCents)}
                        <span className="block text-xs text-muted-foreground">
                          {storageInterval[item.billingCycle]}
                          {priceTaxNote(item.taxRegime, item.taxCents) && (
                            <>
                              {" "}
                              · {priceTaxNote(item.taxRegime, item.taxCents)}
                            </>
                          )}
                        </span>
                      </span>
                    </span>
                  </label>
                ))}
              </fieldset>
            )}
          </div>
          <MailCartSummary
            item={blocker ? undefined : offer?.name}
            detail={
              offer &&
              mailbox && (
                <>
                  {mailbox.email} · +{formatMB(offer.quotaMb)}
                </>
              )
            }
          >
            {offer && (
              <>
                <div className="flex justify-between gap-3 text-sm">
                  <span>Tarif</span>
                  <span className="text-right font-medium">
                    {formatCents(offer.displayCents)}{" "}
                    {storageInterval[offer.billingCycle]}
                  </span>
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setPackageId("")
                    setError("")
                  }}
                >
                  Position entfernen
                </Button>
              </>
            )}
          </MailCartSummary>
        </div>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button
            disabled={pending || !mailbox || !offer || !!blocker}
            onClick={next}
          >
            Anfrage senden
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
