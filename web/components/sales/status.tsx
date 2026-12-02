import { Badge } from "@/components/ui/badge"
import type { Quote, Request } from "@/lib/api"

const quote = {
  draft: ["Entwurf", "outline"],
  sent: ["Offen", "default"],
  accepted: ["Angenommen", "success"],
  declined: ["Abgelehnt", "destructive"],
  withdrawn: ["Zurückgezogen", "secondary"],
} as const

export function QuoteStatus({ quote: q }: { quote: Quote }) {
  if (q.status === "sent" && q.expired) {
    return <Badge variant="warning">Abgelaufen</Badge>
  }
  const [label, variant] = quote[q.status]
  return <Badge variant={variant}>{label}</Badge>
}

const request = {
  open: ["Offen", "default"],
  quoted: ["Angebot erstellt", "success"],
  closed: ["Geschlossen", "secondary"],
} as const

export function RequestStatus({ status }: { status: Request["status"] }) {
  const [label, variant] = request[status]
  return <Badge variant={variant}>{label}</Badge>
}
