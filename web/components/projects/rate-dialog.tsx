import { setRate } from "./actions"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import type { Rate } from "@/lib/api"
import { centsToInput } from "@/lib/money"

/** Stundensatz einer Ebene; leer übernimmt die nächste. */
export function RateDialog({
  scope,
  id,
  rate,
  hint,
}: {
  scope: "tenant" | "customer" | "project"
  id?: string
  rate: Rate
  hint: string
}) {
  return (
    <CreateDialog
      key={String(rate.cents)}
      compact
      trigger="Ändern"
      title="Stundensatz"
      description={hint}
      action={setRate.bind(null, scope, id ?? null)}
      submit="Speichern"
    >
      <TextField
        name="rate"
        label="Stundensatz netto (€)"
        hint={
          scope === "tenant"
            ? "Leer lassen, wenn es keinen gibt."
            : "Leer lassen, um den allgemeineren Satz zu übernehmen."
        }
        inputMode="decimal"
        placeholder="80,00"
        defaultValue={rate.cents === null ? "" : centsToInput(rate.cents)}
      />
    </CreateDialog>
  )
}
