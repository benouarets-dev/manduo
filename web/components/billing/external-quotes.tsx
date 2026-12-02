import { DownloadIcon, FolderKanbanIcon, FolderPlusIcon } from "lucide-react"
import Link from "next/link"

import { DocumentRowActions } from "@/components/billing/document-row-actions"
import { ExternalQuoteStatus } from "@/components/billing/external-quote-status"
import {
  documentFacts,
  documentPositions,
} from "@/components/billing/positions"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextField } from "@/components/field"
import { IconTip } from "@/components/icon-tip"
import { IdempotencyKey } from "@/components/idempotency-key"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { PositionsDialog } from "@/components/positions-dialog"
import { createProjectFromQuote } from "@/components/projects/actions"
import { Button } from "@/components/ui/button"
import { DropdownMenuLinkItem } from "@/components/ui/dropdown-menu"
import type { ExternalQuote, ExternalQuotePage } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatAmount } from "@/lib/money"

function canCreateQuoteProject(quote: ExternalQuote) {
  return ["accepted", "partially_invoiced", "invoiced"].includes(quote.status)
}

/** Führt zum Projekt oder legt es für ein angenommenes Angebot an. */
export function QuoteProject({
  quote,
  createOpen,
}: {
  quote: ExternalQuote
  createOpen?: boolean
}) {
  if (quote.projectId) {
    return (
      <IconTip label="Zum Projekt">
        <Button
          variant="ghost"
          size="icon-sm"
          nativeButton={false}
          render={<Link href={`/projects/${quote.projectId}`} />}
        >
          <FolderKanbanIcon />
        </Button>
      </IconTip>
    )
  }
  if (!canCreateQuoteProject(quote)) {
    return null
  }
  return (
    <CreateDialog
      defaultOpen={createOpen}
      icon={<FolderPlusIcon />}
      trigger="Projekt anlegen"
      title="Projekt anlegen"
      description={`Zu Angebot ${quote.number}.`}
      action={createProjectFromQuote.bind(null, quote.id)}
      submit="Anlegen"
    >
      <IdempotencyKey />
      <TextField
        name="title"
        label="Titel"
        defaultValue={quote.title || quote.number}
        required
      />
      <SelectField
        name="billing"
        label="Abrechnung"
        hint="Später nicht änderbar. Nur bei Stundenabrechnung sieht der Kunde Zeiten."
      >
        <option value="fixed">Festpreis</option>
        <option value="hourly">Stundenabrechnung</option>
      </SelectField>
    </CreateDialog>
  )
}

/** Angebote, die sevDesk führt. */
export function ExternalQuotes({
  page,
  staff,
}: {
  page: ExternalQuotePage
  staff?: boolean
}) {
  return (
    <>
      <ListView>
        <ListToolbar list="externalQuotes" />
        <DataTable
          compact={staff}
          numericColumns={[3, 4]}
          columns={[
            "Nummer",
            "Titel",
            ...(staff ? ["Kunde"] : []),
            ...(!staff ? ["Datum"] : []),
            "Netto",
            "Brutto",
            ...(staff ? ["Datum"] : []),
            "Status",
            "",
          ]}
          empty="Noch keine Angebote."
          rows={page.items.map((quote) => {
            return [
              <Link
                key="n"
                href={`/quotes/${quote.id}`}
                className="font-medium text-kumo-link hover:underline"
              >
                {quote.number || "Entwurf"}
              </Link>,
              quote.title || "–",
              ...(staff
                ? [
                    <Link
                      key="c"
                      href={`/customers/${quote.customerId}`}
                      className="text-kumo-link hover:underline"
                    >
                      {quote.customer}
                    </Link>,
                  ]
                : []),
              ...(!staff ? [formatDate(quote.date)] : []),
              formatAmount(quote.netCents, quote.currency),
              formatAmount(quote.grossCents, quote.currency),
              ...(staff ? [formatDate(quote.date)] : []),
              <ExternalQuoteStatus key="s" quote={quote} staff={staff} />,
              staff ? (
                <DocumentRowActions
                  key="d"
                  href={`/quotes/${quote.id}`}
                  label={quote.number || "Angebotsentwurf"}
                  pdf={
                    quote.hasDocument ? `/quotes/${quote.id}/pdf` : undefined
                  }
                >
                  {quote.projectId ? (
                    <DropdownMenuLinkItem
                      render={<Link href={`/projects/${quote.projectId}`} />}
                    >
                      <FolderKanbanIcon aria-hidden /> Projekt öffnen
                    </DropdownMenuLinkItem>
                  ) : canCreateQuoteProject(quote) ? (
                    <DropdownMenuLinkItem
                      render={
                        <Link href={`/quotes/${quote.id}?project=neu`} />
                      }
                    >
                      <FolderPlusIcon aria-hidden /> Projekt anlegen
                    </DropdownMenuLinkItem>
                  ) : null}
                </DocumentRowActions>
              ) : (
                <div key="d" className="flex justify-end gap-1">
                  <PositionsDialog
                    {...documentPositions(quote)}
                    title={quote.number || "Entwurf"}
                    description={quote.title}
                    status={<ExternalQuoteStatus quote={quote} staff={staff} />}
                    facts={documentFacts(quote, staff)}
                    previewSrc={
                      quote.hasDocument
                        ? `/quotes/${quote.id}/pdf`
                        : undefined
                    }
                    previewBadge="sevDesk-Originaldokument"
                    download={
                      quote.hasDocument
                        ? `/quotes/${quote.id}/pdf`
                        : undefined
                    }
                  />
                  {quote.hasDocument && (
                    <IconTip label={`${quote.number} herunterladen`}>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        nativeButton={false}
                        render={
                          <a href={`/quotes/${quote.id}/pdf`} download />
                        }
                      >
                        <DownloadIcon />
                      </Button>
                    </IconTip>
                  )}
                </div>
              ),
            ]
          })}
        />
        <Pager total={page.total} />
      </ListView>
    </>
  )
}
