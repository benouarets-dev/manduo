import type { LucideIcon } from "lucide-react"
import Link from "next/link"

/** Section of a dashboard page: title, optional "view all" link, content. */
export function DashboardSection({
  title,
  more,
  children,
}: {
  title: string
  more?: { href: string; label: string }
  children: React.ReactNode
}) {
  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-baseline justify-between gap-4">
        <h2 className="text-base font-semibold">{title}</h2>
        {more && (
          <Link
            href={more.href}
            className="text-sm text-kumo-link hover:underline"
          >
            {more.label}
          </Link>
        )}
      </div>
      {children}
    </section>
  )
}

/** A key figure in its own card. */
export function MetricCard({
  label,
  value,
  href,
  icon: Icon,
  description,
}: {
  label: string
  value: React.ReactNode
  href?: string
  icon?: LucideIcon
  description?: React.ReactNode
}) {
  const body = (
    <>
      <span
        className={
          Icon
            ? "flex items-center justify-between gap-2 text-xs font-medium text-muted-foreground"
            : "text-xs text-muted-foreground"
        }
      >
        {label}
        {Icon && <Icon aria-hidden className="size-4 shrink-0" />}
      </span>
      <span
        className={
          description
            ? "flex min-h-8 items-center text-2xl font-semibold tabular-nums"
            : "text-2xl font-semibold tabular-nums"
        }
      >
        {value}
      </span>
      {description && (
        <span className="text-xs text-muted-foreground">{description}</span>
      )}
    </>
  )
  const cardClass = Icon
    ? `flex flex-col gap-2 rounded-xl border bg-card p-4${description ? " min-h-28" : ""}`
    : "flex flex-col gap-1 rounded-lg border bg-card px-4 py-3"
  return href ? (
    <Link
      href={href}
      className={`${cardClass} transition-colors hover:bg-muted`}
    >
      {body}
    </Link>
  ) : (
    <div className={cardClass}>{body}</div>
  )
}
