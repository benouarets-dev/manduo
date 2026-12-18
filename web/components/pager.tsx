"use client"

import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronsLeftIcon,
  ChevronsRightIcon,
} from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"

import { Button } from "@/components/ui/button"
import { fieldName, searchFieldNames } from "@/lib/filters"
import { pageNumber, perPage } from "@/lib/paging"

/** Seitennavigation unter einer Liste; andere Parameter der Adresse bleiben erhalten. */
export function Pager({
  total,
  param = "page",
}: {
  total: number
  param?: string
}) {
  const router = useRouter()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const [pending, start] = React.useTransition()
  const page = pageNumber(Object.fromEntries(searchParams), param)
  // Gesucht oder gefiltert: Die Trefferzahl wird angesagt (WCAG 4.1.3), auch ohne Blättern.
  const filtered = [...searchFieldNames].some(
    (name) => (searchParams.get(fieldName(param, name)) ?? "") !== ""
  )
  const hits = `${total.toLocaleString("de-DE")} Treffer`
  // Auf einer leeren Seite, etwa nach dem Entfernen, führt die Navigation zurück.
  if (total <= perPage && page === 1)
    return filtered ? (
      <p role="status" className="sr-only">
        {total === 0 ? "Keine Treffer" : hits}
      </p>
    ) : null
  const pages = Math.max(1, Math.ceil(total / perPage))
  const from = total === 0 ? 0 : (page - 1) * perPage + 1
  const to = Math.min(total, page * perPage)

  function go(next: number) {
    const params = new URLSearchParams(searchParams)
    if (next > 1) params.set(param, String(next))
    else params.delete(param)
    const query = params.toString()
    start(() => router.push(query ? `${pathname}?${query}` : pathname))
  }

  return (
    <nav
      aria-label="Seiten"
      aria-busy={pending}
      className="flex flex-wrap items-center justify-between gap-3 text-sm"
    >
      <p role="status" className="text-muted-foreground tabular-nums">
        {from}–{to} von {total.toLocaleString("de-DE")}
        {filtered && <span className="sr-only"> Treffer</span>}
      </p>
      <div className="flex items-center gap-1">
        <Button
          variant="outline"
          size="icon-sm"
          focusableWhenDisabled
          aria-label="Erste Seite"
          disabled={page <= 1 || pending}
          onClick={() => go(1)}
        >
          <ChevronsLeftIcon aria-hidden />
        </Button>
        <Button
          variant="outline"
          size="icon-sm"
          focusableWhenDisabled
          aria-label="Vorherige Seite"
          disabled={page <= 1 || pending}
          onClick={() => go(page - 1)}
        >
          <ChevronLeftIcon aria-hidden />
        </Button>
        <span className="px-2 text-muted-foreground tabular-nums">
          Seite <span className="text-foreground">{page}</span> von {pages}
        </span>
        <Button
          variant="outline"
          size="icon-sm"
          focusableWhenDisabled
          aria-label="Nächste Seite"
          disabled={page >= pages || pending}
          onClick={() => go(page + 1)}
        >
          <ChevronRightIcon aria-hidden />
        </Button>
        <Button
          variant="outline"
          size="icon-sm"
          focusableWhenDisabled
          aria-label="Letzte Seite"
          disabled={page >= pages || pending}
          onClick={() => go(pages)}
        >
          <ChevronsRightIcon aria-hidden />
        </Button>
      </div>
    </nav>
  )
}
