"use client"

import { ChevronDownIcon } from "lucide-react"
import { cn } from "cn"
import * as React from "react"

import { useFieldId } from "@/components/ui/field-scope"
import { inputVariants } from "@/components/ui/input"

/**
 * Einfache Auswahl mit der Liste des Betriebssystems (am Handy das native Rad),
 * im Aussehen der übrigen Felder. Für Gruppen (`optgroup`) und kurze Listen in
 * Filtern und Werkzeugleisten; reichere Auswahl mit Suche: `OptionSelect`.
 * `className` gilt für den Rahmen (Breite, Abstände).
 */
function NativeSelect({
  className,
  size = "base",
  ...props
}: Omit<React.ComponentProps<"select">, "size"> & {
  size?: "xs" | "sm" | "base"
}) {
  return (
    <div
      data-slot="native-select-wrapper"
      className={cn("relative min-w-0", className)}
    >
      <select
        data-slot="native-select"
        {...props}
        id={useFieldId(props.id)}
        className={cn(
          inputVariants({ size }),
          "w-full min-w-0 cursor-pointer appearance-none pr-8 disabled:cursor-not-allowed [&>option]:bg-popover [&>option]:text-popover-foreground"
        )}
      />
      <ChevronDownIcon
        aria-hidden
        className="pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 text-muted-foreground"
      />
    </div>
  )
}

export { NativeSelect }
