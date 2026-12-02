"use client"

import { usePathname, useRouter } from "next/navigation"
import * as React from "react"

import { Checkbox } from "@/components/ui/checkbox"

/** Hält die Auswahl optionaler Positionen in der Adresse; die API bewertet sie. */
export function OptionalToggle({
  index,
  selection,
  label,
}: {
  index: number
  selection: number[]
  label: string
}) {
  const router = useRouter()
  const pathname = usePathname()
  const [pending, start] = React.useTransition()
  const checked = selection.includes(index)
  return (
    <Checkbox
      aria-label={label}
      checked={checked}
      disabled={pending}
      onCheckedChange={() => {
        const next = checked
          ? selection.filter((i) => i !== index)
          : [...selection, index]
        const url = `${pathname}?selection=${next.join(",")}`
        start(() => router.replace(url, { scroll: false }))
      }}
    />
  )
}
