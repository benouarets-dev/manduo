import { CheckIcon } from "lucide-react"

import { formatCents } from "@/lib/money"
import { cn } from "@/lib/utils"

import { isEmpty } from "./logic"
import type { Property } from "./types"

const number = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 2 })
const day = new Intl.DateTimeFormat("de-DE", { dateStyle: "medium" })

/** Graue Pill wie Notions Auswahl-Tags; Systemstatus tragen einen kleinen Punkt. */
export function Tag({
  children,
  dot,
  className,
}: {
  children: React.ReactNode
  dot?: boolean
  className?: string
}) {
  return (
    <span
      className={cn(
        "inline-flex max-w-full items-center gap-1.5 truncate rounded-sm bg-muted px-1.5 py-0.5 text-[13px] leading-4 text-foreground",
        className
      )}
    >
      {dot && (
        <span
          aria-hidden
          className="size-1.5 shrink-0 rounded-full bg-muted-foreground"
        />
      )}
      {children}
    </span>
  )
}

/** Darstellung eines Werts in Tabelle, Board und Kalender. */
export function Value({
  property,
  value,
}: {
  property: Property
  value: unknown
}) {
  if (isEmpty(value)) return null
  switch (property.type) {
    case "number":
      return (
        <span className="tabular-nums">{number.format(Number(value))}</span>
      )
    case "currency":
      return <span className="tabular-nums">{formatCents(Number(value))}</span>
    case "date": {
      const s = String(value).slice(0, 10)
      const d = new Date(`${s}T12:00:00`)
      return <span>{Number.isNaN(d.getTime()) ? s : day.format(d)}</span>
    }
    case "boolean":
      return value === true ? (
        <CheckIcon aria-label="Ja" className="size-4" />
      ) : null
    case "select":
      return (
        <Tag dot={!property.custom}>
          {property.labels?.[String(value)] ?? String(value)}
        </Tag>
      )
    case "multi_select":
      return (
        <span className="flex flex-wrap gap-1">
          {(value as string[]).map((v) => (
            <Tag key={v}>{property.labels?.[v] ?? v}</Tag>
          ))}
        </span>
      )
    default:
      return <span className="truncate">{String(value)}</span>
  }
}
