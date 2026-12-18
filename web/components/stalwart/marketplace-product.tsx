"use client"

import {
  HardDriveIcon,
  InfoIcon,
  MailIcon,
  ShoppingCartIcon,
} from "lucide-react"
import { useState } from "react"

import { IconTip } from "@/components/icon-tip"
import { OptionSelect } from "@/components/option-select"
import { MailDetailFields } from "@/components/stalwart/mail-details-sheet"
import { storageInterval } from "@/components/stalwart/mail-storage-checkout"
import {
  formatMB,
  mailboxBillingCycles,
  packageBillingPeriodNote,
} from "@/components/stalwart/mailbox-cells"
import {
  packageTypes,
  type Offer,
} from "@/components/stalwart/marketplace-shared"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"
import { cn } from "@/lib/utils"

export function MarketplaceProduct({
  tariffs,
  cartIds,
  canAdd,
  onAdd,
}: {
  tariffs: Offer[]
  cartIds: string[]
  canAdd: boolean
  onAdd: (offer: Offer) => void
}) {
  const [picked, setPicked] = useState("")
  const offer = tariffs.find(({ id }) => id === picked) ?? tariffs[0]
  const quantity = cartIds.filter((id) => id === offer.id).length
  const mailbox = offer.kind === "mailbox"
  const Icon = mailbox ? MailIcon : HardDriveIcon
  const taxNote = priceTaxNote(offer.taxRegime, offer.taxCents)

  return (
    <li className="flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card shadow-xs hover:shadow-sm motion-safe:transition-shadow">
      <div
        className={cn(
          "flex min-h-28 flex-wrap items-center justify-between gap-3 border-b px-5 py-4",
          mailbox
            ? "border-border bg-muted/80 text-foreground dark:bg-foreground/40 dark:text-muted-foreground"
            : "border-border bg-muted/80 text-foreground dark:bg-foreground/40 dark:text-muted-foreground"
        )}
      >
        <div className="grid size-11 shrink-0 place-items-center rounded-xl border border-current/15 bg-background/60">
          <Icon aria-hidden className="size-5" />
        </div>
        <div className="text-right">
          <div className="text-[0.6875rem] font-medium">
            {packageTypes[offer.kind]}
          </div>
          <p className="text-3xl leading-tight font-semibold tracking-tight tabular-nums">
            {mailbox ? "" : "+"}
            {formatMB(offer.quotaMb)}
          </p>
        </div>
      </div>
      <div className="flex flex-1 flex-col gap-4 p-4 sm:p-5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 space-y-1.5">
            <h2 className="text-base leading-snug font-semibold wrap-anywhere">
              {offer.name}
            </h2>
            {mailbox && (
              <p className="text-sm text-muted-foreground">
                {offer.mailboxCount}{" "}
                {offer.mailboxCount === 1 ? "Postfachplatz" : "Postfachplätze"}
              </p>
            )}
          </div>
          <MarketplacePackageDetails offer={offer} />
        </div>
        {offer.description && (
          <p className="line-clamp-2 text-sm wrap-anywhere text-muted-foreground">
            {offer.description}
          </p>
        )}
      </div>
      <div className="space-y-3 border-t p-4 sm:px-5 sm:pb-5">
        {tariffs.length > 1 && (
          <OptionSelect
            aria-label="Abrechnungsrhythmus"
            className="w-full"
            value={offer.id}
            onValueChange={setPicked}
          >
            {tariffs.map((tariff) => (
              <option key={tariff.id} value={tariff.id}>
                {mailboxBillingCycles[tariff.billingCycle]}
              </option>
            ))}
          </OptionSelect>
        )}
        <div>
          <p className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <span className="text-2xl font-semibold tracking-tight tabular-nums">
              {formatCents(offer.displayCents)}
            </span>
            <span className="text-sm text-muted-foreground">
              {storageInterval[offer.billingCycle]}
            </span>
          </p>
          {taxNote && (
            <p className="text-xs text-muted-foreground">{taxNote}</p>
          )}
        </div>
        <Button
          className="w-full"
          disabled={!canAdd}
          onClick={() => onAdd(offer)}
          aria-label={`${offer.name} · ${mailboxBillingCycles[offer.billingCycle]} in den Warenkorb legen`}
        >
          <ShoppingCartIcon aria-hidden /> In den Warenkorb
          {quantity > 0 && (
            <span
              className="rounded-sm bg-primary-foreground/15 px-1.5 text-xs tabular-nums"
              aria-label={`${quantity} im Warenkorb`}
            >
              {quantity}
            </span>
          )}
        </Button>
      </div>
    </li>
  )
}

function MarketplacePackageDetails({ offer }: { offer: Offer }) {
  const taxNote = priceTaxNote(offer.taxRegime, offer.taxCents)
  const fields: [string, React.ReactNode][] = [
    [
      offer.kind === "mailbox" ? "Gesamtspeicher" : "Zusätzlicher Speicher",
      formatMB(offer.quotaMb),
    ],
    [
      "Tarif",
      `${formatCents(offer.displayCents)} ${storageInterval[offer.billingCycle]}`,
    ],
  ]
  if (offer.kind === "mailbox")
    fields.unshift(["Postfachplätze", offer.mailboxCount])
  if (offer.unit) fields.push(["Einheit", offer.unit])
  if (taxNote) fields.push(["Steuerausweis", taxNote])

  return (
    <Dialog>
      <IconTip label={`Details für ${offer.name}`}>
        <DialogTrigger
          render={<Button type="button" variant="ghost" size="icon-sm" />}
        >
          <InfoIcon aria-hidden />
        </DialogTrigger>
      </IconTip>
      <DialogContent className="max-h-[85dvh] overflow-y-auto p-5 sm:max-w-lg sm:p-6">
        <DialogHeader className="pr-8">
          <DialogTitle className="wrap-anywhere">{offer.name}</DialogTitle>
          <DialogDescription>{packageTypes[offer.kind]}</DialogDescription>
        </DialogHeader>
        {offer.description && (
          <p className="text-sm wrap-anywhere whitespace-pre-wrap">
            {offer.description}
          </p>
        )}
        <MailDetailFields title="Leistung und Preis" fields={fields} />
        <section className="space-y-2 text-sm">
          <h3 className="font-medium">Abrechnung und Zuweisung</h3>
          <p className="text-muted-foreground">
            {packageBillingPeriodNote[offer.billingCycle]}
          </p>
          <p className="text-muted-foreground">
            {offer.kind === "mailbox"
              ? "Nach Zahlung kannst du freie Plätze bestehenden Postfächern zuweisen oder neue Postfächer anlegen."
              : "Nach Zahlung kannst du den zusätzlichen Speicher einem geeigneten Postfach zuweisen."}
          </p>
        </section>
      </DialogContent>
    </Dialog>
  )
}
