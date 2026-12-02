import { SettingsCard, SettingsRow } from "@/components/settings-list"
import type { Customer } from "@/lib/api"

export function CustomerDetails({ customer }: { customer: Customer }) {
  const city = [customer.postalCode, customer.city].filter(Boolean).join(" ")
  const address = [customer.street, city, customer.country]
  const rows: [string, string | undefined][] = [
    ["Kundennummer", customer.number],
    ["E-Mail", customer.email],
    ["Telefon", customer.phone],
    ["Anschrift", address.filter(Boolean).join(", ")],
  ]
  if (customer.kind === "organization") {
    rows.push(["USt-IdNr.", customer.vatId], ["Leitweg-ID", customer.leitwegId])
  }
  return (
    <SettingsCard>
      {rows.map(([label, value]) => (
        <SettingsRow key={label} label={label}>
          <span className="text-sm break-words text-muted-foreground">
            {value || "–"}
          </span>
        </SettingsRow>
      ))}
    </SettingsCard>
  )
}
