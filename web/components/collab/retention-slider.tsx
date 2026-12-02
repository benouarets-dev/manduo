"use client"

import * as React from "react"

import { useFormState } from "@/components/action-form"
import { Field, FieldDescription, FieldError } from "@/components/ui/field"
import { Slider } from "@/components/ui/slider"

const retentionStops = [0, 6, 8, 10] as const
const lastStop = retentionStops.length - 1

const retentionLabels = {
  0: "Keine Pflicht",
  6: "6 Jahre (Geschäftsbriefe)",
  8: "8 Jahre (Belege)",
  10: "10 Jahre (Bücher, Abschlüsse)",
}

function indexForYears(years: number) {
  return Math.max(
    retentionStops.findIndex((stop) => stop === years),
    0
  )
}

export function RetentionSlider({
  defaultValue = 0,
  minValue = 0,
}: {
  defaultValue?: number
  /** Beim Bearbeiten darf die Aufbewahrung nur verlängert werden. */
  minValue?: number
}) {
  const { errors } = useFormState()
  const id = React.useId()
  const minIndex = indexForYears(minValue)
  const [selectedIndex, setSelectedIndex] = React.useState(
    indexForYears(defaultValue)
  )
  const index = Math.max(minIndex, selectedIndex)
  const years = retentionStops[index]
  const error = errors?.retention

  return (
    <Field data-invalid={!!error} className="gap-2">
      <input type="hidden" name="retention" value={String(years)} />
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
        <span id={`${id}-label`} className="font-medium">
          Aufbewahrung
        </span>
        <span className="text-muted-foreground">{retentionLabels[years]}</span>
      </div>
      {minIndex < lastStop && (
        <>
          <Slider
            value={index}
            min={minIndex}
            max={lastStop}
            step={1}
            largeStep={1}
            onValueChange={(next) => {
              if (typeof next === "number") setSelectedIndex(next)
            }}
            className="py-2"
            thumbProps={{
              "aria-labelledby": `${id}-label`,
              "aria-describedby": `${id}-hint${error ? ` ${id}-error` : ""}`,
              getAriaValueText: (_, stop) =>
                retentionLabels[retentionStops[stop]],
            }}
          />
          <div
            aria-hidden
            className="flex justify-between gap-2 text-xs text-muted-foreground"
          >
            {retentionStops.slice(minIndex).map((stop) => (
              <span key={stop}>
                {stop === 0 ? "Keine Pflicht" : `${stop} Jahre`}
              </span>
            ))}
          </div>
        </>
      )}
      <FieldDescription id={`${id}-hint`}>
        Bis zum Ablauf lässt sich das Dokument nicht löschen. Später nur
        verlängerbar.
      </FieldDescription>
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}
