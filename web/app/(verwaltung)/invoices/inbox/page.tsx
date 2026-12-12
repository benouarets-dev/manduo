import { InboxIcon, ReceiptTextIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { DataTable, ListEmpty } from "@/components/data-table"
import { InvoiceNav } from "@/components/billing/invoice-nav"
import { HeaderBreadcrumbDetail } from "@/components/header-breadcrumb"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { api, type InvoicePage, type Me } from "@/lib/api"
import type { components } from "@/lib/api-schema"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatAmount, formatCents } from "@/lib/money"
import { optional } from "@/lib/roles"
import { formatMinutes } from "@/lib/time"

export const metadata: Metadata = { title: "Abrechnungs-Eingang" }

type Schema = components["schemas"]
type BillingWork = Schema["BillingWorkProject"]
type Transfer = Schema["SevdeskCommand"]
const linkStyle = "font-medium text-kumo-link hover:underline"

export default async function Page() {
  const [me, projects, drafts, installments, transfers] = await Promise.all([
    api<Me>("/v1/me"),
    optional(
      api<{ items: BillingWork[]; total: number }>(
        "/v1/billing/work-projects?limit=100"
      )
    ),
    optional(api<InvoicePage>("/v1/invoices?status=draft&limit=100")),
    optional(
      api<Schema["InstallmentPage"]>("/v1/invoice-installment-drafts?limit=100")
    ),
    optional(api<{ items: Transfer[] }>("/v1/integrations/sevdesk/commands")),
  ])
  if (!projects || !drafts || !installments || !transfers) notFound()
  const unresolved = transfers.items.filter((item) => item.status !== "synced")
  const hasWork =
    projects.total > 0 ||
    installments.total > 0 ||
    drafts.total > 0 ||
    unresolved.length > 0

  return (
    <>
      <HeaderBreadcrumbDetail
        href="/invoices/inbox"
        label="Abrechnungs-Eingang"
      />
      <PageHeader
        icon={InboxIcon}
        title="Abrechnungs-Eingang"
        description={`${me.managed ? "sevdesk" : "Manduo"} führt die Abrechnung.`}
      />
      <InvoiceNav active="inbox" />
      {!hasWork && <ListEmpty message="Keine offenen Abrechnungsaufgaben." />}
      {projects.total > 0 && (
        <SettingsSection title={`Projekte zur Abrechnung (${projects.total})`}>
          <DataTable
            columns={["Projekt", "Kunde", "Offene Zeit", "Entwürfe", "Weiter"]}
            empty="Keine abrechenbaren Zeiten oder ausstehenden Projektentwürfe."
            rows={projects.items.map((project) => [
              project.title,
              project.customer,
              project.unbilledMinutes
                ? formatMinutes(project.unbilledMinutes)
                : "–",
              project.failedDrafts > 0 ? (
                <Badge key="state" variant="destructive">
                  {project.failedDrafts} mit Fehler
                </Badge>
              ) : project.pendingDrafts > 0 ? (
                `${project.pendingDrafts} ausstehend`
              ) : (
                "–"
              ),
              <Link
                key="project"
                href={`/projects/${project.id}?tab=billing`}
                className={linkStyle}
              >
                Abrechnung öffnen
              </Link>,
            ])}
          />
        </SettingsSection>
      )}
      {installments.total > 0 && (
        <SettingsSection
          title={`Offene Abschläge und Teilleistungen (${installments.total})`}
        >
          <DataTable
            columns={[
              "Entwurf",
              "Art",
              "Projekt",
              "Leistungsdatum",
              "Netto",
              "Weiter",
            ]}
            empty="Keine offenen Abschläge oder Teilleistungen."
            rows={installments.items.map((item) => [
              item.title,
              item.kind === "advance" ? "Abschlag" : "Teilleistung",
              item.projectTitle,
              item.serviceDate ? formatDate(item.serviceDate) : "–",
              formatCents(item.netCents),
              <Link
                key="installment"
                href={`/projects/${item.projectId}?tab=billing`}
                className={linkStyle}
              >
                Projekt öffnen
              </Link>,
            ])}
          />
        </SettingsSection>
      )}
      {drafts.total > 0 && (
        <SettingsSection title={`Rechnungsentwürfe (${drafts.total})`}>
          <DataTable
            columns={["Entwurf", "Kunde", "Datum", "Brutto", "Weiter"]}
            empty="Keine offenen Rechnungsentwürfe."
            rows={drafts.items.map((invoice) => [
              invoice.title || invoice.number || "Rechnungsentwurf",
              invoice.customer,
              formatDate(invoice.date),
              formatAmount(invoice.grossCents, invoice.currency),
              <Link
                key="invoice"
                href={`/invoices/${invoice.id}`}
                className={linkStyle}
              >
                Entwurf öffnen
              </Link>,
            ])}
          />
        </SettingsSection>
      )}
      {unresolved.length > 0 && (
        <SettingsSection title="sevdesk-Übertragungen">
          <DataTable
            columns={["Auftrag", "Kunde", "Status", "Fehler", "Weiter"]}
            empty="Alle sichtbaren Übertragungen sind erledigt."
            rows={unresolved.map((transfer) => [
              <span key="transfer" className="block">
                {transfer.kind === "cancel_invoice" ? "Storno" : "Rechnung"}
                <span className="block text-xs text-muted-foreground">
                  {formatDateTime(transfer.createdAt)}
                </span>
              </span>,
              transfer.customer || "Kunde",
              <Badge
                key="status"
                variant={
                  transfer.error || transfer.status !== "pending"
                    ? "destructive"
                    : "secondary"
                }
              >
                {transfer.status === "conflict"
                  ? "Konflikt"
                  : transfer.status === "rejected"
                    ? "Abgelehnt"
                    : "Ausstehend"}
              </Badge>,
              transfer.error || "–",
              transfer.invoiceId ? (
                <Link
                  key="doc"
                  href={`/invoices/${transfer.invoiceId}`}
                  className={linkStyle}
                >
                  <ReceiptTextIcon className="mr-1 inline size-4" />
                  Beleg öffnen
                </Link>
              ) : (
                <Link
                  key="customer"
                  href={`/customers/${transfer.customerId}`}
                  className={linkStyle}
                >
                  Kunde öffnen
                </Link>
              ),
            ])}
          />
        </SettingsSection>
      )}
    </>
  )
}
