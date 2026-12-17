import { ArrowRightIcon } from "lucide-react"
import Link from "next/link"

import { InfoHint } from "@/components/info-hint"
import { cn } from "@/lib/utils"

/**
 * Einheitliche Karte der Übersicht: Kopf mit Titel, Inhalt und eine Fußzeile
 * gleicher Höhe. Links in der Fußzeile steht der Zeitraum, rechts die Aktion.
 */
export function DashboardCard({
  title,
  info,
  footerStart,
  footerEnd,
  className,
  children,
}: {
  title?: React.ReactNode
  info?: { title: string; content: string }
  footerStart?: React.ReactNode
  footerEnd?: React.ReactNode
  className?: string
  children: React.ReactNode
}) {
  return (
    <section
      className={cn("flex flex-col rounded-xl border bg-card", className)}
    >
      {title && (
        <div className="flex min-h-7 items-center gap-1.5 px-5 pt-4">
          <h2 className="text-sm font-semibold">{title}</h2>
          {info && <InfoHint title={info.title} content={info.content} />}
        </div>
      )}
      <div className={cn("flex flex-1 flex-col p-5", title && "pt-3")}>
        {children}
      </div>
      <div className="flex min-h-12 flex-wrap items-center justify-between gap-3 border-t px-5 py-2">
        <div className="flex items-center">{footerStart}</div>
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          {footerEnd}
        </div>
      </div>
    </section>
  )
}

/** Hervorgehobene Kennzahl am Anfang einer Karte. */
export function DashboardStat({
  label,
  value,
  aside,
  children,
}: {
  label: React.ReactNode
  value: React.ReactNode
  aside?: React.ReactNode
  children?: React.ReactNode
}) {
  return (
    <div className="rounded-lg bg-muted/60 px-4 py-3">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="text-xs text-muted-foreground">{label}</div>
          <div className="mt-1 text-2xl font-semibold tracking-tight tabular-nums">
            {value}
          </div>
        </div>
        {aside}
      </div>
      {children}
    </div>
  )
}

/** Aktion rechts in der Fußzeile einer Karte. */
export function DashboardCardLink({
  href,
  children,
}: {
  href: string
  children: React.ReactNode
}) {
  return (
    <Link
      href={href}
      className="inline-flex items-center gap-1 text-xs font-medium text-kumo-link underline-offset-4 hover:underline"
    >
      {children}
      <ArrowRightIcon className="size-3.5" />
    </Link>
  )
}

/** Leerer Zustand innerhalb einer Karte, vertikal zentriert im freien Platz. */
export function DashboardEmpty({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-32 flex-1 items-center justify-center text-center text-sm text-muted-foreground">
      {children}
    </div>
  )
}
