import { Badge } from "@/components/ui/badge"
import type { Customer } from "@/lib/api"

/** Stand der Übertragung nach sevDesk. */
export function TransferBadge({ customer }: { customer: Customer }) {
  if (customer.transfer === "none") return null
  return customer.transfer === "failed" ? (
    <Badge variant="destructive">Übertragung fehlgeschlagen</Badge>
  ) : (
    <Badge variant="warning">Wird übertragen</Badge>
  )
}
