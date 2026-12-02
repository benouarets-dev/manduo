import type { LucideIcon } from "lucide-react"

import { InfoHint } from "@/components/info-hint"
import { cn } from "@/lib/utils"

/**
 * Header of a page in the style of Kumo's page header block: icon, title (with optional (i) info
 * hint) and optional compact metadata subtitle on the left, actions on the right, a divider below.
 */
export function PageHeader({
  title,
  titleBadge,
  description,
  info,
  icon: Icon,
  children,
  className,
}: {
  title: string
  titleBadge?: React.ReactNode
  /** Kompakte Daten-/Metadatenzeile (z. B. Dokumentnummer, Kunde, Status) auf Detailseiten. */
  description?: string
  /** Optionaler Hilfetext, der dezent hinter einem (i)-Tooltip/Dialog liegt. */
  info?: string
  icon?: LucideIcon
  /** Actions (buttons, dialogs) on the right. */
  children?: React.ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        "flex flex-col gap-4 border-b pb-5 sm:flex-row sm:items-center sm:justify-between",
        className
      )}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-2">
          <h1 className="flex min-w-0 items-center gap-2 text-2xl font-semibold tracking-tight">
            {Icon && (
              <Icon
                className="size-6 shrink-0 text-muted-foreground"
                aria-hidden
              />
            )}
            <span>{title}</span>
            {titleBadge}
          </h1>
          {info && <InfoHint title={title} content={info} />}
        </div>
        {description && (
          <p className="text-sm text-pretty text-muted-foreground">
            {description}
          </p>
        )}
      </div>
      {children && (
        <div className="flex max-w-full shrink-0 flex-wrap items-center gap-2">
          {children}
        </div>
      )}
    </div>
  )
}
