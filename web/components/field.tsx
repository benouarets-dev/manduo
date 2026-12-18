"use client"

import { RequiredMark } from "@/components/required-mark"
import { useFormState } from "@/components/action-form"
import { InfoHint } from "@/components/info-hint"
import { OptionSelect } from "@/components/option-select"
import { Checkbox } from "@/components/ui/checkbox"
import { DateInput } from "@/components/ui/date-input"
import {
  Field,
  FieldContent,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { cn } from "@/lib/utils"

/** Textfeld mit Beschriftung, kompaktem (i)-Hinweis und Fehler aus `ActionForm`. */
// Passwortfelder hier sind Schlüssel und Zugänge Dritter: Der Passwortmanager soll
// nicht das eigene Manduo-Login hineinfüllen.
export const secretField = {
  autoComplete: "new-password",
  "data-1p-ignore": true,
  "data-lpignore": "true",
  "data-bwignore": true,
} as const

export function TextField({
  name,
  label,
  hint,
  defaultValue,
  ...props
}: {
  name: string
  label: string
  hint?: string
  defaultValue?: string
} & Omit<React.ComponentProps<typeof Input>, "defaultValue">) {
  const { errors, values } = useFormState()
  const id = props.id ?? name
  const error = errors?.[name]
  return (
    <Field className="min-w-48 flex-1" data-invalid={!!error}>
      <div className="flex items-center gap-1">
        <FieldLabel htmlFor={id}>
          {label}
          {props.required && <RequiredMark />}
        </FieldLabel>
        {hint && <InfoHint title={label} content={hint} />}
      </div>
      <Input
        id={id}
        name={name}
        maxLength={200}
        defaultValue={
          props.value === undefined
            ? (values?.[name] ?? defaultValue)
            : undefined
        }
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
        {...(props.type === "password" && secretField)}
        {...props}
      />
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}

/** Datumsfeld mit Kalender, Beschriftung und Fehlermeldungen aus dem Formular. */
export function DateField({
  name,
  label,
  defaultValue,
  ...props
}: {
  name: string
  label: string
} & React.ComponentProps<typeof DateInput>) {
  const { errors, values } = useFormState()
  const id = props.id ?? name
  const error = errors?.[name]
  return (
    <Field className="min-w-48 flex-1" data-invalid={!!error}>
      <FieldLabel htmlFor={id}>
        {label}
        {props.required && <RequiredMark />}
      </FieldLabel>
      <DateInput
        {...props}
        id={id}
        name={name}
        defaultValue={values?.[name] ?? defaultValue}
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
      />
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}

/** Auswahlfeld mit Beschriftung; Optionen sind einfache `<option>`-Elemente. */
export function SelectField({
  name,
  label,
  hint,
  className,
  children,
  defaultValue,
  ...props
}: { name: string; label: string; hint?: string } & React.ComponentProps<
  typeof OptionSelect
>) {
  const { errors, values } = useFormState()
  const id = props.id ?? name
  const error = errors?.[name]
  return (
    <Field data-invalid={!!error} className={cn("min-w-40 flex-1", className)}>
      <div className="flex items-center gap-1">
        <FieldLabel htmlFor={id}>
          {label}
          {props.required && <RequiredMark />}
        </FieldLabel>
        {hint && <InfoHint title={label} content={hint} />}
      </div>
      <OptionSelect
        id={id}
        name={name}
        key={values?.[name]}
        defaultValue={
          props.value === undefined
            ? (values?.[name] ?? defaultValue)
            : undefined
        }
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
        {...props}
      >
        {children}
      </OptionSelect>
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}

/** Mehrzeiliges Textfeld. */
export function TextAreaField({
  name,
  label,
  hint,
  defaultValue,
  maxLength = 5000,
  required,
  placeholder,
  ...props
}: {
  name: string
  label: string
  hint?: string
  defaultValue?: string
  maxLength?: number
  required?: boolean
  placeholder?: string
} & Omit<React.ComponentProps<typeof Textarea>, "defaultValue">) {
  const { errors, values } = useFormState()
  const id = props.id ?? name
  const error = errors?.[name]
  return (
    <Field data-invalid={!!error}>
      <div className="flex items-center gap-1">
        <FieldLabel htmlFor={id}>
          {label}
          {required && <RequiredMark />}
        </FieldLabel>
        {hint && <InfoHint title={label} content={hint} />}
      </div>
      <Textarea
        id={id}
        name={name}
        maxLength={maxLength}
        required={required}
        placeholder={placeholder}
        defaultValue={
          props.value === undefined
            ? (values?.[name] ?? defaultValue)
            : undefined
        }
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
        {...props}
      />
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}

/** Kontrollkästchen; sendet `on`, wenn es gesetzt ist. */
export function CheckboxField({
  name,
  label,
  hint,
  defaultChecked,
  checked,
  onCheckedChange,
}: {
  name: string
  label: string
  hint?: string
  defaultChecked?: boolean
  checked?: boolean
  onCheckedChange?: (checked: boolean) => void
}) {
  return (
    <Field orientation="horizontal">
      <Checkbox
        id={name}
        name={name}
        defaultChecked={checked === undefined ? defaultChecked : undefined}
        checked={checked}
        onCheckedChange={(next) => onCheckedChange?.(next === true)}
      />
      <FieldContent>
        <div className="flex items-center gap-1">
          <FieldLabel htmlFor={name} className="font-normal">
            {label}
          </FieldLabel>
          {hint && <InfoHint title={label} content={hint} />}
        </div>
      </FieldContent>
    </Field>
  )
}
