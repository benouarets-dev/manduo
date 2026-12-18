"use client"

import { DownloadIcon, FileCode2Icon, SendIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { bulkDeliverInvoices } from "@/components/billing/invoice-bulk-actions"
import { BulkBarFrame, useBulkSelection } from "@/components/bulk-selection"
import { ConfirmAction } from "@/components/confirm-action"
import { Button } from "@/components/ui/button"

/** Sammelaktionen der Rechnungsliste: PDFs und E-Rechnungen als ZIP, Versand per E-Mail. */
export function InvoiceBulkBar({ canDeliver }: { canDeliver: boolean }) {
  const bulk = useBulkSelection()
  const router = useRouter()
  const [pending, startTransition] = React.useTransition()
  const ids = bulk ? [...bulk.selected] : []
  const n = ids.length
  const zip = (kind: "pdf" | "einvoice") =>
    `/invoices/bulk?kind=${kind}&ids=${ids.map(encodeURIComponent).join(",")}`

  return (
    <BulkBarFrame noun={["Rechnung", "Rechnungen"]}>
      <Button
        size="sm"
        variant="outline"
        nativeButton={false}
        render={<a href={zip("pdf")} download />}
      >
        <DownloadIcon aria-hidden /> PDFs (ZIP)
      </Button>
      <Button
        size="sm"
        variant="outline"
        nativeButton={false}
        render={<a href={zip("einvoice")} download />}
      >
        <FileCode2Icon aria-hidden /> E-Rechnungen (ZIP)
      </Button>
      {canDeliver && (
        <ConfirmAction
          size="sm"
          variant="outline"
          confirmVariant="default"
          pending={pending}
          title={`${n} ${n === 1 ? "Rechnung" : "Rechnungen"} per E-Mail versenden?`}
          confirm="Jede ausgestellte Rechnung geht an die E-Mail-Adresse des Kunden, mit dem Standardtext wie beim Einzelversand. Entwürfe werden nicht ausgestellt und übersprungen, ebenso Kunden ohne E-Mail-Adresse."
          confirmLabel="Versenden"
          onConfirm={() =>
            startTransition(async () => {
              const result = await bulkDeliverInvoices(ids)
              if (result.error) toast.error(result.error)
              if (result.sent > 0)
                toast.success(
                  `${result.sent} ${result.sent === 1 ? "Rechnung" : "Rechnungen"} versendet.`
                )
              if (result.skipped.length > 0)
                toast.warning(
                  `${result.skipped.length} nicht versendet: ${result.skipped
                    .map((s) => `${s.label} (${s.reason})`)
                    .join(", ")}.`,
                  { duration: 15_000 }
                )
              bulk?.clear()
              router.refresh()
            })
          }
        >
          <SendIcon aria-hidden /> Per E-Mail versenden
        </ConfirmAction>
      )}
    </BulkBarFrame>
  )
}
