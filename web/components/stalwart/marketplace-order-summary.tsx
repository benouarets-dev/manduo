import Link from "next/link"

import { storageInterval } from "@/components/stalwart/mail-storage-checkout"
import {
  firstPaymentTotal,
  type CartQuote,
  type CreditQuote,
} from "@/components/stalwart/marketplace-shared"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"

/** Zahlungsart, wenn nur Druckguthaben im Warenkorb liegt. */
export function CreditPayment({ quote }: { quote: CreditQuote }) {
  return (
    <div className="space-y-2 text-sm">
      <p>
        {quote.payment === "card"
          ? `Die Rechnung wird von deiner Karte •••• ${quote.cardLastFour} abgebucht.`
          : quote.payment === "sepa"
            ? "Du zahlst die Rechnung per Überweisung innerhalb von 7 Tagen."
            : "Für dieses Konto ist keine Zahlungsmethode hinterlegt."}
      </p>
      {quote.payment === "missing" && (
        <p className="text-muted-foreground">
          Hinterlege zuerst unter{" "}
          <Link
            href="/billing/payment-method"
            className="font-medium underline underline-offset-4"
          >
            Zahlungsmethode
          </Link>{" "}
          eine Karte.
        </p>
      )}
      <p className="text-muted-foreground">
        Das Guthaben wird nach Zahlungseingang gutgeschrieben.
      </p>
    </div>
  )
}

export function MarketplaceOrderSummary({ quote }: { quote: CartQuote }) {
  const { quotes } = quote
  const credits = quote.creditQuotes ?? []
  const total = firstPaymentTotal(quote)
  return (
    <div>
      <ul className="divide-y">
        {quotes.map((quote, index) => {
          const firstTaxNote = priceTaxNote(
            quote.firstTaxRegime,
            quote.firstTaxCents
          )
          const renewalTaxNote = priceTaxNote(quote.taxRegime, quote.taxCents)
          return (
            <li key={`${quote.id}-${index}`} className="space-y-2 py-3 text-sm">
              <p className="font-medium break-words">{quote.name}</p>
              <dl className="space-y-1">
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">
                    Erste Rechnung · {formatDate(quote.startOn)}
                    {firstTaxNote && (
                      <span className="block text-xs">{firstTaxNote}</span>
                    )}
                  </dt>
                  <dd className="text-right font-medium tabular-nums">
                    {formatCents(quote.firstGrossCents)}
                  </dd>
                </div>
                {quote.renewsOn && (
                  <div className="flex justify-between gap-3 text-xs text-muted-foreground">
                    <dt>Ab {formatDate(quote.renewsOn)}</dt>
                    <dd className="text-right">
                      {formatCents(quote.fullGrossCents)}{" "}
                      {storageInterval[quote.billingCycle]}
                      {renewalTaxNote && (
                        <span className="block">{renewalTaxNote}</span>
                      )}
                    </dd>
                  </div>
                )}
              </dl>
            </li>
          )
        })}
        {credits.map((credit, index) => {
          const taxNote = priceTaxNote(credit.taxRegime, credit.taxCents)
          return (
            <li
              key={`credit-${credit.packId}-${index}`}
              className="space-y-2 py-3 text-sm"
            >
              <p className="font-medium break-words">{credit.name}</p>
              <dl>
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">
                    Rechnung · {formatDate(credit.date)} ·{" "}
                    {formatCents(credit.creditCents)} Guthaben
                    {taxNote && (
                      <span className="block text-xs">{taxNote}</span>
                    )}
                  </dt>
                  <dd className="text-right font-medium tabular-nums">
                    {formatCents(credit.grossCents)}
                  </dd>
                </div>
              </dl>
            </li>
          )
        })}
      </ul>
      <div className="flex justify-between gap-3 border-t pt-3 text-sm font-semibold">
        <span>Summe der Erstbeträge</span>
        <span className="tabular-nums">{formatCents(total)}</span>
      </div>
    </div>
  )
}
