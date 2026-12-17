import { cn } from "cn"
import * as React from "react"

/** Leerer Zustand: Symbol, Titel, kurzer Text und optional die nächste Aktion. */
function Empty({
  icon,
  title,
  description,
  contents,
  className,
}: {
  icon?: React.ReactNode
  title: React.ReactNode
  description?: React.ReactNode
  contents?: React.ReactNode
  className?: string
}) {
  return (
    <div
      data-slot="empty"
      className={cn(
        "flex flex-col items-center justify-center gap-2 px-6 py-12 text-center",
        className
      )}
    >
      {icon && <div className="mb-1">{icon}</div>}
      <p className="text-sm font-medium">{title}</p>
      {description && (
        <p className="max-w-sm text-sm text-pretty text-muted-foreground">
          {description}
        </p>
      )}
      {contents && <div className="mt-3">{contents}</div>}
    </div>
  )
}

export { Empty }
