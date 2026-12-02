import { DataTable } from "@/components/data-table"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import type { Approval } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

export function Approvals({ approvals }: { approvals: Approval[] }) {
  if (approvals.length === 0) return null
  return (
    <SettingsSection
      title="Freigaben"
      description="Jede Freigabe gilt für genau eine Version und Auswahl."
    >
      <DataTable
        columns={[
          "Version",
          "Betrag",
          "Angefordert",
          "Entscheidung",
          "Kommentar",
        ]}
        empty=""
        rows={approvals.map((approval) => [
          approval.revision,
          `${formatCents(approval.amountCents)} ${approval.basis === "net" ? "netto" : "brutto"}`,
          `${approval.requestedBy}, ${formatDateTime(approval.createdAt)}`,
          approval.decision === null ? (
            <Badge key="d" variant="warning">
              Ausstehend
            </Badge>
          ) : (
            <span key="d" className="flex flex-wrap items-center gap-2">
              <Badge
                variant={
                  approval.decision === "approved" ? "success" : "destructive"
                }
              >
                {approval.decision === "approved" ? "Freigegeben" : "Abgelehnt"}
              </Badge>
              {approval.decidedBy}
            </span>
          ),
          approval.comment || "–",
        ])}
      />
    </SettingsSection>
  )
}
