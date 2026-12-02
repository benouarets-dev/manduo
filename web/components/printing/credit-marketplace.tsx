"use client"

import { CoinsIcon, ShoppingCartIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import type { PrintCreditOffer } from "@/lib/api"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"

/** Kategorie der Guthabenpakete im Marktplatz. */
export const PRINT_CREDIT_CATEGORY = "print_credit"

/** Warenkorb-Eintrag eines Guthabenpakets (Mail-Pakete stehen ohne Präfix im Warenkorb). */
export const creditCartId = (packId: string) => `credit:${packId}`

/** Druckguthaben als Produktkarte im Marktplatz, gekauft über den gemeinsamen Warenkorb. */
export function CreditProduct({
  offer,
  quantity,
  canAdd,
  onAdd,
}: {
  offer: PrintCreditOffer
  quantity: number
  canAdd: boolean
  onAdd: () => void
}) {
  const taxNote = priceTaxNote(offer.taxRegime, offer.taxCents)
  const bonus = offer.creditCents - offer.priceCents

  return (
    <li className="flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card shadow-xs hover:shadow-sm motion-safe:transition-shadow">
      <div className="flex min-h-28 flex-wrap items-center justify-between gap-3 border-b border-violet-500/15 bg-violet-50/80 px-5 py-4 text-violet-800 dark:bg-violet-950/40 dark:text-violet-200">
        <div className="grid size-11 shrink-0 place-items-center rounded-xl border border-current/15 bg-background/60">
          <CoinsIcon aria-hidden className="size-5" />
        </div>
        <div className="text-right">
          <div className="text-[0.6875rem] font-medium">Druckguthaben</div>
          <p className="text-3xl leading-tight font-semibold tracking-tight tabular-nums">
            {formatCents(offer.creditCents)}
          </p>
        </div>
      </div>
      <div className="flex flex-1 flex-col gap-1.5 p-4 sm:p-5">
        <h2 className="text-base leading-snug font-semibold wrap-anywhere">
          {offer.name}
        </h2>
        <p className="text-sm text-muted-foreground">
          Für den Druckservice: Jeder Brief wird nach Seiten, Umschlag und Porto
          abgebucht.
          {bonus > 0 && ` Inklusive ${formatCents(bonus)} Bonus.`}
        </p>
      </div>
      <div className="space-y-3 border-t p-4 sm:px-5 sm:pb-5">
        <div>
          <p className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <span className="text-2xl font-semibold tracking-tight tabular-nums">
              {formatCents(offer.grossCents)}
            </span>
            <span className="text-sm text-muted-foreground">einmalig</span>
          </p>
          {taxNote && (
            <p className="text-xs text-muted-foreground">{taxNote}</p>
          )}
        </div>
        <Button
          className="w-full"
          disabled={!canAdd}
          onClick={onAdd}
          aria-label={`${offer.name} in den Warenkorb legen`}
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
