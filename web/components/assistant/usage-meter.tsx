import type { Schemas } from "@/lib/api"

const number = new Intl.NumberFormat("de-DE")

/** Verbrauch des laufenden Monats gegen das Nutzungslimit. */
export function UsageMeter({
  status,
  compact = false,
}: {
  status: Pick<Schemas["AssistantStatus"], "tokensUsed" | "tokenLimit">
  compact?: boolean
}) {
  const share = Math.min(1, status.tokensUsed / Math.max(1, status.tokenLimit))
  const percent = Math.round(share * 100)
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>Nutzung diesen Monat</span>
        <span className="tabular-nums">
          {compact
            ? `${percent} %`
            : `${number.format(status.tokensUsed)} von ${number.format(status.tokenLimit)} Tokens (${percent} %)`}
        </span>
      </div>
      <div
        role="meter"
        aria-label="Nutzung des KI-Assistenten diesen Monat"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="h-1.5 overflow-hidden rounded-full bg-muted"
      >
        <div
          className={
            share >= 0.9
              ? "h-full bg-destructive"
              : share >= 0.7
                ? "h-full bg-amber-500"
                : "h-full bg-kumo-brand"
          }
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  )
}
