import { Badge } from "@/components/ui/badge"
import type { StalwartMailbox } from "@/lib/api"
import { formatDate } from "@/lib/dates"

export const mailboxBillingCycles = {
  monthly: "Monatlich",
  yearly: "Jährlich",
  one_time: "Einmalig",
}

export const packageBillingPeriodNote = {
  monthly: "Monatsabos beginnen regulär am Monatsersten. Bei einem späteren Start werden die verbleibenden Tage des ersten Monats anteilig berechnet.",
  yearly: "Der reguläre Jahreszeitraum beginnt am 1. Januar. Bei einer späteren Buchung zahlst du anteilig vom Buchungstag bis einschließlich 31. Dezember.",
  one_time: "Das Paket wird einmalig berechnet.",
}

export function formatMB(mb: number): string {
  if (mb >= 1024) {
    const gb = mb / 1024
    return `${Number.isInteger(gb) ? gb : gb.toFixed(1).replace(".", ",")} GB`
  }
  return `${mb} MB`
}

export function UsageBar({ used, total }: { used: number; total: number }) {
  if (total <= 0) return null
  const percent = Math.min(100, (used / total) * 100)
  return (
    <div
      aria-hidden
      className="h-1 w-full overflow-hidden rounded-full bg-muted"
    >
      <div
        className={`h-full rounded-full ${used > total ? "bg-destructive" : percent >= 90 ? "bg-muted-foreground" : "bg-primary"}`}
        style={{ width: `${percent}%`, minWidth: used > 0 ? 2 : undefined }}
      />
    </div>
  )
}

export function MailListCell({
  primary,
  secondary,
  children,
}: {
  primary: React.ReactNode
  secondary?: React.ReactNode
  children?: React.ReactNode
}) {
  return (
    <div className="space-y-0.5 whitespace-normal">
      <div className="font-medium wrap-anywhere">{primary}</div>
      {secondary && (
        <div className="text-xs wrap-anywhere text-muted-foreground">
          {secondary}
        </div>
      )}
      {children}
    </div>
  )
}

export function MailboxName({ mailbox }: { mailbox: StalwartMailbox }) {
  const { displayName, email, aliases } = mailbox
  return (
    <MailListCell
      primary={email}
      secondary={displayName !== email ? displayName : undefined}
    >
      {aliases.length > 0 && (
        <details className="text-xs text-muted-foreground">
          <summary className="w-fit cursor-pointer rounded-sm hover:text-foreground">
            {aliases.length} {aliases.length === 1 ? "Alias" : "Aliase"}
          </summary>
          <ul className="mt-1 space-y-0.5">
            {aliases.map((alias) => (
              <li key={alias} className="wrap-anywhere">
                {alias}
              </li>
            ))}
          </ul>
        </details>
      )}
    </MailListCell>
  )
}

export function MailboxStorage({
  used,
  quota,
}: {
  used: number
  quota: number
}) {
  return (
    <div className="w-32 max-w-full space-y-1 whitespace-nowrap tabular-nums">
      <div className="font-medium">{formatMB(used)} belegt</div>
      <div className="text-xs text-muted-foreground">
        {quota > 0 ? `${formatMB(quota)} Limit` : "Kein Limit gemeldet"}
      </div>
      <UsageBar used={used} total={quota} />
    </div>
  )
}

export function MailStatus({ status }: { status: string }) {
  return (
    <Badge variant={status === "active" ? "success" : "destructive"}>
      {status === "active" ? "Aktiv" : "Gesperrt"}
    </Badge>
  )
}

export function MailboxContract({
  plan,
}: {
  plan: StalwartMailbox["package"]
}) {
  if (!plan) return <span className="text-xs text-muted-foreground">–</span>
  return (
    <div className="space-y-0.5 whitespace-normal">
      <div className="font-medium">{plan.name}</div>
      {plan.status !== "active" && (
        <Badge variant="warning">
          {plan.status === "cancelled" ? "Gekündigt" : "Pausiert"}
        </Badge>
      )}
      <div className="text-xs text-muted-foreground">
        {mailboxBillingCycles[plan.billingCycle]} ·{" "}
        {plan.endsOn
          ? `${formatDate(plan.startsOn)} bis ${formatDate(plan.endsOn)}`
          : `ab ${formatDate(plan.startsOn)}, unbefristet`}
      </div>
      {plan.nextPaymentOn && (
        <div className="text-xs">
          Nächste Zahlung:{" "}
          <time dateTime={plan.nextPaymentOn}>
            {formatDate(plan.nextPaymentOn)}
          </time>
        </div>
      )}
    </div>
  )
}
