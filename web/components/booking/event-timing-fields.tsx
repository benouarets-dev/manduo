"use client"

import { useId, useState } from "react"

import { useFormState } from "@/components/action-form"
import { EventTimezoneFields } from "@/components/booking/event-timezone-fields"
import { TextField } from "@/components/field"
import { SelectMenuField } from "@/components/select-menu-field"
import { FieldError } from "@/components/ui/field"
import { Slider } from "@/components/ui/slider"
import { Switch } from "@/components/ui/switch"
import type { BookingEventType } from "@/lib/api"

const timing = [
  {
    name: "durationMinutes",
    label: "Dauer",
    minutes: true,
    fallback: 30,
    min: 5,
    max: 480,
    values: [5, 10, 15, 20, 30, 45, 60, 75, 90, 120, 180, 240, 360, 480],
  },
  {
    name: "minNoticeMinutes",
    label: "Mindestvorlauf",
    minutes: true,
    fallback: 60,
    min: 0,
    max: 43200,
    values: [
      0, 15, 30, 60, 120, 240, 480, 720, 1440, 2880, 4320, 10080, 20160, 43200,
    ],
  },
  {
    name: "maxAdvanceDays",
    label: "Buchungshorizont",
    minutes: false,
    fallback: 60,
    min: 1,
    max: 365,
    values: [1, 3, 7, 14, 21, 30, 45, 60, 90, 120, 180, 270, 365],
  },
  {
    name: "slotIntervalMinutes",
    label: "Zeitfenster-Raster",
    minutes: true,
    fallback: 15,
    min: 5,
    max: 120,
    values: [5, 10, 15, 20, 30, 45, 60, 90, 120],
  },
] as const

function daysLabel(value: number) {
  return `${value} ${value === 1 ? "Tag" : "Tage"}`
}

function minutesLabel(value: number) {
  if (value === 0) return "Ohne Vorlauf"
  if (value % 1440 === 0) return daysLabel(value / 1440)
  if (value % 60 === 0) {
    return value === 60 ? "1 Stunde" : `${value / 60} Stunden`
  }
  return `${value} Minuten`
}

function TimingSelect({
  name,
  label,
  options,
  initialValue,
  customLabel,
  range,
}: {
  name: string
  label: string
  options: [string, string][]
  initialValue: string
  customLabel: string
  range: { min: number; max: number }
}) {
  const [choice, setChoice] = useState(
    options.some(([value]) => value === initialValue) ? initialValue : "custom"
  )
  const [custom, setCustom] = useState(initialValue)

  return (
    <>
      <SelectMenuField
        name={choice === "custom" ? `${name}Choice` : name}
        label={label}
        value={choice}
        onValueChange={setChoice}
        options={[...options, ["custom", "Eigener Wert …"]]}
      />
      {choice === "custom" && (
        <TextField
          name={name}
          label={customLabel}
          type="number"
          min={range.min}
          max={range.max}
          step={1}
          value={custom}
          onChange={(event) => setCustom(event.target.value)}
          required
        />
      )}
    </>
  )
}

const maxBuffer = 240
// Leave room between the two handles when both buffers are zero.
const centerGap = 15

function EventBuffer({ before, after }: { before: number; after: number }) {
  const id = useId()
  const [enabled, setEnabled] = useState(before > 0 || after > 0)
  const [[left, right], setRange] = useState([
    -before - centerGap,
    (before === 0 && after === 0 ? 15 : after) + centerGap,
  ])
  const { errors } = useFormState()
  const beforeMinutes = -left - centerGap
  const afterMinutes = right - centerGap
  const error = errors?.bufferBeforeMinutes ?? errors?.bufferAfterMinutes
  const errorId = error ? `${id}-error` : undefined

  return (
    <div className="space-y-3 rounded-lg border p-4">
      <input
        type="hidden"
        name="bufferBeforeMinutes"
        value={enabled ? beforeMinutes : 0}
      />
      <input
        type="hidden"
        name="bufferAfterMinutes"
        value={enabled ? afterMinutes : 0}
      />
      <label className="flex cursor-pointer items-center justify-between gap-3 text-sm font-medium">
        Puffer aktivieren
        <Switch
          aria-label="Puffer aktivieren"
          checked={enabled}
          onCheckedChange={setEnabled}
        />
      </label>
      {enabled && (
        <>
          <div className="flex justify-between gap-3 text-sm tabular-nums">
            <span>
              <span className="text-muted-foreground">Davor</span>{" "}
              {beforeMinutes} Min.
            </span>
            <span>
              <span className="text-muted-foreground">Danach</span>{" "}
              {afterMinutes} Min.
            </span>
          </div>
          <Slider
            value={[left, right]}
            min={-maxBuffer - centerGap}
            max={maxBuffer + centerGap}
            step={1}
            largeStep={15}
            thumbCollisionBehavior="none"
            className="py-2"
            onValueChange={(next) => {
              if (Array.isArray(next) && next.length === 2) {
                setRange([
                  Math.min(next[0], -centerGap),
                  Math.max(next[1], centerGap),
                ])
              }
            }}
            thumbProps={{
              getAriaLabel: (index) =>
                index === 0 ? "Puffer davor" : "Puffer danach",
              getAriaValueText: (_, value) =>
                `${Math.abs(value) - centerGap} Minuten`,
              "aria-describedby": errorId,
            }}
          />
        </>
      )}
      {error && <FieldError id={errorId}>{error}</FieldError>}
    </div>
  )
}

export function EventTimingFields({ event }: { event?: BookingEventType }) {
  return (
    <>
      {timing.map(({ name, label, minutes, fallback, min, max, values }) => (
        <TimingSelect
          key={name}
          name={name}
          label={label}
          options={values.map((value) => [
            String(value),
            minutes ? minutesLabel(value) : daysLabel(value),
          ])}
          initialValue={String(event?.[name] ?? fallback)}
          customLabel={`${label} (${minutes ? "Minuten" : "Tage"})`}
          range={{ min, max }}
        />
      ))}
      <EventTimezoneFields event={event} />
      <EventBuffer
        before={event?.bufferBeforeMinutes ?? 0}
        after={event?.bufferAfterMinutes ?? 0}
      />
    </>
  )
}
