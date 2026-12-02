"use client"

import { PencilIcon } from "lucide-react"
import * as React from "react"

import { useFormState } from "@/components/action-form"
import { saveEventType } from "@/components/booking/actions"
import { EventTimingFields } from "@/components/booking/event-timing-fields"
import { CreateDialog } from "@/components/create-dialog"
import { CheckboxField, TextAreaField, TextField } from "@/components/field"
import { SelectMenuField } from "@/components/select-menu-field"
import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"
import type { BookingEventType, Member, OutlookCalendar } from "@/lib/api"

function EventCheckbox({
  name,
  label,
  defaultChecked,
}: React.ComponentProps<typeof CheckboxField>) {
  const value = useFormState().values?.[name]
  return (
    <CheckboxField
      key={value}
      name={name}
      label={label}
      defaultChecked={value === undefined ? defaultChecked : value === "on"}
    />
  )
}

/** Auswahl ohne Kalender; Base UI zeigt einen leeren Wert nicht als Option an. */
const noOutlookCalendar = "none"

type LocationType = BookingEventType["locationType"]

const locationFields: Record<
  LocationType,
  { label: string; placeholder: string; type: string }
> = {
  video: {
    label: "Link zur Videokonferenz",
    placeholder: "https://…",
    type: "url",
  },
  phone: {
    label: "Telefonnummer",
    placeholder: "z. B. +49 30 1234567",
    type: "tel",
  },
  in_person: {
    label: "Adresse",
    placeholder: "Straße, PLZ und Ort",
    type: "text",
  },
  custom: {
    label: "Hinweis zum Treffpunkt",
    placeholder: "z. B. Wir melden uns per E-Mail",
    type: "text",
  },
}

/** Mitarbeiter der Terminart: Ein Slot ist frei, sobald einer von ihnen frei ist (Round Robin). */
function HostFields({
  event,
  members,
  calendars,
}: {
  event?: BookingEventType
  members: Member[]
  calendars?: OutlookCalendar[]
}) {
  const { values } = useFormState()
  const [selected, setSelected] = React.useState<string[]>(() =>
    values?.hostUserIds !== undefined
      ? values.hostUserIds.split(",").filter(Boolean)
      : (event?.hostUserIds ?? [])
  )
  const withOutlook = new Set(
    (calendars ?? [])
      .filter((c) => c.kind === "personal" && c.userId)
      .map((c) => c.userId)
  )
  function toggle(id: string, on: boolean) {
    setSelected((current) =>
      on ? [...current, id] : current.filter((x) => x !== id)
    )
  }
  return (
    <div className="flex flex-col gap-3">
      <input type="hidden" name="hostsField" value="1" />
      {selected.map((id) => (
        <input key={id} type="hidden" name="hostUserIds" value={id} />
      ))}
      <p className="text-sm text-muted-foreground">
        {selected.length === 0
          ? "Ohne Auswahl gilt die Verfügbarkeit des Unternehmens; jede Buchung belegt den Zeitslot."
          : selected.length === 1
            ? "Termine werden diesem Mitarbeiter zugewiesen; seine Buchungen und sein Outlook-Kalender werden berücksichtigt."
            : `Ein Zeitslot wird angeboten, sobald einer der ${selected.length} Mitarbeiter frei ist. Sind mehrere frei, wird reihum zugewiesen (Round Robin).`}
      </p>
      <div className="divide-y rounded-lg border">
        {members.map((m) => {
          const id = `host-${m.id}`
          const checked = selected.includes(m.id)
          return (
            <label
              key={m.id}
              htmlFor={id}
              className="flex cursor-pointer items-center gap-3 px-3 py-2.5 hover:bg-muted/40"
            >
              <Checkbox
                id={id}
                checked={checked}
                onCheckedChange={(next) => toggle(m.id, next === true)}
              />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium">
                  {m.name}
                </span>
                <span className="block truncate text-xs text-muted-foreground">
                  {m.email}
                </span>
              </span>
              {withOutlook.has(m.id) ? (
                <Badge variant="success">Outlook verbunden</Badge>
              ) : (
                checked && <Badge variant="outline">Ohne Outlook</Badge>
              )}
            </label>
          )
        })}
      </div>
    </div>
  )
}

/** Treffpunkt und Buchungsregeln; Felder passen sich an Treffpunkt-Art und Outlook-Kalender an. */
function BookingRulesFields({
  event,
  calendars,
}: {
  event?: BookingEventType
  calendars?: OutlookCalendar[]
}) {
  const { values } = useFormState()
  const [locationType, setLocationType] = React.useState<LocationType>(
    () =>
      (values?.locationType as LocationType) ?? event?.locationType ?? "video"
  )
  const [locationValue, setLocationValue] = React.useState(
    () => values?.locationValue ?? event?.locationValue ?? ""
  )
  const [calendarId, setCalendarId] = React.useState(
    () =>
      values?.outlookCalendarId ?? event?.outlookCalendarId ?? noOutlookCalendar
  )
  const [teams, setTeams] = React.useState(() =>
    values?.teamsMeeting === undefined
      ? (event?.teamsMeeting ?? true)
      : values.teamsMeeting === "on"
  )
  const [confirm, setConfirm] = React.useState(() =>
    values?.requiresConfirmation === undefined
      ? (event?.requiresConfirmation ?? false)
      : values.requiresConfirmation === "on"
  )

  const calendar = calendars?.find((c) => c.id === calendarId)
  const teamsAvailable = !!calendar && locationType === "video"
  // Mit Teams-Besprechung erzeugt Outlook den Link selbst; ein eigener Link entfällt.
  const linkFromTeams = teamsAvailable && teams
  const field = locationFields[locationType]

  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2">
        <SelectMenuField
          name="locationType"
          label="Treffpunkt-Art"
          value={locationType}
          onValueChange={(next) => setLocationType(next as LocationType)}
          options={[
            ["video", "Videokonferenz"],
            ["phone", "Telefonat"],
            ["in_person", "Vor Ort"],
            ["custom", "Sonstiges"],
          ]}
        />
        {linkFromTeams ? (
          <div className="flex flex-col justify-end gap-1 pb-2 text-sm text-muted-foreground">
            <input type="hidden" name="locationValue" value={locationValue} />
            Der Teams-Link wird bei jeder Buchung automatisch erstellt.
          </div>
        ) : (
          <TextField
            key={locationType}
            name="locationValue"
            label={field.label}
            placeholder={field.placeholder}
            type={field.type}
            value={locationValue}
            onChange={(e) => setLocationValue(e.target.value)}
          />
        )}
      </div>
      {calendars && calendars.length > 0 && (
        <>
          <SelectMenuField
            name="outlookCalendarId"
            label="Outlook-Kalender"
            value={calendarId}
            onValueChange={(next) => setCalendarId(next || noOutlookCalendar)}
            options={[
              [noOutlookCalendar, "Kein Outlook-Kalender"],
              ...calendars.map((c): [string, string] => [
                c.id,
                c.kind === "shared"
                  ? `${c.displayName} (Gruppenkalender)`
                  : `${c.displayName} (persönlich${c.ownerName ? `, ${c.ownerName}` : ""})`,
              ]),
            ]}
          />
          {calendar && (
            <p className="-mt-2 text-xs text-muted-foreground">
              Belegte Zeiten in „{calendar.displayName}“ werden nicht angeboten.
              {confirm
                ? " Bestätigte Buchungen werden dort eingetragen und der Gast erhält die Einladung aus Outlook."
                : " Buchungen werden dort eingetragen und der Gast erhält die Einladung aus Outlook."}
            </p>
          )}
          {teamsAvailable && (
            <CheckboxField
              name="teamsMeeting"
              label="Teams-Besprechung zum Termin erstellen"
              checked={teams}
              onCheckedChange={setTeams}
            />
          )}
        </>
      )}
      <EventCheckbox
        name="createRequest"
        label="Bei einer Buchung Kunden und Anfrage in Manduo anlegen"
        defaultChecked={event?.createRequest ?? true}
      />
      <CheckboxField
        name="requiresConfirmation"
        label="Buchungen manuell bestätigen"
        checked={confirm}
        onCheckedChange={setConfirm}
      />
      {event && (
        <EventCheckbox
          name="active"
          label="Terminart ist öffentlich buchbar"
          defaultChecked={event.active}
        />
      )}
    </>
  )
}

export function EventTypeDialog({
  event,
  tenantSlug,
  calendars,
  members,
}: {
  event?: BookingEventType
  tenantSlug: string
  /** Angebundene Outlook-Kalender; ohne Liste bleibt die Zuordnung unverändert. */
  calendars?: OutlookCalendar[]
  /** Mitarbeiter zur Auswahl; ohne Liste bleiben die Mitarbeiter der Terminart unverändert. */
  members?: Member[]
}) {
  return (
    <CreateDialog
      trigger={event ? "Terminart bearbeiten" : "Terminart anlegen"}
      icon={event ? <PencilIcon aria-hidden /> : undefined}
      title={event ? "Terminart bearbeiten" : "Neue Terminart"}
      action={saveEventType.bind(
        null,
        event
          ? {
              id: event.id,
              updatedAt: event.updatedAt,
              questions: event.questions,
              color: event.color,
              outlookCalendarId: event.outlookCalendarId,
              teamsMeeting: event.teamsMeeting,
            }
          : null
      )}
      submit={event ? "Änderungen speichern" : "Terminart speichern"}
      sections={[
        {
          value: "basics",
          label: "Grunddaten",
          content: (
            <>
              <TextField
                name="title"
                label="Titel"
                placeholder="z. B. Kostenloses Erstgespräch"
                defaultValue={event?.title}
                maxLength={120}
                required
              />
              <TextField
                name="slug"
                label="Teil der Buchungsadresse"
                placeholder="z. B. erstgespraech"
                defaultValue={event?.slug}
                hint={
                  event
                    ? "Wenn du diesen Teil änderst, ändert sich die öffentliche Buchungsadresse."
                    : `Öffentliche Adresse /book/${tenantSlug}/<slug>`
                }
                maxLength={63}
                required
              />
              <TextAreaField
                name="description"
                label="Beschreibung"
                placeholder="Kurze Beschreibung für Website-Besucher"
                defaultValue={event?.description}
              />
            </>
          ),
        },
        {
          value: "scheduling",
          label: "Zeitplanung",
          content: <EventTimingFields event={event} />,
        },
        ...(members && members.length > 0
          ? [
              {
                value: "employees",
                label: "Mitarbeiter",
                content: (
                  <HostFields
                    event={event}
                    members={members}
                    calendars={calendars}
                  />
                ),
              },
            ]
          : []),
        {
          value: "booking-rules",
          label: "Treffpunkt und Buchungsregeln",
          content: <BookingRulesFields event={event} calendars={calendars} />,
        },
      ]}
    />
  )
}
