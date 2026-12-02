"use client"

import { Pagination } from "@cloudflare/kumo/components/pagination"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"

import { pageNumber, perPage } from "@/lib/paging"

const labels = {
  navigation: "Seiten",
  firstPage: "Erste Seite",
  previousPage: "Vorherige Seite",
  nextPage: "Nächste Seite",
  lastPage: "Letzte Seite",
  pageNumber: "Seitenzahl",
}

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
  // Auf einer leeren Seite, etwa nach dem Entfernen, führt die Navigation zurück.
  if (total <= perPage && page === 1) return null
  return (
    <div aria-busy={pending}>
      <Pagination
        page={page}
        perPage={perPage}
        totalCount={total}
        labels={labels}
        setPage={(next) => {
          const params = new URLSearchParams(searchParams)
          if (next > 1) params.set(param, String(next))
          else params.delete(param)
          const query = params.toString()
          start(() => router.push(query ? `${pathname}?${query}` : pathname))
        }}
      >
        <Pagination.Info>
          {({ pageShowingRange, totalCount }) =>
            `${pageShowingRange.replace("-", "–")} von ${totalCount}`
          }
        </Pagination.Info>
        <Pagination.Controls />
      </Pagination>
    </div>
  )
}
