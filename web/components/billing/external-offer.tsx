import { DownloadIcon, FileTextIcon } from "lucide-react"

import { externalAction, externalDecide } from "./actions"
import { ActionForm } from "@/components/action-form"
import { ExternalQuoteStatus } from "@/components/billing/external-quote-status"
import { QuoteProject } from "@/components/billing/external-quotes"
import {
  BillingDocumentPositions,
  DocumentFactsCard,
} from "@/components/billing/document-detail-cards"
import { DocumentDetailLayout } from "@/components/billing/document-detail-layout"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import {
  documentFacts,
  documentPositions,
} from "@/components/billing/positions"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextAreaField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { PositionsList } from "@/components/positions-list"
import { SettingsSection } from "@/components/settings-list"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { ExternalOffer } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatAmount } from "@/lib/money"

function hint(offer: ExternalOffer): [string, string] | null {
  if (offer.status !== "open" || !offer.required) return null
  switch (offer.state) {
    case "pending":
      return offer.canDecide
        ? [
            "Deine Freigabe ist gefragt",
            "Bitte prüfe das Angebot und entscheide.",
          ]
        : [
            "Freigabe ausstehend",
            "Sobald sie erteilt ist, kann das Angebot angenommen werden.",
          ]
    case "approved":
      return ["Freigegeben", "Das Angebot kann angenommen werden."]
    case "rejected":
      return ["Freigabe abgelehnt", "Du kannst die Freigabe erneut anfordern."]
    default:
      return [
        "Freigabe nötig",
        "Der Betrag erreicht die Grenze eurer Freigaberegel.",
      ]
  }
}

/** Angebot mit Positionen; im Portal mit Annahme und Freigabe. */
export function ExternalOfferView({
  offer,
  staff,
  createProjectOpen,
}: {
  offer: ExternalOffer
  staff?: boolean
  createProjectOpen?: boolean
}) {
  const { id, revision } = offer
  const amount = (cents: number) => formatAmount(cents, offer.currency)
  const notice = staff ? null : hint(offer)
  const facts = documentFacts(offer, staff)
  if (offer.decidedBy && offer.transfer !== "rejected") {
    facts.push({ label: "Entschieden von", value: offer.decidedBy })
  }
  if (offer.approvedBy && offer.transfer !== "rejected") {
    facts.push({ label: "Freigegeben von", value: offer.approvedBy })
  }
  return (
    <>
      <PageHeader
        icon={FileTextIcon}
        title={offer.title || offer.number}
        description={staff ? undefined : offer.number}
      >
        {!staff && <ExternalQuoteStatus quote={offer} staff={staff} />}
        {staff && <QuoteProject quote={offer} createOpen={createProjectOpen} />}
        {offer.hasDocument && (
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={`/quotes/${id}/pdf`} download />}
          >
            <DownloadIcon />
            PDF
          </Button>
        )}
      </PageHeader>
      {offer.transferError && (
        <Alert variant="destructive">
          <AlertTitle>Entscheidung des Kunden nicht übertragen</AlertTitle>
          <AlertDescription>{offer.transferError}</AlertDescription>
        </Alert>
      )}
      {notice && (
        <Alert>
          <AlertTitle>{notice[0]}</AlertTitle>
          <AlertDescription>{notice[1]}</AlertDescription>
        </Alert>
      )}
      <DocumentDetailLayout
        preview={
          offer.hasDocument ? (
            <PdfDocumentViewer
              src={`/quotes/${id}/pdf`}
              title="Angebotsvorschau"
              badge="sevDesk"
            />
          ) : (
            <p className="rounded-xl border border-dashed p-6 text-sm text-muted-foreground">
              Für dieses Angebot ist noch kein PDF verfügbar.
            </p>
          )
        }
      >
        {staff ? (
          <>
            <DocumentFactsCard
              label="Angebotsdetails"
              facts={[
                ...facts.slice(0, 1),
                { label: "Angebotsnummer", value: offer.number },
                {
                  label: "Status",
                  value: <ExternalQuoteStatus quote={offer} staff />,
                },
                ...facts.slice(1),
              ]}
            />
            <BillingDocumentPositions
              label="Angebotssummen"
              {...documentPositions(offer, { showLineTax: true })}
            />
          </>
        ) : (
          <>
            <dl className="flex flex-wrap gap-x-10 gap-y-3">
              {facts.map((fact) => (
                <div key={fact.label} className="flex flex-col gap-0.5">
                  <dt className="text-xs text-muted-foreground">
                    {fact.label}
                  </dt>
                  <dd className="text-sm font-medium">{fact.value}</dd>
                </div>
              ))}
            </dl>
            <PositionsList {...documentPositions(offer)} />
          </>
        )}
        {!staff && (
          <div
            key={`${revision}-${offer.status}-${offer.state}`}
            className="flex flex-wrap justify-end gap-2"
          >
            {offer.canDecline && (
              <ActionForm
                action={externalAction.bind(null, id, "decline", revision)}
                submit="Angebot ablehnen"
                variant="outline"
                confirm="Das Angebot wird endgültig abgelehnt."
              />
            )}
            {offer.canDecide && (
              <>
                <CreateDialog
                  outline
                  trigger="Freigabe ablehnen"
                  title="Freigabe ablehnen"
                  action={externalDecide.bind(null, id, revision, false)}
                  submit="Ablehnen"
                >
                  <TextAreaField
                    name="comment"
                    label="Begründung"
                    maxLength={1000}
                  />
                </CreateDialog>
                <ActionForm
                  action={externalDecide.bind(null, id, revision, true)}
                  submit={`${amount(offer.netCents)} netto freigeben`}
                />
              </>
            )}
            {offer.canRequest && (
              <ActionForm
                action={externalAction.bind(null, id, "approval", revision)}
                submit="Freigabe anfordern"
              />
            )}
            {offer.canAccept && (
              <ActionForm
                action={externalAction.bind(null, id, "accept", revision)}
                submit="Zahlungspflichtig beauftragen"
                confirm={`Auftrag über ${amount(offer.grossCents)} brutto verbindlich erteilen.`}
                confirmVariant="default"
              />
            )}
          </div>
        )}
        {offer.approvals.length > 0 && (
          <SettingsSection
            title="Freigaben"
            description="Jede Freigabe gilt für genau einen Stand des Angebots."
          >
            <DataTable
              columns={["Betrag", "Angefordert", "Entscheidung", "Kommentar"]}
              empty=""
              rows={offer.approvals.map((approval) => [
                `${amount(approval.amountCents)} ${approval.basis === "net" ? "netto" : "brutto"}`,
                `${approval.requestedBy}, ${formatDateTime(approval.createdAt)}`,
                <span key="d" className="flex flex-wrap items-center gap-2">
                  <Badge
                    variant={
                      approval.decision === null
                        ? "warning"
                        : approval.decision === "approved"
                          ? "success"
                          : "destructive"
                    }
                  >
                    {approval.decision === null
                      ? "Ausstehend"
                      : approval.decision === "approved"
                        ? "Freigegeben"
                        : "Abgelehnt"}
                  </Badge>
                  {approval.decidedBy}
                  {!approval.current && (
                    <Badge variant="outline">Früherer Stand</Badge>
                  )}
                </span>,
                approval.comment || "–",
              ])}
            />
          </SettingsSection>
        )}
      </DocumentDetailLayout>
    </>
  )
}
