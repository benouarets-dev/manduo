"use client"

import { ChevronRightIcon } from "lucide-react"
import Link from "next/link"

export function DocumentBreadcrumb({
  segments = [],
}: {
  segments?: { label: string; href?: string; onClick?: () => void }[]
}) {
  return (
    <nav
      aria-label="Dokumentenpfad"
      className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground"
    >
      <Link
        href="/documents"
        className="font-medium text-foreground hover:underline"
        aria-current={segments.length === 0 ? "page" : undefined}
      >
        Dokumente
      </Link>
      {segments.map(({ label, href, onClick }, index) => (
        <span key={index} className="inline-flex min-w-0 items-center gap-1">
          <ChevronRightIcon aria-hidden className="size-3.5 shrink-0" />
          {href ? (
            <Link
              href={href}
              onClick={onClick}
              className="wrap-anywhere hover:text-foreground hover:underline"
            >
              {label}
            </Link>
          ) : (
            <span
              aria-current="page"
              className="font-medium wrap-anywhere text-foreground"
            >
              {label}
            </span>
          )}
        </span>
      ))}
    </nav>
  )
}
