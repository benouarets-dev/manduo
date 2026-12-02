import { SelectField } from "@/components/field"
import type { ExternalQuote } from "@/lib/api"

/** Angebote, die noch zu keinem anderen Projekt gehören. */
export function QuoteField({
  quotes,
  customer,
  project,
  defaultValue,
}: {
  quotes: ExternalQuote[]
  customer: string
  project?: string
  defaultValue?: string | null
}) {
  return (
    <SelectField
      key={customer}
      name="externalQuoteId"
      label="Angebot"
      hint="Je Angebot ist ein Projekt möglich."
      defaultValue={defaultValue ?? ""}
    >
      <option value="">Ohne Angebot</option>
      {quotes
        .filter(
          (quote) =>
            quote.customerId === customer &&
            (quote.projectId === null || quote.projectId === project)
        )
        .map((quote) => (
          <option key={quote.id} value={quote.id}>
            {[quote.number, quote.title].filter(Boolean).join(" · ")}
          </option>
        ))}
    </SelectField>
  )
}
