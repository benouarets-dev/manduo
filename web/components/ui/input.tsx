"use client"

import * as React from "react"
import { Input as InputPrimitive } from "@base-ui/react/input"
import { inputVariants } from "@cloudflare/kumo/components/input"
import { cn } from "cn"

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <InputPrimitive
      type={type}
      data-slot="input"
      className={cn(
        // Kumo's input styles (Cloudflare's design system); invalid fields use its error variant.
        inputVariants({ size: "base" }),
        "w-full min-w-0 file:inline-flex file:h-6 file:border-0 file:bg-transparent file:text-sm file:font-medium disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:ring-kumo-danger",
        className
      )}
      {...props}
    />
  )
}

/** Kumo's input look for elements that act as a field (e.g. picker triggers). */
export { Input, inputVariants }
