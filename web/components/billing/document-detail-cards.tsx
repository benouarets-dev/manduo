import {
  BanknoteIcon,
  Building2Icon,
  CalendarDaysIcon,
  CircleAlertIcon,
  CircleDotIcon,
  FileTextIcon,
  HashIcon,
  LayersIcon,
  ReceiptTextIcon,
  WalletIcon,
  type LucideIcon,
} from "lucide-react"
import { Fragment, type ReactNode } from "react"

import { Detail, SidebarCard } from "@/components/detail-panel"

import { Badge } from "@/components/ui/badge"
import type { Position, Total } from "@/components/positions-list"
import { cn } from "@/lib/utils"

export function DocumentFactsCard({
  label,
  facts,
  title,
  footer,
}: {
  label: string
  facts: { label: string; value: ReactNode; icon?: LucideIcon }[]
  /** Sichtbare Überschrift, z. B. „Details“ im Detail-Panel. */
  title?: string
  /** Zusatz unter den Fakten, z. B. eigene Felder. */
  footer?: ReactNode
}) {
  if (title) {
    return (
      <SidebarCard title={title}>
        <dl aria-label={label} className="px-4 pb-2">
          {facts.map(({ label, value, icon }) => (
            <Detail key={label} icon={icon ?? factIcon(label)} label={label}>
              <span className="tabular-nums">{value}</span>
            </Detail>
          ))}
        </dl>
        {footer && <div className="border-t px-2.5 pt-2 pb-2">{footer}</div>}
      </SidebarCard>
    )
  }
  return (
    <dl
      aria-label={label}
      className="space-y-2.5 rounded-xl border bg-card px-4 py-4 text-sm sm:px-5"
    >
      {facts.map(({ label, value }) => (
        <div
          key={label}
          className="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] items-baseline gap-4"
        >
          <dt className="wrap-anywhere text-muted-foreground">{label}</dt>
          <dd className="text-right font-medium wrap-anywhere tabular-nums">
            {value}
          </dd>
        </div>
      ))}
    </dl>
  )
}

export function DocumentPositionName({
  name,
  text,
  optional,
}: Pick<Position, "name" | "text" | "optional">) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="flex flex-wrap items-center gap-2 font-semibold text-foreground">
        <span className="wrap-anywhere">{name}</span>
        {optional && <Badge variant="outline">Optional</Badge>}
      </span>
      {text && (
        <span className="text-xs leading-relaxed whitespace-pre-wrap text-muted-foreground">
          {text}
        </span>
      )}
    </div>
  )
}

export function BillingDocumentPositions({
  label,
  positions,
  totals,
  taxNote,
}: {
  label: string
  taxNote?: string
  positions: Position[]
  totals: Total[]
}) {
  return (
    <DocumentPositionsCard
      label={label}
      totals={totals}
      taxNote={taxNote}
      rows={positions.map((position) => [
        <DocumentPositionName key="name" {...position} />,
        position.quantity,
        position.price,
        ...(!taxNote ? [position.tax] : []),
        <div key="net" className="font-medium">
          {position.net}
          {position.discount && (
            <div className="text-xs font-normal text-muted-foreground">
              {position.discount}
            </div>
          )}
        </div>,
      ])}
    />
  )
}

export function DocumentPositionsCard({
  rows,
  totals,
  label,
  embedded = true,
  taxNote,
}: {
  rows: ReactNode[][]
  totals: Total[]
  label: string
  embedded?: boolean
  taxNote?: string
}) {
  const noteIndex = totals.findIndex((total) => total.strong)
  const columns = taxNote
    ? ["Position", "Menge", "Einzelpreis", "Betrag"]
    : ["Position", "Menge", "Einzelpreis", "USt.", "Netto"]
  return (
    <section
      aria-label="Positionen und Summen"
      className={cn(
        "min-w-0",
        embedded
          ? "overflow-hidden rounded-xl border bg-card"
          : "flex flex-col gap-4"
      )}
    >
      {/* Titel und Beschreibung über die volle Breite, Mengen und Beträge darunter. */}
      {rows.length === 0 ? (
        <p className="px-4 py-8 text-center text-sm text-muted-foreground">
          Keine Positionen.
        </p>
      ) : (
        <ol
          className={cn("divide-y", !embedded && "rounded-lg border bg-card")}
        >
          {rows.map(([name, ...values], index) => (
            <li key={index} className="px-4 py-4 sm:px-5">
              {name}
              <dl
                className={cn(
                  "mt-3 grid grid-cols-2 gap-x-6 gap-y-2 text-sm",
                  values.length === 4 ? "sm:grid-cols-4" : "sm:grid-cols-3"
                )}
              >
                {values.map((value, column) => {
                  const last = column === values.length - 1
                  return (
                    <div
                      key={column}
                      className={cn("min-w-0", last && "sm:text-right")}
                    >
                      <dt className="text-xs text-muted-foreground">
                        {columns[column + 1]}
                      </dt>
                      <dd className="tabular-nums">{value}</dd>
                    </div>
                  )
                })}
              </dl>
            </li>
          ))}
        </ol>
      )}
      <div className={cn(embedded && "border-t bg-muted/25 px-4 py-4 sm:px-5")}>
        <dl
          aria-label={label}
          className={cn(
            "ml-auto w-full max-w-sm text-sm",
            !embedded && "overflow-hidden rounded-lg border bg-card pt-2"
          )}
        >
          {totals.map(({ label, value, strong }, index) => (
            <Fragment key={label}>
              {taxNote && index === noteIndex && (
                <div
                  className={cn(
                    "py-1 text-xs text-muted-foreground",
                    !embedded && "px-4"
                  )}
                >
                  <dt className="sr-only">Steuerhinweis</dt>
                  <dd>{taxNote}</dd>
                </div>
              )}
              <div
                className={cn(
                  "flex items-baseline justify-between gap-4 py-1",
                  !embedded && "px-4",
                  strong && "mt-2 border-t pt-3 font-semibold",
                  strong && !embedded && "bg-muted/50 pb-3"
                )}
              >
                <dt className={strong ? undefined : "text-muted-foreground"}>
                  {label}
                </dt>
                <dd
                  className={cn("text-right tabular-nums", strong && "text-lg")}
                >
                  {value}
                </dd>
              </div>
            </Fragment>
          ))}
        </dl>
      </div>
    </section>
  )
}

/** Symbol einer Beleg-Zeile nach ihrer Bezeichnung, damit alle Panels gleich aussehen. */
function factIcon(label: string): LucideIcon {
  const l = label.toLowerCase()
  if (l === "kunde") return Building2Icon
  if (l === "betrag" || l.includes("summe")) return WalletIcon
  if (l === "offen") return CircleAlertIcon
  if (l === "status") return CircleDotIcon
  if (l.includes("nummer") || l.includes("nr.")) return HashIcon
  if (l === "version") return LayersIcon
  if (l === "abrechnung" || l.includes("zahlung")) return BanknoteIcon
  if (l.includes("art")) return ReceiptTextIcon
  if (
    l.includes("datum") ||
    l.includes("bis") ||
    l.includes("am") ||
    l.includes("fällig") ||
    l.includes("zeitraum")
  )
    return CalendarDaysIcon
  return FileTextIcon
}
