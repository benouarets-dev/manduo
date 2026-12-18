"use client"

import { SearchXIcon } from "lucide-react"
import Link from "next/link"
import { usePathname, useSearchParams } from "next/navigation"

import { Button } from "@/components/ui/button"
import { searchFieldNames } from "@/lib/filters"

/**
 * Text eines leeren Zustands. Ist die Liste nur durch Suche oder Filter leer,
 * steht dort „Keine Treffer“ mit einem Weg zurück statt „Noch keine … angelegt“.
 */
export function ListEmptyMessage({
  message,
  action,
  icon,
}: {
  message: string
  action?: React.ReactNode
  icon: React.ReactNode
}) {
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const active = [...searchParams.keys()].filter((key) =>
    searchFieldNames.has(key.replace(/^.*_/, ""))
  )
  const filtered = active.some((key) => (searchParams.get(key) ?? "") !== "")

  if (!filtered)
    return (
      <>
        {icon}
        <p className="max-w-sm text-sm text-pretty text-muted-foreground">
          {message}
        </p>
        {action}
      </>
    )

  const rest = new URLSearchParams(searchParams)
  for (const key of [...rest.keys()])
    if (active.includes(key) || key === "page" || key.endsWith("_page"))
      rest.delete(key)
  const query = rest.toString()
  return (
    <>
      <span className="flex size-10 items-center justify-center rounded-full bg-muted text-muted-foreground">
        <SearchXIcon aria-hidden className="size-5" />
      </span>
      <p className="text-sm font-medium">Keine Treffer</p>
      <p className="-mt-2 max-w-sm text-sm text-pretty text-muted-foreground">
        Zu dieser Suche oder diesem Filter passt nichts. Passe sie an oder setze
        sie zurück.
      </p>
      <Button
        variant="outline"
        size="sm"
        nativeButton={false}
        render={
          <Link
            href={query ? `${pathname}?${query}` : pathname}
            scroll={false}
          />
        }
      >
        Suche und Filter zurücksetzen
      </Button>
    </>
  )
}
