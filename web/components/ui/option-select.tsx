"use client"

import * as React from "react"
import { cn } from "cn"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "./select"

export function OptionSelect({
  className,
  size = "default",
  children,
  name,
  form,
  value,
  defaultValue,
  disabled,
  required,
  onValueChange,
  ...triggerProps
}: Omit<
  React.ComponentPropsWithoutRef<"button">,
  "value" | "defaultValue" | "onChange"
> & {
  size?: "sm" | "default"
  value?: string | number
  defaultValue?: string | number
  required?: boolean
  onValueChange?: (value: string) => void
}) {
  const options = React.Children.toArray(children).flatMap((option) => {
    if (
      !React.isValidElement<React.ComponentProps<"option">>(option) ||
      option.type !== "option"
    ) {
      return []
    }
    const { children: label, value, disabled } = option.props
    return [{ value: String(value ?? label ?? ""), label, disabled }]
  })
  const firstEnabled = options.find((option) => !option.disabled)?.value
  const initialValue = options.some(
    (option) => option.value === String(defaultValue)
  )
    ? String(defaultValue)
    : firstEnabled
  return (
    <Select<string>
      name={name}
      form={form}
      value={value === undefined ? undefined : String(value)}
      defaultValue={initialValue}
      disabled={disabled}
      required={required}
      onValueChange={(next) => {
        if (next !== null) onValueChange?.(next)
      }}
    >
      <SelectTrigger
        {...triggerProps}
        size={size}
        className={cn("min-w-0", className)}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((option) => (
          <SelectItem
            key={option.value}
            value={option.value}
            disabled={option.disabled}
          >
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
