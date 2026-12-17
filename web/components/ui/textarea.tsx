"use client"

import { useFieldId } from "@/components/ui/field-scope"

import { cn } from "cn"
import * as React from "react"

import { inputVariants } from "@/components/ui/input"

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        inputVariants({ size: "base" }),
        "flex field-sizing-content h-auto min-h-16 w-full py-2",
        className
      )}
      {...props}
      id={useFieldId(props.id)}
    />
  )
}

export { Textarea }
