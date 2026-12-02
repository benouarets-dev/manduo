import { FileTextIcon } from "lucide-react"
import type { Metadata } from "next"

import { ActionForm } from "@/components/action-form"
import { ExternalOfferView } from "@/components/billing/external-offer"
import { DocumentDetailLayout } from "@/components/billing/document-detail-layout"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import { CreateDialog } from "@/components/create-dialog"
import { TextAreaField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { billingLabels } from "@/components/projects/billing"
import { decide, offerAction } from "@/components/sales/actions"
import { Approvals } from "@/components/sales/approvals"
import { QuotePDFButton } from "@/components/sales/quote-pdf-button"
import { QuoteItems } from "@/components/sales/quote-items"
import { QuoteStatus } from "@/components/sales/status"
import { SettingsSection } from "@/components/settings-list"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { api, load, type ExternalOffer, type Offer } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Angebot" }

function hint(offer: Offer) {
  if (offer.status !== "sent" || offer.expired || !offer.required) return null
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

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/quotes/[id]">) {
  const me = await getPortalMe()
  if (!me) return null
  const [{ id }, { selection: raw }] = await Promise.all([params, searchParams])
  if (me.managed) {
    return (
      <ExternalOfferView
        offer={await load(
          api<ExternalOffer>(
            `/v1/portal/external-quotes/${encodeURIComponent(id)}`
          )
        )}
      />
    )
  }
  const query =
    typeof raw === "string" ? `?${new URLSearchParams({ selection: raw })}` : ""
  const offer = await load(
    api<Offer>(`/v1/portal/quotes/${encodeURIComponent(id)}${query}`)
  )
  const { revision, selection } = offer
  const open = offer.status === "sent" && !offer.expired
  const state = `${offer.version}-${selection.join()}-${offer.state}`
  const notice = hint(offer)
  return (
    <>
      <PageHeader
        icon={FileTextIcon}
        title={offer.title || "Angebot"}
        description={`${offer.number} · Version ${revision} · ${billingLabels[offer.billing]} · Vom ${formatDate(offer.date)} · Gültig bis ${formatDate(offer.validUntil)}`}
      >
        <QuoteStatus quote={offer} />
        <QuotePDFButton
          id={id}
          revision={offer.revision}
          selection={offer.selection}
        />
      </PageHeader>
      {notice && (
        <Alert>
          <AlertTitle>{notice[0]}</AlertTitle>
          <AlertDescription>{notice[1]}</AlertDescription>
        </Alert>
      )}
      <DocumentDetailLayout
        preview={
          <PdfDocumentViewer
            src={`/quotes/${encodeURIComponent(id)}/pdf?${new URLSearchParams({
              revision: String(offer.revision),
              selection: offer.selection.join(","),
            })}`}
            title="Angebotsvorschau"
            badge={`Version ${offer.revision}`}
            showDownload={false}
          />
        }
      >
        <SettingsSection
          title="Positionen"
          description={offer.intro || undefined}
        >
          <QuoteItems offer={offer} selectable={open} />
        </SettingsSection>
        <div key={state} className="flex flex-wrap justify-end gap-2">
          {offer.canDecline && (
            <ActionForm
              action={offerAction.bind(
                null,
                id,
                "decline",
                revision,
                selection
              )}
              submit="Angebot ablehnen"
              variant="outline"
              confirm="Das Angebot wird endgültig abgelehnt."
            />
          )}
          {offer.canDecide && (
            <>
              <CreateDialog
                trigger="Freigabe ablehnen"
                outline
                title="Freigabe ablehnen"
                action={decide.bind(null, id, revision, selection, false)}
                submit="Ablehnen"
              >
                <TextAreaField
                  name="comment"
                  label="Begründung"
                  maxLength={1000}
                />
              </CreateDialog>
              <ActionForm
                action={decide.bind(null, id, revision, selection, true)}
                submit={`${formatCents(offer.totals.netCents)} netto freigeben`}
              />
            </>
          )}
          {offer.canRequest && (
            <ActionForm
              action={offerAction.bind(
                null,
                id,
                "approval",
                revision,
                selection
              )}
              submit="Freigabe anfordern"
            />
          )}
          {offer.canAccept && (
            <ActionForm
              action={offerAction.bind(null, id, "accept", revision, selection)}
              submit="Zahlungspflichtig beauftragen"
              confirm={`Auftrag über ${formatCents(offer.totals.grossCents)} brutto verbindlich erteilen.`}
              confirmVariant="default"
            />
          )}
        </div>
        <Approvals approvals={offer.approvals} />
      </DocumentDetailLayout>
    </>
  )
}
