import { Badge } from "@/components/ui/badge"
import type { ExternalQuote } from "@/lib/api"

const statuses = {
  draft: ["Entwurf", "outline"],
  open: ["Offen", "default"],
  declined: ["Abgelehnt", "destructive"],
  accepted: ["Angenommen", "success"],
  partially_invoiced: ["Teilweise berechnet", "warning"],
  invoiced: ["Berechnet", "success"],
} as const

export function ExternalQuoteStatus({
  quote,
  staff,
}: {
  quote: ExternalQuote
  staff?: boolean
}) {
  const [label, variant] = statuses[quote.status]
  return (
    <span className="flex flex-wrap items-center gap-1.5">
      <Badge variant={variant}>{label}</Badge>
      {staff && quote.transfer === "pending" && (
        <Badge variant="warning">Wird übertragen</Badge>
      )}
      {staff && quote.transfer === "rejected" && (
        <Badge variant="destructive">Entscheidung nicht übernommen</Badge>
      )}
    </span>
  )
}
