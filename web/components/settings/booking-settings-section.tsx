import { NewTabHint } from "@/components/new-tab-hint"
import { ExternalLinkIcon } from "lucide-react"

import { ActionForm } from "@/components/action-form"
import {
  deleteOverride,
  saveAvailability,
  upsertOverride,
} from "@/components/booking/actions"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { CheckboxField, DateField, TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { BookingAvailabilityWindow, BookingDateOverride } from "@/lib/api"
import { formatDate } from "@/lib/dates"

const WEEKDAYS = [
  { id: 1, label: "Montag" },
  { id: 2, label: "Dienstag" },
  { id: 3, label: "Mittwoch" },
  { id: 4, label: "Donnerstag" },
  { id: 5, label: "Freitag" },
  { id: 6, label: "Samstag" },
  { id: 0, label: "Sonntag" },
]

function minutesToHHMM(mins: number) {
  const h = Math.floor(mins / 60)
  const m = mins % 60
  return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`
}

export function BookingSettingsSection({
  tenantSlug,
  availability,
  overrides,
  writable,
}: {
  tenantSlug: string
  availability: BookingAvailabilityWindow[]
  overrides: BookingDateOverride[]
  writable: boolean
}) {
  const availByDay = new Map(availability.map((w) => [w.weekday, w]))

  return (
    <>
      <SettingsSection
        title="Öffentliche Buchungsseite"
        description="Deine öffentliche Terminbuchungsseite für Kunden und Interessenten. Buchungen und Terminarten verwaltest du weiterhin unter Termine."
      >
        <SettingsCard>
          <SettingsRow
            label="Buchungs-Adresse"
            description="Zeigt alle aktiven Terminarten entsprechend deiner Verfügbarkeit und Sperrtage."
          >
            <div className="flex flex-wrap items-center gap-2">
              <code className="rounded bg-muted px-2 py-0.5 font-mono text-xs">
                /book/{tenantSlug}
              </code>
              <Button
                variant="outline"
                size="sm"
                nativeButton={false}
                render={
                  <a
                    href={`/book/${tenantSlug}`}
                    target="_blank"
                    rel="noreferrer"
                  />
                }
              >
                <ExternalLinkIcon aria-hidden className="size-3.5" />
                <NewTabHint />
                Öffnen
              </Button>
            </div>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Wöchentliche Verfügbarkeit (Europe/Berlin)"
        description="Lege fest, an welchen Wochentagen und Uhrzeiten freie Zeitslots auf deiner Buchungsseite angeboten werden."
      >
        <div className="rounded-xl border bg-card p-6">
          <ActionForm
            action={saveAvailability}
            submit="Verfügbarkeit speichern"
          >
            <div className="flex flex-col gap-3">
              {WEEKDAYS.map((day) => {
                const win = availByDay.get(day.id)
                return (
                  <div
                    key={day.id}
                    className="flex flex-wrap items-center gap-4 border-b pb-3 last:border-b-0 last:pb-0"
                  >
                    <div className="w-40">
                      <CheckboxField
                        name={`day_${day.id}_on`}
                        label={day.label}
                        defaultChecked={Boolean(win)}
                      />
                    </div>
                    <input
                      type="time"
                      name={`day_${day.id}_start`}
                      aria-label={`${day.label} Beginn`}
                      defaultValue={
                        win ? minutesToHHMM(win.startMinute) : "09:00"
                      }
                      disabled={!writable}
                      className="rounded-md border bg-background px-3 py-1.5 text-sm disabled:opacity-60"
                    />
                    <span className="text-sm text-muted-foreground">bis</span>
                    <input
                      type="time"
                      name={`day_${day.id}_end`}
                      aria-label={`${day.label} Ende`}
                      defaultValue={
                        win ? minutesToHHMM(win.endMinute) : "17:00"
                      }
                      disabled={!writable}
                      className="rounded-md border bg-background px-3 py-1.5 text-sm disabled:opacity-60"
                    />
                  </div>
                )
              })}
            </div>
          </ActionForm>
        </div>
      </SettingsSection>

      <SettingsSection
        title="Sperrtage &amp; Urlaub"
        description="An gesperrten Tagen werden auf deiner Buchungsseite keine Zeitslots angeboten."
        action={
          writable ? (
            <CreateDialog
              compact
              trigger="Sperrtag eintragen"
              title="Tag sperren"
              action={upsertOverride}
              submit="Speichern"
            >
              <DateField name="date" label="Datum" required />
              <TextField
                name="note"
                label="Hinweis (optional)"
                placeholder="z. B. Betriebsurlaub / Feiertag"
              />
            </CreateDialog>
          ) : undefined
        }
      >
        <DataTable
          columns={["Datum", "Status", "Hinweis", ""]}
          empty="Keine Sperrtage eingetragen."
          rows={overrides.map((ov) => [
            formatDate(ov.date),
            <Badge key="s" variant="outline">
              {ov.isUnavailable ? "Nicht verfügbar" : "Sonderzeit"}
            </Badge>,
            ov.note || "–",
            writable ? (
              <ActionForm
                key="d"
                action={deleteOverride.bind(null, ov.id)}
                submit="Entfernen"
                variant="destructive"
                size="sm"
              />
            ) : null,
          ])}
        />
      </SettingsSection>
    </>
  )
}
