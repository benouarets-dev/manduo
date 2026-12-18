import { formatMB } from "@/components/stalwart/mailbox-cells"
import type { Schemas } from "@/lib/api"

export type Offer = Schemas["MailboxStorageOffer"]

export type CartQuote = Schemas["MarketplaceCartQuote"]
export type CreditQuote = Schemas["PrintCreditOffer"]

/** Sofort fällige Summe: erste Rechnungen der Pakete plus Druckguthaben. */
export function firstPaymentTotal(
  quote: Pick<CartQuote, "quotes" | "creditQuotes">
) {
  return (
    quote.quotes.reduce((sum, q) => sum + q.firstGrossCents, 0) +
    (quote.creditQuotes ?? []).reduce((sum, q) => sum + q.grossCents, 0)
  )
}

/** Gemeinsame Sicht auf Warenkorb-Einträge (Mail-Paket oder Druckguthaben). */
export type CartEntry = {
  name: string
  description: string
  displayCents: number
  billingCycle: Offer["billingCycle"]
}

export const packageTypes: Record<Offer["kind"], string> = {
  mailbox: "Postfachpaket",
  storage_addon: "Speichererweiterung",
}

export function offerDescription(offer: Offer) {
  return offer.kind === "mailbox"
    ? `${offer.mailboxCount} ${offer.mailboxCount === 1 ? "Postfachplatz" : "Postfachplätze"} · ${formatMB(offer.quotaMb)}`
    : `+${formatMB(offer.quotaMb)} Speicher`
}
