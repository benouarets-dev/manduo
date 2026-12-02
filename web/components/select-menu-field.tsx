"use client"

import { useId } from "react"

import { useFormState } from "@/components/action-form"
import { Field, FieldError, FieldLabel } from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

export function SelectMenuField({
  name,
  label,
  options,
  defaultValue,
  value,
  onValueChange,
}: {
  name: string
  label: string
  options: [string, string][]
  defaultValue?: string
  value?: string
  onValueChange?: (value: string) => void
}) {
  const id = useId()
  const { errors, values } = useFormState()
  const error = errors?.[name]
  return (
    <Field data-invalid={!!error}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Select
        name={name}
        key={value === undefined ? values?.[name] : undefined}
        defaultValue={
          value === undefined ? (values?.[name] ?? defaultValue) : undefined
        }
        value={value}
        onValueChange={(next) => onValueChange?.(next ?? "")}
      >
        <SelectTrigger
          id={id}
          className="w-full"
          aria-invalid={!!error}
          aria-describedby={error ? `${id}-error` : undefined}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map(([value, label]) => (
            <SelectItem key={value} value={value}>
              {label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
    </Field>
  )
}
