"use client"

import { useId, useMemo, useState } from "react"

import { useFormState } from "@/components/action-form"
import { SelectMenuField } from "@/components/select-menu-field"
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import type { BookingEventType } from "@/lib/api"

const timezones = ["UTC", ...Intl.supportedValuesOf("timeZone")]

export function EventTimezoneFields({ event }: { event?: BookingEventType }) {
  const id = useId()
  const { errors } = useFormState()
  const initialTimezone = event?.timezone ?? "Europe/Berlin"
  const options = useMemo(
    () =>
      Array.from(new Set([...timezones, initialTimezone])).map((value) => ({
        value,
        label: value.replaceAll("_", " "),
      })),
    [initialTimezone]
  )
  const [mode, setMode] = useState(event?.timezoneMode ?? "fixed")
  const [zone, setZone] = useState(initialTimezone)

  return (
    <>
      <SelectMenuField
        name="timezoneMode"
        label="Zeitzonenanzeige auf der Buchungsseite"
        value={mode}
        onValueChange={(value) =>
          setMode(value === "visitor" ? "visitor" : "fixed")
        }
        options={[
          ["visitor", "Zeitzone des Besuchers"],
          ["fixed", "Festgelegte Zeitzone"],
        ]}
      />
      <Field data-invalid={!!errors?.timezone}>
        <FieldLabel htmlFor={id}>
          {mode === "visitor"
            ? "Zeitzone für die Verfügbarkeit"
            : "Festgelegte Zeitzone"}
        </FieldLabel>
        <input type="hidden" name="timezone" value={zone} />
        <Combobox
          items={options}
          value={options.find((option) => option.value === zone)}
          onValueChange={(option) => {
            if (option) setZone(option.value)
          }}
        >
          <ComboboxInput
            id={id}
            className="w-full"
            placeholder="Zeitzone suchen …"
            aria-invalid={!!errors?.timezone}
            aria-describedby={
              errors?.timezone
                ? `${id}-error`
                : mode === "visitor"
                  ? `${id}-hint`
                  : undefined
            }
          />
          <ComboboxContent>
            <ComboboxEmpty>Keine Zeitzone gefunden.</ComboboxEmpty>
            <ComboboxList className="max-h-64">
              {(option: (typeof options)[number]) => (
                <ComboboxItem key={option.value} value={option}>
                  {option.label}
                </ComboboxItem>
              )}
            </ComboboxList>
          </ComboboxContent>
        </Combobox>
        {mode === "visitor" && (
          <FieldDescription id={`${id}-hint`}>
            Deine verfügbaren Zeiten basieren auf dieser Zeitzone. Besucher
            sehen die Uhrzeiten in ihrer eigenen Zeitzone.
          </FieldDescription>
        )}
        {errors?.timezone && (
          <FieldError id={`${id}-error`}>{errors.timezone}</FieldError>
        )}
      </Field>
    </>
  )
}
