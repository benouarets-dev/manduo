import { Fragment } from "react"

import { Badge } from "@/components/ui/badge"

export type Position = {
  name: string
  text?: string
  quantity: string
  price: string
  /** Leer, wenn ein Steuersatz für alle gilt; er steht dann bei den Summen. */
  tax?: string
  net: string
  discount?: string
  optional?: boolean
}

export type Total = { label: string; value: string; strong?: boolean }

/** Positionen und Summen eines Belegs; auf schmalen Bildschirmen gestapelt. */
export function PositionsList({
  positions,
  totals,
  taxNote,
}: {
  positions: Position[]
  totals: Total[]
  taxNote?: string
}) {
  const tax = positions.some((position) => position.tax)
  const columns = tax
    ? "sm:grid-cols-[1.5rem_minmax(0,1fr)_7rem_6rem_3.5rem_7rem]"
    : "sm:grid-cols-[1.5rem_minmax(0,1fr)_7rem_6rem_7rem]"
  const number = "text-sm tabular-nums sm:text-right"
  const noteIndex = totals.findIndex((total) => total.strong)
  return (
    <div className="overflow-hidden rounded-lg border bg-card">
      <div
        aria-hidden
        className={`hidden gap-x-4 border-b bg-kumo-recessed px-4 py-2 text-xs font-medium text-muted-foreground sm:grid ${columns}`}
      >
        <span>#</span>
        <span>Position</span>
        <span className="text-right">Menge</span>
        <span className="text-right">Einzelpreis</span>
        {tax && <span className="text-right">USt.</span>}
        <span className="text-right">{taxNote ? "Betrag" : "Netto"}</span>
      </div>
      {positions.length === 0 && (
        <p className="px-4 py-6 text-center text-sm text-muted-foreground">
          Keine Positionen.
        </p>
      )}
      <ol className="divide-y">
        {positions.map((position, index) => (
          <li
            key={index}
            className={`grid grid-cols-2 gap-x-4 gap-y-2 px-4 py-4 ${columns}`}
          >
            <span className="hidden text-sm text-muted-foreground tabular-nums sm:block">
              {index + 1}
            </span>
            <div className="col-span-2 flex min-w-0 flex-col gap-1.5 sm:col-span-1">
              <span className="flex flex-wrap items-center gap-2 text-sm font-semibold break-words text-foreground">
                {position.name}
                {position.optional && <Badge variant="outline">Optional</Badge>}
              </span>
              {position.text && (
                <span className="text-xs leading-relaxed break-words whitespace-pre-line text-muted-foreground">
                  {position.text}
                </span>
              )}
            </div>
            <span className={number}>{position.quantity}</span>
            <span className={`text-right ${number}`}>{position.price}</span>
            {tax && (
              <span className={number}>
                <span className="text-muted-foreground sm:hidden">USt. </span>
                {position.tax}
              </span>
            )}
            <span
              className={`text-right font-medium ${number} ${tax ? "" : "col-span-2 sm:col-span-1"} ${position.optional ? "text-muted-foreground" : ""}`}
            >
              {position.net}
            </span>
          </li>
        ))}
      </ol>
      <dl className="flex flex-col gap-1.5 border-t bg-kumo-recessed px-4 py-4 text-sm sm:ml-auto">
        {totals.map(({ label, value, strong }, index) => (
          <Fragment key={label}>
            {taxNote && index === noteIndex && (
              <div className="ml-auto w-full max-w-xs text-xs text-muted-foreground">
                <dt className="sr-only">Steuerhinweis</dt>
                <dd>{taxNote}</dd>
              </div>
            )}
            <div
              className={`ml-auto flex w-full max-w-xs justify-between gap-4 ${strong ? "border-t pt-2 text-base font-semibold" : ""}`}
            >
              <dt className={strong ? "" : "text-muted-foreground"}>{label}</dt>
              <dd className="tabular-nums">{value}</dd>
            </div>
          </Fragment>
        ))}
      </dl>
    </div>
  )
}
