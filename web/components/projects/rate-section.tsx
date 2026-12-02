import { RateDialog } from "./rate-dialog"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import type { Rate } from "@/lib/api"
import { formatCents } from "@/lib/money"

const sources = {
  project: "Für dieses Projekt vereinbart",
  customer: "Für diesen Kunden vereinbart",
  tenant: "Aus den Einstellungen",
  none: "Noch nicht festgelegt",
} as const

export function RateSection({
  scope,
  id,
  rate,
  hint,
  readOnly,
}: {
  scope: "tenant" | "customer" | "project"
  id?: string
  rate: Rate
  hint: string
  readOnly?: boolean
}) {
  return (
    <SettingsSection
      title="Stundensatz"
      action={
        !readOnly && (
          <RateDialog scope={scope} id={id} rate={rate} hint={hint} />
        )
      }
    >
      <SettingsCard>
        <SettingsRow
          label={
            rate.effective === null
              ? "–"
              : `${formatCents(rate.effective)} netto je Stunde`
          }
          subtitle={sources[rate.source]}
        />
      </SettingsCard>
    </SettingsSection>
  )
}
