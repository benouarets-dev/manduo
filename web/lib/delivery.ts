import "server-only"

import type { MailSender } from "@/components/delivery-menu"
import {
  api,
  type Customer,
  type Me,
  type OutlookMailOverview,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { optionalFeature } from "@/lib/roles"

type Kind = "invoice" | "quote" | "letter"

const purposes = {
  invoice: { key: "accounting", label: "Rechnungswesen" },
  quote: { key: "sales", label: "Vertrieb" },
  letter: { key: "default", label: "Allgemein" },
} as const

export function loadMailOverview() {
  return optionalFeature(
    api<OutlookMailOverview>("/v1/integrations/outlook/mail")
  )
}

/** Absender zur Auswahl: Postfach des Bereichs (sonst Allgemein) und das eigene. */
export function mailSenders(
  mail: OutlookMailOverview | null | undefined,
  kind: Kind
): MailSender[] {
  const purpose = purposes[kind]
  const sender =
    mail?.shared &&
    (mail.senders.find((s) => s.purpose === purpose.key) ??
      mail.senders.find((s) => s.purpose === "default"))
  return [
    ...(sender
      ? [
          {
            value: "purpose" as const,
            label: `${purpose.label} – ${sender.mailbox}`,
          },
        ]
      : []),
    ...(mail?.personal
      ? [
          {
            value: "personal" as const,
            label: `Mein Postfach – ${mail.personal.accountEmail}`,
          },
        ]
      : []),
  ]
}

/** Anschrift für das Adressfeld eines Briefs. */
export function postalAddress(customer: Customer | null | undefined) {
  if (!customer) return ""
  return [
    customer.displayName,
    customer.primaryContact !== customer.displayName
      ? customer.primaryContact
      : "",
    customer.street,
    `${customer.postalCode} ${customer.city}`.trim(),
    customer.country && customer.country !== "DE" ? customer.country : "",
  ]
    .map((l) => l?.trim())
    .filter(Boolean)
    .join("\n")
}

/** Vorbelegung für „Absenden“: Empfänger, Text, Absender und Anschrift aus den Stammdaten. */
export async function deliveryDefaults({
  kind,
  label,
  number,
  date,
  dueDate,
  validUntil,
  customerId,
  me,
  customer,
  mail,
}: {
  kind: Kind
  /** z. B. „Rechnung“, „Gutschrift“, „Angebot“ oder „Schreiben“. */
  label: string
  /** Ohne Nummer (Entwurf) setzt der Versand die vergebene Nummer ein. */
  number: string | null
  date?: string | null
  dueDate?: string | null
  validUntil?: string | null
  customerId: string
  me: Me
  /** Bereits geladen, etwa für viele Zeilen einer Liste. */
  customer?: Customer | null
  mail?: OutlookMailOverview | null
}) {
  const [loadedCustomer, loadedMail] = await Promise.all([
    customer !== undefined
      ? customer
      : optionalFeature(
          api<Customer>(`/v1/customers/${encodeURIComponent(customerId)}`)
        ),
    mail !== undefined ? mail : loadMailOverview(),
  ])
  const ref = `${label} ${number ?? "{nummer}"}`
  const article = kind === "invoice" ? "unsere" : "unser"
  const lines = [
    "Sehr geehrte Damen und Herren,",
    "",
    `anbei erhalten Sie ${article} ${ref}${date ? ` vom ${formatDate(date)}` : ""}${dueDate ? `, zahlbar bis ${formatDate(dueDate)}` : ""}${validUntil ? `, gültig bis ${formatDate(validUntil)}` : ""}.`,
    "",
    "Bei Fragen sind wir gerne für Sie da.",
    "",
    "Mit freundlichen Grüßen",
    me.user,
    me.tenant,
  ]
  return {
    email: {
      to: loadedCustomer?.email ?? "",
      subject: ref,
      message: lines.join("\n"),
      senders: mailSenders(loadedMail, kind),
    },
    recipient: postalAddress(loadedCustomer),
  }
}
