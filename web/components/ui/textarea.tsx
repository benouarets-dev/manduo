"use client"

import * as React from "react"
import { inputVariants } from "@cloudflare/kumo/components/input"
import { cn } from "cn"

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        // Kumo's input styles (as its InputArea), growing with the content.
        inputVariants({ size: "base" }),
        "flex field-sizing-content h-auto min-h-16 w-full py-2 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:ring-kumo-danger",
        className
      )}
      {...props}
    />
  )
}

export { Textarea }
