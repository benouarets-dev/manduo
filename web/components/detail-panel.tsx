import type { LucideIcon } from "lucide-react"

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"

/*
 * Bausteine der Detail-Panels rechts (Ticket, Projekt, Kunde, Beleg): eine Karte mit Überschrift
 * und Zeilen aus Symbol, Bezeichnung links und Wert rechts. Alle Panels nutzen dieselben, damit
 * Dichte und Ausrichtung überall gleich sind.
 */

export function SidebarCard({
  icon: Icon,
  title,
  count,
  action,
  children,
}: {
  icon?: LucideIcon
  title: string
  count?: number
  /** Kleine Aktion rechts in der Kopfzeile, etwa „Bearbeiten“. */
  action?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <div className="flex min-h-11 items-center gap-2.5 px-4 pt-2 pb-1">
        {Icon && (
          <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" />
        )}
        <h2 className="text-sm font-semibold">{title}</h2>
        {count !== undefined && (
          <span className="ml-auto rounded-full border bg-card px-2 py-0.5 text-xs text-muted-foreground tabular-nums">
            {count}
          </span>
        )}
        {action && <div className="-mr-2 ml-auto">{action}</div>}
      </div>
      {children}
    </section>
  )
}

export function Detail({
  icon: Icon,
  label,
  tooltip,
  children,
}: {
  icon: LucideIcon
  label: string
  tooltip?: string
  children: React.ReactNode
}) {
  const layout =
    "grid min-h-10 grid-cols-[minmax(6.5rem,auto)_minmax(0,1fr)] items-center gap-2 py-1.5"
  const content = (
    <>
      <dt className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
        <Icon aria-hidden className="size-4 shrink-0" />
        {label}
      </dt>
      <dd className="min-w-0 justify-self-end text-right text-sm font-medium wrap-anywhere">
        {children}
      </dd>
    </>
  )
  if (!tooltip) return <div className={layout}>{content}</div>
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <div
            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- Tooltip muss per Tastatur erreichbar sein
            tabIndex={0}
            className={`${layout} cursor-help rounded-md focus-visible:outline-2 focus-visible:outline-ring`}
          />
        }
      >
        {content}
      </TooltipTrigger>
      <TooltipContent align="end">{tooltip}</TooltipContent>
    </Tooltip>
  )
}
