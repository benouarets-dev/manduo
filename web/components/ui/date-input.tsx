"use client"

import { DatePicker } from "@cloudflare/kumo/components/date-picker"
import { de } from "date-fns/locale/de"
import { CalendarDaysIcon } from "lucide-react"
import { useEffect, useRef, useState, type ComponentProps } from "react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"

function parseDate(text: string) {
  const iso = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text)
  const german = /^(\d{1,2})\.(\d{1,2})\.(\d{4})$/.exec(text)
  const parts = iso?.slice(1) ?? german?.slice(1).reverse()
  if (!parts) return undefined

  const [year, month, day] = parts.map(Number)
  if (year < 1) return undefined
  const date = new Date(0)
  date.setFullYear(year, month - 1, day)
  date.setHours(12, 0, 0, 0)
  if (
    date.getFullYear() === year &&
    date.getMonth() === month - 1 &&
    date.getDate() === day
  ) {
    return date
  }
}

function isoDate(date: Date) {
  const year = String(date.getFullYear()).padStart(4, "0")
  const month = String(date.getMonth() + 1).padStart(2, "0")
  const day = String(date.getDate()).padStart(2, "0")
  return `${year}-${month}-${day}`
}

type DateInputProps = Pick<
  ComponentProps<typeof Input>,
  | "id"
  | "name"
  | "form"
  | "required"
  | "disabled"
  | "className"
  | "placeholder"
  | "aria-label"
  | "aria-invalid"
  | "aria-describedby"
> & {
  value?: string
  defaultValue?: string
  onValueChange?: (value: string) => void
}

/** Lokalisiertes Datumsfeld mit Kumo-Kalender. Formulare erhalten das Datum als YYYY-MM-DD. */
export function DateInput({
  value,
  defaultValue = "",
  onValueChange,
  name,
  form,
  disabled,
  required,
  placeholder = "TT.MM.JJJJ",
  className,
  ...inputProps
}: DateInputProps) {
  const input = useRef<HTMLInputElement>(null)
  const [open, setOpen] = useState(false)
  const [uncontrolled, setUncontrolled] = useState<string | null>(null)
  const [draft, setDraft] = useState<string | null>(null)
  const current = value ?? uncontrolled ?? defaultValue
  const date = parseDate(draft?.trim() ?? current)
  const submitted = date ? isoDate(date) : ""
  const invalid = draft !== null && draft !== "" && !date

  useEffect(() => {
    const owner = input.current?.form
    const reset = (event: Event) => {
      queueMicrotask(() => {
        if (!event.defaultPrevented) {
          setUncontrolled(null)
          setDraft(null)
          input.current?.setCustomValidity("")
        }
      })
    }
    owner?.addEventListener("reset", reset)
    return () => owner?.removeEventListener("reset", reset)
  }, [form])

  function update(next: string) {
    if (value === undefined) setUncontrolled(next)
    if (next !== current) onValueChange?.(next)
  }

  return (
    <div className="relative min-w-0">
      <Input
        {...inputProps}
        ref={input}
        data-slot="date-input"
        type="text"
        form={form}
        disabled={disabled}
        required={required}
        placeholder={placeholder}
        autoComplete="off"
        className={className ? `${className} pr-9` : "pr-9"}
        aria-invalid={invalid || inputProps["aria-invalid"]}
        value={draft ?? submitted.split("-").reverse().join(".")}
        onChange={(event) => {
          const text = event.target.value
          const parsed = parseDate(text.trim())
          event.target.setCustomValidity(
            text && !parsed
              ? "Bitte gib ein gültiges Datum ein (TT.MM.JJJJ)."
              : ""
          )
          setDraft(text)
          update(parsed ? isoDate(parsed) : "")
        }}
        onBlur={() => {
          if (!invalid) setDraft(null)
        }}
      />
      {name && (
        <input
          type="hidden"
          name={name}
          form={form}
          value={submitted}
          disabled={disabled}
        />
      )}
      <Popover open={open && !disabled} onOpenChange={setOpen}>
        <PopoverTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Kalender öffnen"
              disabled={disabled}
              className="absolute top-1/2 right-1 -translate-y-1/2 text-muted-foreground"
            />
          }
        >
          <CalendarDaysIcon aria-hidden />
        </PopoverTrigger>
        <PopoverContent
          align="start"
          aria-label="Datum auswählen"
          className="w-auto max-w-[calc(100vw-1rem)]"
        >
          <DatePicker
            mode="single"
            locale={de}
            weekStartsOn={1}
            defaultMonth={date}
            selected={date}
            onChange={(next, day) => {
              setDraft(null)
              input.current?.setCustomValidity("")
              update(isoDate(next ?? day))
              setOpen(false)
            }}
          />
        </PopoverContent>
      </Popover>
    </div>
  )
}
