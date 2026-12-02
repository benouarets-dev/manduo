import { ArrowUpRightIcon } from "lucide-react"
import Link from "next/link"

import { uploadVersion } from "@/components/collab/actions"
import { CreateDialog } from "@/components/create-dialog"
import { FileField } from "@/components/file-field"
import { UploadDialog } from "@/components/collab/documents"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { CustomerFilePage } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { customerDocumentKinds } from "@/lib/filters"

const statusLabels: Record<string, string> = {
  draft: "Entwurf",
  sent: "Versendet",
  accepted: "Angenommen",
  declined: "Abgelehnt",
  withdrawn: "Zurückgezogen",
  open: "Offen",
  partially_paid: "Teilweise bezahlt",
  paid: "Bezahlt",
  cancelled: "Storniert",
}

const visibilityLabels: Record<string, string> = {
  internal: "Intern",
  customer: "Kunde",
  contacts: "Ausgewählte Kontakte",
}

export function CustomerFiles({
  customerId,
  page,
  canUpload,
  portal = false,
}: {
  customerId?: string
  page: CustomerFilePage
  canUpload: boolean
  portal?: boolean
}) {
  return (
    <section aria-label="Dokumente und Geschäftsbriefe" className="space-y-3">
      {!portal && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">
            Dokumente &amp; Geschäftsbriefe
          </h2>
          {canUpload && <UploadDialog staff outline customer={customerId} />}
        </div>
      )}
      <ListView>
      <ListToolbar
        list={portal ? "portalFiles" : "customerFiles"}
        param={portal ? "page" : "documents"}
      />
      <DataTable
        columns={[
          "Titel",
          "Art",
          "Datum",
          ...(!portal ? ["Sichtbarkeit", "Status"] : []),
          "",
        ]}
        empty="Keine passenden Dokumente oder Geschäftsbriefe."
        rows={page.items.map((file) => {
          const isLetter = file.kind === "letter"
          const href = isLetter
            ? `/letters/${file.id}/pdf`
            : `/documents/${file.id}`
          return [
            <div key="title" className="min-w-32 whitespace-normal">
              <Link
                className="font-medium text-kumo-link hover:underline"
                href={isLetter ? `${href}?inline=1` : href}
                target={isLetter ? "_blank" : undefined}
                rel={isLetter ? "noreferrer" : undefined}
              >
                {file.title}
              </Link>
              {file.reference && file.title !== file.reference && (
                <p className="text-xs wrap-anywhere text-muted-foreground">
                  {file.reference}
                </p>
              )}
            </div>,
            <Badge key="kind" variant={isLetter ? "secondary" : "outline"}>
              {isLetter ? "Geschäftsbrief" : "Dokument"}
            </Badge>,
            formatDate(file.date),
            ...(!portal
              ? [
                  visibilityLabels[file.visibility] ?? file.visibility,
                  file.status
                    ? (statusLabels[file.status] ?? file.status)
                    : "–",
                ]
              : []),
            <div key="file" className="flex items-center gap-1">
              {portal && !isLetter && canUpload && (
                <CreateDialog
                  compact
                  trigger="Neue Version"
                  title={`Neue Version für „${file.title}“`}
                  action={uploadVersion.bind(null, file.id)}
                  submit="Hochladen"
                >
                  <FileField required />
                </CreateDialog>
              )}
              <Button
                variant="ghost"
                size="sm"
                nativeButton={false}
                render={<a href={isLetter ? href : `${href}/file`} download />}
              >
                {isLetter ? "PDF laden" : "Download"}
                <ArrowUpRightIcon aria-hidden />
              </Button>
            </div>,
          ]
        })}
      />
      <Pager total={page.total} param={portal ? "page" : "documents"} />
      </ListView>
    </section>
  )
}

export function CustomerDocuments({ page }: { page: CustomerFilePage }) {
  return (
    <ListView aria-label="Dokumente">
      <ListToolbar list="customerDocumentRecords" param="documents" />
      <DataTable
        columns={["Titel", "Nummer", "Art", "Datum"]}
        empty="Keine passenden Dokumente."
        rows={page.items.map((file) => {
          const kind = customerDocumentKinds[file.kind]
          const title = file.title || kind
          const href = customerDocumentHref(file)
          return [
            href ? (
              <Link
                key="title"
                href={href}
                className="font-medium whitespace-normal text-kumo-link hover:underline"
                target={file.kind === "letter" ? "_blank" : undefined}
                rel={file.kind === "letter" ? "noreferrer" : undefined}
              >
                {title}
              </Link>
            ) : (
              <span key="title" className="font-medium whitespace-normal">
                {title}
              </span>
            ),
            file.kind === "document" ? "–" : file.reference || "–",
            <Badge key="kind" variant="outline">
              {kind}
            </Badge>,
            formatDate(file.date),
          ]
        })}
      />
      <Pager total={page.total} param="documents" />
    </ListView>
  )
}

function customerDocumentHref({ id, kind }: CustomerFilePage["items"][number]) {
  switch (kind) {
    case "document":
      return `/documents/${id}`
    case "letter":
      return `/letters/${id}/pdf?inline=1`
    case "quote":
      return `/quotes/${id}`
    case "order":
    case "expense":
      return undefined
    default:
      return `/invoices/${id}`
  }
}
