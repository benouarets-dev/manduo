import Link from "next/link"

import {
  createInstallmentDraft,
  deleteInstallmentDraft,
  draftExtraWork,
  linkProjectInvoice,
  recordExtraWork,
  unlinkProjectInvoice,
} from "./actions"
import { ExtraWorkDraftButton } from "./complete-project-button"
import { RateSection } from "./rate-section"
import { ActionForm } from "@/components/action-form"
import { matchInstallment } from "@/components/billing/actions"
import { InstallmentIssueDialog } from "@/components/billing/installment-issue-dialog"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import {
  SelectField,
  TextAreaField,
  DateField,
  TextField,
} from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import type { Billing, Project, TaxSettings } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatAmount, formatCents } from "@/lib/money"
import { formatMinutes } from "@/lib/time"

const invoiceStatuses = {
  draft: ["Entwurf", "outline"],
  open: ["Offen", "default"],
  partially_paid: ["Teilweise bezahlt", "warning"],
  paid: ["Bezahlt", "success"],
  cancelled: ["Storniert", "secondary"],
} as const

const statuses = {
  pending: ["Wird übertragen", "warning"],
  created: ["Angelegt", "success"],
  rejected: ["Abgelehnt", "destructive"],
  deleted: ["Gelöscht", "secondary"],
} as const

export function BillingTab({
  project,
  billing,
  canBill,
  canCreateDraft,
  canRate,
  managed,
  taxSettings,
}: {
  project: Project
  billing: Billing
  canBill: boolean
  canCreateDraft?: boolean
  canRate: boolean
  managed: boolean
  taxSettings: TaxSettings | null
}) {
  const effectiveRate = billing.rate.effective
  const extraTimeNet = (minutes: number) =>
    effectiveRate === null ? null : Math.round((minutes * effectiveRate) / 60)

  return (
    <div className="flex flex-col gap-8">
      <SettingsSection
        title="Verknüpfte Rechnungen"
        action={
          canBill && (
            <CreateDialog
              compact
              trigger="Rechnung verknüpfen"
              title="Bestehende Rechnung verknüpfen"
              action={linkProjectInvoice.bind(null, project.id)}
              submit="Verknüpfen"
            >
              <TextField name="number" label="Rechnungsnummer" required />
              <SelectField name="issuer" label="Ausstellendes System">
                <option value="">Alle Systeme</option>
                <option value="manduo">Manduo</option>
                <option value="sevdesk">sevDesk</option>
              </SelectField>
              <Link
                href="/invoices"
                className="text-sm text-kumo-link hover:underline"
              >
                Rechnungsübersicht öffnen
              </Link>
            </CreateDialog>
          )
        }
      >
        <DataTable
          columns={["Rechnung", "System", "Brutto", "Status", ""]}
          empty="Keine Rechnungen verknüpft."
          rows={billing.invoices.map((invoice) => {
            const [status, variant] = invoiceStatuses[invoice.status]
            return [
              <div key="number" className="flex flex-col">
                {invoice.issuer === "manduo" && invoice.status === "draft" ? (
                  <Link
                    href={`/invoices?edit=${encodeURIComponent(invoice.id)}`}
                    className="font-medium text-kumo-link hover:underline"
                  >
                    {invoice.number || "Rechnungsentwurf"}
                  </Link>
                ) : invoice.hasDocument ? (
                  <a
                    href={
                      invoice.issuer === "manduo"
                        ? `/invoices/${invoice.id}/zugferd`
                        : `/invoices/${invoice.id}/pdf`
                    }
                    className="font-medium text-kumo-link hover:underline"
                  >
                    {invoice.number}
                  </a>
                ) : (
                  <span className="font-medium">
                    {invoice.number || "Entwurf"}
                  </span>
                )}
                {invoice.title && (
                  <span className="text-xs text-muted-foreground">
                    {invoice.title}
                  </span>
                )}
                {invoice.type === "advance" || invoice.type === "partial" ? (
                  <Badge variant="outline" className="mt-1 w-fit">
                    {invoice.type === "advance"
                      ? "Abschlagsrechnung"
                      : "Teilrechnung"}
                  </Badge>
                ) : null}
              </div>,
              invoice.issuer === "sevdesk" ? "sevDesk" : "Manduo",
              formatAmount(invoice.grossCents, invoice.currency),
              <Badge key="status" variant={variant}>
                {status}
              </Badge>,
              <div
                key={`actions-${invoice.id}`}
                className="flex flex-wrap items-center justify-end gap-2"
              >
                {invoice.issuer === "manduo" && invoice.status === "draft" && (
                  <Link
                    href={`/invoices?edit=${encodeURIComponent(invoice.id)}`}
                    className="text-sm text-kumo-link hover:underline"
                  >
                    Entwurf öffnen
                  </Link>
                )}
                {canBill && invoice.manual && (
                  <ActionForm
                    key={invoice.id}
                    action={unlinkProjectInvoice.bind(
                      null,
                      project.id,
                      invoice.id
                    )}
                    submit="Verknüpfung lösen"
                    variant="ghost"
                    size="sm"
                  />
                )}
              </div>,
            ]
          })}
        />
      </SettingsSection>

      <SettingsSection
        title="Zusatzleistungen"
        description={
          project.billing === "fixed"
            ? "Leistungen außerhalb des vereinbarten Festpreises (getrackte Zusatzzeiten zum Stundensatz sowie pauschale Zusatzleistungen). Bei Projektabschluss werden offene Posten auf Bestätigung direkt als Rechnungsentwurf angelegt."
            : "Als Zusatzleistung markierte Zeiten und pauschale Zusatzleistungen außerhalb des regulären Umfangs."
        }
        action={
          <div className="flex flex-wrap items-center gap-2">
            {canCreateDraft && billing.openExtraCount > 0 && (
              <ExtraWorkDraftButton
                projectId={project.id}
                projectTitle={project.title}
                billing={billing}
              />
            )}
            {canBill && (
              <CreateDialog
                compact
                trigger="Pauschale erfassen"
                title="Zusatzleistung pauschal erfassen"
                action={recordExtraWork.bind(null, project.id)}
                submit="Speichern"
              >
                <TextField name="title" label="Titel" required />
                <TextAreaField
                  name="description"
                  label="Leistungsbeschreibung"
                  required
                />
              </CreateDialog>
            )}
          </div>
        }
      >
        {billing.extraTimeEntries.length > 0 && (
          <div className="flex flex-col gap-2">
            <h3 className="text-sm font-medium text-muted-foreground">
              Erfasste Zusatzzeiten (Stundensatz)
            </h3>
            <DataTable
              columns={[
                "Datum",
                "Tätigkeit",
                "Person",
                "Dauer",
                "Netto",
                "Status",
              ]}
              empty="Keine Zusatzzeiten erfasst."
              rows={billing.extraTimeEntries.map((entry) => {
                const net = extraTimeNet(entry.billableMinutes)
                return [
                  formatDate(entry.date),
                  <div key="desc" className="flex max-w-md flex-col">
                    <span className="font-medium">
                      {entry.task || entry.description || "Zusatzleistung"}
                    </span>
                    {entry.task && entry.description && (
                      <span className="text-xs text-muted-foreground">
                        {entry.description}
                      </span>
                    )}
                  </div>,
                  entry.user,
                  formatMinutes(entry.billableMinutes),
                  net === null ? "–" : formatCents(net),
                  entry.invoiced ? (
                    entry.invoiceId ? (
                      <Link
                        key="state"
                        href={`/invoices?edit=${encodeURIComponent(entry.invoiceId)}`}
                        className="text-sm text-kumo-link hover:underline"
                      >
                        Im Rechnungsentwurf
                      </Link>
                    ) : (
                      <Badge key="state" variant="secondary">
                        Abgerechnet
                      </Badge>
                    )
                  ) : (
                    <Badge key="state" variant="warning">
                      Offen
                    </Badge>
                  ),
                ]
              })}
            />
          </div>
        )}

        {(billing.extraWork.length > 0 ||
          billing.extraTimeEntries.length === 0) && (
          <div className="flex flex-col gap-2">
            {billing.extraTimeEntries.length > 0 && (
              <h3 className="text-sm font-medium text-muted-foreground">
                Pauschale Zusatzleistungen
              </h3>
            )}
            <DataTable
              columns={["Leistung", "Erfasst", "Netto", "Status", ""]}
              empty="Noch keine Zusatzleistungen erfasst. Markiere beim Zeiterfassen (live oder manuell) eine Zeit als „Zusatzleistung“ oder erfasse hier eine pauschale Zusatzleistung."
              rows={billing.extraWork.map((item) => [
                <div key="work" className="flex max-w-md flex-col gap-1">
                  <span className="font-medium">{item.title}</span>
                  <span className="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">
                    {item.description}
                  </span>
                </div>,
                formatDateTime(item.createdAt),
                item.netCents === null ? "–" : formatCents(item.netCents),
                item.invoiceId ? (
                  <Link
                    key="state"
                    href={`/invoices?edit=${encodeURIComponent(item.invoiceId)}`}
                    className="text-sm text-kumo-link hover:underline"
                  >
                    Im Rechnungsentwurf
                  </Link>
                ) : item.draftedAt ? (
                  <Badge key="state" variant="outline">
                    Bepreist (offen)
                  </Badge>
                ) : (
                  <Badge key="state" variant="secondary">
                    Offen
                  </Badge>
                ),
                canBill && !item.draftedAt && !item.invoiceId && (
                  <CreateDialog
                    key={item.id}
                    compact
                    trigger="Preis festlegen"
                    title="Nettobetrag für Zusatzleistung"
                    description={`Nettobetrag für „${item.title}“ hinterlegen (wird beim Erstellen des Rechnungsentwurfs übernommen).`}
                    action={draftExtraWork.bind(null, project.id, item.id)}
                    submit="Betrag speichern"
                  >
                    <TextField
                      name="netEuros"
                      label="Nettobetrag (€)"
                      inputMode="decimal"
                      placeholder="z. B. 150,00"
                      required
                    />
                  </CreateDialog>
                ),
              ])}
            />
          </div>
        )}
      </SettingsSection>

      <RateSection
        scope="project"
        id={project.id}
        rate={billing.rate}
        hint={
          project.billing === "hourly"
            ? "Gilt nur für dieses Projekt und für noch nicht abgerechnete Zeiten."
            : "Gilt für Zusatzleistungen außerhalb des vereinbarten Festpreises."
        }
        readOnly={!canRate}
      />

      <SettingsSection
        title="Abschläge und Teilleistungen"
        description="Abschlags- und Teilrechnungen aus diesem Projekt vorbereiten und ausstellen oder zuordnen."
        action={
          canBill && (
            <CreateDialog
              compact
              trigger="Entwurf anlegen"
              title="Abschlag oder Teilleistung vorbereiten"
              action={createInstallmentDraft.bind(null, project.id)}
              submit="Entwurf speichern"
            >
              <IdempotencyKey />
              <SelectField name="kind" label="Art" required>
                <option value="advance">Abschlag</option>
                <option value="partial">Teilleistung</option>
              </SelectField>
              <TextField name="title" label="Titel" maxLength={200} required />
              <TextAreaField
                name="description"
                label="Beschreibung"
                maxLength={5000}
                required
              />
              <TextField
                name="netEuros"
                label="Nettobetrag (€)"
                inputMode="decimal"
                placeholder="z. B. 150,00"
                required
              />
              <DateField
                name="serviceDate"
                label="Leistungsdatum (nur bei Teilleistung)"
              />
            </CreateDialog>
          )
        }
      >
        <DataTable
          columns={["Entwurf", "Leistungsdatum", "Netto", ""]}
          empty="Keine Entwürfe für Abschläge oder Teilleistungen."
          rows={billing.installmentDrafts
            .filter((draft) => !draft.invoiceId)
            .map((draft) => [
              <div
                key="draft"
                className="flex max-w-md flex-col items-start gap-1"
              >
                <Badge variant="outline">
                  {draft.kind === "advance" ? "Abschlag" : "Teilleistung"}
                </Badge>
                <span className="font-medium">{draft.title}</span>
                <span className="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">
                  {draft.description}
                </span>
              </div>,
              draft.serviceDate ? formatDate(draft.serviceDate) : "–",
              formatCents(draft.netCents),
              <div key="actions" className="flex flex-wrap items-center gap-2">
                {canBill &&
                  (managed ? (
                    <CreateDialog
                      compact
                      trigger="sevDesk-Rechnung zuordnen"
                      title="Ausgestellte sevDesk-Rechnung zuordnen"
                      description="Die Rechnung muss bereits synchronisiert sein und zur Rechnungsart, zum Kunden und zum Nettobetrag dieses Entwurfs passen."
                      action={matchInstallment.bind(null, draft.id)}
                      submit="Rechnung zuordnen"
                    >
                      <IdempotencyKey />
                      <TextField
                        name="number"
                        label="Rechnungsnummer"
                        required
                        maxLength={200}
                      />
                    </CreateDialog>
                  ) : (
                    <InstallmentIssueDialog
                      draft={draft}
                      customer={{
                        id: project.customerId,
                        name: project.customer,
                      }}
                      taxSettings={taxSettings}
                    />
                  ))}
                {canBill && (
                  <ActionForm
                    key={draft.id}
                    action={deleteInstallmentDraft.bind(
                      null,
                      project.id,
                      draft.id
                    )}
                    submit="Entwurf löschen"
                    variant="ghost"
                    size="sm"
                    confirm="Der interne Entwurf wird endgültig gelöscht."
                  />
                )}
              </div>,
            ])}
        />
      </SettingsSection>

      {billing.drafts.length > 0 && (
        <SettingsSection title="sevDesk-Entwürfe">
          <DataTable
            columns={["Angelegt", "Rechnung", "Umfang", "Netto", "Status"]}
            empty=""
            rows={billing.drafts.map((draft) => {
              const [label, variant] = statuses[draft.status]
              return [
                formatDateTime(draft.createdAt),
                draft.number || "–",
                draft.kind === "hourly"
                  ? `${formatMinutes(draft.minutes)} × ${formatCents(draft.rateCents)}`
                  : "Festpreis",
                formatCents(draft.netCents),
                <span key="s" className="flex flex-col items-start gap-1">
                  <Badge variant={variant}>{label}</Badge>
                  {draft.error && (
                    <span className="text-xs text-muted-foreground">
                      {draft.error}
                    </span>
                  )}
                </span>,
              ]
            })}
          />
        </SettingsSection>
      )}
    </div>
  )
}
