import { cn } from "cn"

import { InfoHint } from "@/components/info-hint"

/** Titled group on a settings page: heading (with optional (i) info hint) above, content below. */
export function SettingsSection({
  title,
  description,
  subtitle,
  action,
  children,
}: {
  title: string
  /** Erklärender Hilfstext – wird dezent hinter einem (i)-Button angezeigt. */
  description?: React.ReactNode
  /** Sichtbare Daten-/Statuszeile direkt unter der Überschrift (z. B. Einleitungstext eines Angebots). */
  subtitle?: React.ReactNode
  /** Button on the right of the heading, e.g. "Invite". */
  action?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="flex flex-col gap-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <div className="flex items-center gap-1.5">
            <h2 className="min-w-0 text-base leading-tight font-semibold wrap-anywhere">
              {title}
            </h2>
            {description && <InfoHint title={title} content={description} />}
          </div>
          {subtitle && (
            <p className="text-sm text-muted-foreground">{subtitle}</p>
          )}
        </div>
        {action}
      </div>
      {children}
    </section>
  )
}

/** Card with divided rows (`SettingsRow`). */
export function SettingsCard({ children }: { children: React.ReactNode }) {
  return <div className="divide-y rounded-lg border bg-card">{children}</div>
}

/** One setting: label (with optional (i) info hint) left, control right. */
export function SettingsRow({
  label,
  description,
  subtitle,
  children,
  className,
}: {
  label: string
  /** Erklärender Hilfstext – wird dezent hinter einem (i)-Button angezeigt. */
  description?: React.ReactNode
  /** Sichtbare dynamische Status-/Metadatenzeile (z. B. aktueller Stundensatz-Ursprung oder Hash). */
  subtitle?: React.ReactNode
  children?: React.ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        "flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between",
        className
      )}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="inline-flex items-center gap-1.5 text-sm font-medium">
          <span className="min-w-0 wrap-anywhere">{label}</span>
          {description && <InfoHint title={label} content={description} />}
        </span>
        {subtitle && (
          <span className="text-xs text-muted-foreground">{subtitle}</span>
        )}
      </div>
      {children && (
        <div className="min-w-0 wrap-anywhere sm:max-w-[65%]">{children}</div>
      )}
    </div>
  )
}
