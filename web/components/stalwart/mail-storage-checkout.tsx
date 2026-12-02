import Link from "next/link"

import { MailCartSummary } from "@/components/stalwart/mail-cart"
import { formatMB } from "@/components/stalwart/mailbox-cells"
import type { Schemas } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"

export const storageInterval: Record<
  Schemas["MailboxStorageOffer"]["billingCycle"],
  string
> = {
  monthly: "pro Monat",
  yearly: "pro Jahr",
  one_time: "einmalig",
}

export function MailStorageCheckout({
  email,
  quote,
  canSeeBilling,
}: {
  email?: string
  quote: Schemas["MailboxStorageQuote"]
  canSeeBilling: boolean
}) {
  const firstTaxNote = priceTaxNote(quote.firstTaxRegime, quote.firstTaxCents)
  const renewalTaxNote = priceTaxNote(quote.taxRegime, quote.taxCents)
  return (
    <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <MailCheckoutPayment quote={quote} canSeeBilling={canSeeBilling} />
      <MailCartSummary
        item={quote.name}
        detail={
          <>
            {email && <>{email} · </>}
            {quote.kind === "mailbox"
              ? `${quote.mailboxCount} ${quote.mailboxCount === 1 ? "Postfachplatz" : "Postfachplätze"} · ${formatMB(quote.quotaMb)}`
              : `+${formatMB(quote.quotaMb)} Speicher`}
          </>
        }
      >
        <dl className="space-y-3 text-sm">
          {quote.renewsOn && (
            <div className="flex items-start justify-between gap-3 text-muted-foreground">
              <dt>Ab {formatDate(quote.renewsOn)}</dt>
              <dd className="text-right">
                {formatCents(quote.fullGrossCents)}{" "}
                {storageInterval[quote.billingCycle]}
                {renewalTaxNote && (
                  <span className="block text-xs">{renewalTaxNote}</span>
                )}
              </dd>
            </div>
          )}
          <div className="flex items-start justify-between gap-3">
            <dt>
              Erste Rechnung{" "}
              <span className="block text-xs text-muted-foreground">
                Ab {formatDate(quote.startOn)}
                {firstTaxNote && <span className="block">{firstTaxNote}</span>}
              </span>
            </dt>
            <dd className="font-semibold tabular-nums">
              {formatCents(quote.firstGrossCents)}
            </dd>
          </div>
        </dl>
      </MailCartSummary>
    </div>
  )
}

export function MailCheckoutPayment({
  quote,
  canSeeBilling,
  marketplace = false,
  embedded = false,
}: {
  quote: Schemas["MailboxStorageQuote"]
  canSeeBilling: boolean
  marketplace?: boolean
  embedded?: boolean
}) {
  const payment =
    quote.payment === "card"
      ? `Karte •••• ${quote.cardLastFour}`
      : quote.payment === "sepa"
        ? "SEPA-Überweisung"
        : "Keine Zahlungsmethode hinterlegt"

  return (
    <section
      className={
        embedded
          ? "space-y-3"
          : "space-y-3 rounded-xl border bg-background p-4 sm:p-5"
      }
    >
      {!embedded && <h3 className="text-sm font-semibold">Zahlungsart</h3>}
      <p className="text-sm">{payment}</p>
      {quote.payment === "missing" ? (
        <p className="text-sm text-muted-foreground">
          {canSeeBilling ? (
            <>
              Hinterlege unter{" "}
              <Link
                href="/billing/payment-method"
                className="text-primary underline underline-offset-4"
              >
                Zahlungsmethode
              </Link>{" "}
              eine Karte.
            </>
          ) : (
            "Bitte einen Kundenadmin, eine Zahlungsmethode zu hinterlegen."
          )}
        </p>
      ) : (
        <p className="text-sm text-muted-foreground">
          {quote.payment === "card"
            ? "Die Kartenzahlung startet nach deiner Bestätigung. Bei einem Fehlschlag versuchen wir die Zahlung 4, 12 und 24 Stunden nach der Buchung erneut. Scheitert auch der letzte Versuch, wird die unbezahlte Buchung storniert. Die Freigabe folgt nach Zahlungseingang."
            : marketplace
              ? "Die Rechnungen sind innerhalb von 7 Tagen fällig. Die Pakete stehen nach Zahlungseingang zur Verfügung."
              : "Die erste Rechnung ist innerhalb von 7 Tagen fällig. Das Paket steht nach Zahlungseingang zur Verfügung."}
        </p>
      )}
    </section>
  )
}
