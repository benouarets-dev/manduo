"use client"

import { useFieldId } from "@/components/ui/field-scope"

import { Input as InputPrimitive } from "@base-ui/react/input"
import { cva } from "class-variance-authority"
import { cn } from "cn"
import * as React from "react"

/** Aussehen eines Eingabefelds; auch für Elemente, die wie ein Feld wirken (Auswahl, Kalender). */
const inputVariants = cva(
  "border border-input bg-background text-foreground transition-[color,border-color,box-shadow] outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/20 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:focus-visible:ring-destructive/20",
  {
    variants: {
      size: {
        xs: "h-6 gap-1 rounded-sm px-1.5 text-xs",
        sm: "h-7 gap-1 rounded-md px-2 text-xs",
        base: "h-9 gap-1.5 rounded-md px-3 text-base",
        lg: "h-10 gap-2 rounded-md px-3.5 text-base",
      },
    },
    defaultVariants: { size: "base" },
  }
)

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <InputPrimitive
      type={type}
      data-slot="input"
      className={cn(
        inputVariants({ size: "base" }),
        "w-full min-w-0 file:inline-flex file:h-6 file:border-0 file:bg-transparent file:text-sm file:font-medium",
        className
      )}
      {...props}
      id={useFieldId(props.id)}
    />
  )
}

export { Input, inputVariants }
