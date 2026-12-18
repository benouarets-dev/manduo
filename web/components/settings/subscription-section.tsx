import {
  DownloadIcon,
  LifeBuoyIcon,
  ShieldCheckIcon,
  SparklesIcon,
} from "lucide-react"

import {
  cancelAddon,
  cancelSubscription,
  changeSubscriptionPlan,
  grantSupportAccess,
  reactivateSubscription,
  requestAddon,
  revokeSupportAccess,
} from "./saas-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { SaaSSubscription, SupportAccessOverview } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

const statusMeta: Record<
  SaaSSubscription["status"],
  {
    label: string
    variant: "secondary" | "success" | "warning" | "destructive"
  }
> = {
  trialing: { label: "Testphase", variant: "secondary" },
  active: { label: "Aktiv", variant: "success" },
  past_due: { label: "Zahlung ausstehend", variant: "warning" },
  cancelled: { label: "Gekündigt", variant: "destructive" },
}

function formatLimit(used: number, max: number, unit = "") {
  if (max < 0) return `${used}${unit} / unbegrenzt`
  return `${used}${unit} / ${max}${unit}`
}

export function SubscriptionSection({
  subscription,
  supportAccess,
}: {
  subscription: SaaSSubscription
  supportAccess: SupportAccessOverview | null
}) {
  const meta = statusMeta[subscription.status]
  const pending = subscription.availablePlans.find(
    (plan) => plan.code === subscription.pendingPlanCode
  )
  const storageMB = Math.round(
    subscription.usage.storageUsedBytes / (1024 * 1024)
  )
  const activePrice =
    subscription.billingCycle === "yearly"
      ? subscription.plan.yearlyPriceCents
      : subscription.plan.monthlyPriceCents

  return (
    <div className="flex flex-col gap-6">
      <SettingsSection
        title="Tarif &amp; Testphase"
        description="Dein aktuelles Manduo-Abonnement, verfügbare Limits und Kündigungsoptionen."
        action={
          <CreateDialog
            compact
            trigger="Tarif wechseln"
            title="Tarif &amp; Abrechnungszyklus wählen"
            description="Ein Wechsel in einen günstigeren Tarif gilt sofort. Ein höherer Tarif (oder das Ende der Testphase) wird nach Zahlungseingang der Rechnung aktiv."
            action={changeSubscriptionPlan}
            submit="Tarif aktivieren"
          >
            <SelectField
              name="planCode"
              label="Tarif"
              defaultValue={subscription.planCode}
            >
              {subscription.availablePlans.map((plan) => (
                <option key={plan.code} value={plan.code}>
                  {plan.name} – {formatCents(plan.monthlyPriceCents)}/Monat (
                  {formatCents(plan.yearlyPriceCents)}/Jahr)
                </option>
              ))}
            </SelectField>
            <SelectField
              name="billingCycle"
              label="Abrechnungszyklus"
              defaultValue={subscription.billingCycle}
            >
              <option value="monthly">Monatlich</option>
              <option value="yearly">Jährlich (2 Monate gratis)</option>
            </SelectField>
            <TextField
              name="billingEmail"
              label="Rechnungs-E-Mail (optional)"
              autoComplete="email"
              type="email"
              defaultValue={subscription.billingEmail}
              placeholder="buchhaltung@beispiel.de"
            />
          </CreateDialog>
        }
      >
        <SettingsCard>
          <SettingsRow
            label={`${subscription.plan.name} (${subscription.billingCycle === "yearly" ? "Jährlich" : "Monatlich"} · ${formatCents(activePrice)} netto)`}
            description={
              pending
                ? `Wechsel auf ${pending.name} (${subscription.pendingBillingCycle === "yearly" ? "jährlich" : "monatlich"}) vorgemerkt – aktiv nach Zahlungseingang der offenen Rechnung.`
                : subscription.status === "trialing" && subscription.trialEndsAt
                  ? `Kostenlose Testphase aktiv – noch ${subscription.trialDaysRemaining} Tage bis ${formatDate(subscription.trialEndsAt)}.`
                  : subscription.cancelAtPeriodEnd
                    ? `Kündigung vorgemerkt zum ${formatDate(subscription.currentPeriodEnd)}${subscription.cancellationReason ? ` (${subscription.cancellationReason})` : ""}.`
                    : `Aktueller Zeitraum bis ${formatDate(subscription.currentPeriodEnd)}.`
            }
          >
            <div className="flex items-center gap-2">
              <Badge variant={meta.variant}>
                <SparklesIcon aria-hidden className="size-3.5" />
                {meta.label}
              </Badge>
              {pending && <Badge variant="warning">Upgrade ausstehend</Badge>}
              {subscription.cancelAtPeriodEnd ? (
                <ActionForm
                  action={reactivateSubscription}
                  submit="Kündigung zurücknehmen"
                  variant="outline"
                  size="sm"
                />
              ) : (
                <CreateDialog
                  compact
                  trigger="Kündigen"
                  title="Abonnement zum Periodenende kündigen"
                  description={`Dein Mandant bleibt bis zum ${formatDate(subscription.currentPeriodEnd)} vollständig nutzbar. Du kannst jederzeit vorher einen Komplettexport herunterladen oder die Kündigung zurücknehmen.`}
                  action={cancelSubscription}
                  submit="Kündigung vormerken"
                  submitVariant="destructive"
                  outline
                >
                  <TextField
                    name="reason"
                    label="Grund (optional)"
                    placeholder="Hilft uns Manduo zu verbessern"
                    maxLength={500}
                  />
                </CreateDialog>
              )}
            </div>
          </SettingsRow>
          <SettingsRow
            label="Kunden"
            description="Aktive, nicht archivierte Endkunden in deinem Mandanten."
          >
            <Badge variant="outline">
              {formatLimit(
                subscription.usage.customersUsed,
                subscription.plan.maxCustomers
              )}
            </Badge>
          </SettingsRow>
          <SettingsRow
            label="Teammitglieder"
            description="Zugeordnete Benutzer in der Verwaltung."
          >
            <Badge variant="outline">
              {formatLimit(
                subscription.usage.membersUsed,
                subscription.plan.maxMembers
              )}
            </Badge>
          </SettingsRow>
          <SettingsRow
            label="Rechnungen (laufendes Jahr)"
            description="Ausgestellte Rechnungen, Gutschriften und Stornos."
          >
            <Badge variant="outline">
              {formatLimit(
                subscription.usage.invoicesThisYear,
                subscription.plan.maxInvoicesPerYear
              )}
            </Badge>
          </SettingsRow>
          <SettingsRow
            label="Dokumentenspeicher"
            description="Hochgeladene Dateien, Versionen und archivierte E-Rechnungen."
          >
            <Badge variant="outline">
              {formatLimit(storageMB, subscription.plan.maxStorageMb, " MB")}
            </Badge>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      {(subscription.addons ?? []).length > 0 && (
        <SettingsSection
          title="Add-ons"
          description="Zusätzliche Funktionen mit eigenem Monatspreis. Eine Buchung wird nach Zahlungseingang der Rechnung aktiv."
        >
          <SettingsCard>
            {(subscription.addons ?? []).map((addon) => (
              <SettingsRow
                key={addon.code}
                label={`${addon.name} · ${formatCents(addon.monthlyPriceCents)} netto/Monat`}
                description={
                  addon.active
                    ? addon.cancelAtPeriodEnd && addon.periodEnd
                      ? `Gekündigt zum ${formatDate(addon.periodEnd)}.`
                      : `${addon.description} Nutzungslimit: ${new Intl.NumberFormat("de-DE").format(addon.tokenLimit)} Tokens je Monat.`
                    : addon.paymentPending
                      ? "Gebucht – aktiv nach Zahlungseingang der offenen Rechnung."
                      : `${addon.description} Nutzungslimit: ${new Intl.NumberFormat("de-DE").format(addon.tokenLimit)} Tokens je Monat.`
                }
              >
                <div className="flex items-center gap-2">
                  {addon.active ? (
                    <Badge variant="success">Aktiv</Badge>
                  ) : addon.paymentPending ? (
                    <Badge variant="warning">Zahlung ausstehend</Badge>
                  ) : null}
                  {addon.active && !addon.cancelAtPeriodEnd ? (
                    <ActionForm
                      action={cancelAddon}
                      submit="Kündigen"
                      variant="outline"
                      size="sm"
                      success="Zum Periodenende gekündigt."
                      confirm={`${addon.name} zum Ende des bezahlten Zeitraums kündigen?`}
                      confirmVariant="destructive"
                    >
                      <input type="hidden" name="code" value={addon.code} />
                    </ActionForm>
                  ) : !addon.paymentPending ? (
                    <ActionForm
                      action={requestAddon}
                      submit={
                        addon.active ? "Kündigung zurücknehmen" : "Hinzubuchen"
                      }
                      size="sm"
                      success={
                        addon.active
                          ? "Kündigung zurückgenommen."
                          : "Gebucht – die Rechnung steht unten."
                      }
                      confirm={
                        addon.active
                          ? undefined
                          : `${addon.name} für ${formatCents(addon.monthlyPriceCents)} netto im Monat hinzubuchen? Es entsteht eine Rechnung; nach Zahlungseingang wird das Add-on freigeschaltet.`
                      }
                    >
                      <input type="hidden" name="code" value={addon.code} />
                    </ActionForm>
                  ) : null}
                </div>
              </SettingsRow>
            ))}
          </SettingsCard>
        </SettingsSection>
      )}

      <SettingsSection
        title="Mandanten-Komplettexport"
        description="Vollständiger portabler Export aller Mandantendaten (ZIP mit JSON-Dateien, Prüf-Manifest und Audit-Ketten-Nachweis) – jederzeit und vor einer Kündigung verfügbar."
      >
        <SettingsCard>
          <SettingsRow
            label="Alle Mandantendaten herunterladen"
            description="Enthält Mandantenprofil, Kunden, Kontakte, Rechnungen, Projekte, Tickets, Dokumente-Metadaten und Prüf-Manifest."
          >
            <Button
              variant="outline"
              nativeButton={false}
              render={<a href="/settings/tenant-export" />}
            >
              <DownloadIcon aria-hidden className="size-4" />
              Mandanten-Export (ZIP)
            </Button>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Manduo-Abrechnungsbelege"
        description="Plattform-Rechnungen für dein Manduo-Abonnement (getrennt von deinen Kundenrechnungen)."
      >
        <DataTable
          columns={["Nummer", "Tarif", "Zeitraum", "Netto", "Brutto", "Status"]}
          empty="Noch keine SaaS-Rechnungen ausgestellt (Testphase aktiv)."
          rows={subscription.invoices.map((inv) => [
            <span key="n" className="font-mono text-xs font-medium">
              {inv.number}
            </span>,
            <span key="p" className="capitalize">
              {inv.planCode} (
              {inv.billingCycle === "yearly" ? "jährlich" : "monatlich"})
            </span>,
            `${formatDate(inv.periodStart)} – ${formatDate(inv.periodEnd)}`,
            formatCents(inv.netCents),
            formatCents(inv.grossCents),
            <Badge
              key="s"
              variant={
                inv.status === "paid"
                  ? "success"
                  : inv.status === "void"
                    ? "secondary"
                    : "warning"
              }
            >
              {inv.status === "paid"
                ? "Bezahlt"
                : inv.status === "void"
                  ? "Storniert"
                  : "Offen"}
            </Badge>,
          ])}
        />
      </SettingsSection>

      {supportAccess && (
        <SettingsSection
          title="Supportzugriff durch Betreiber (zeitlich begrenzt &amp; protokolliert)"
          description="Der Betreiber erhält niemals ohne deine explizite Freigabe Zugriff. Jeder einzelne Support-Abruf wird im Audit-Protokoll vermerkt."
          action={
            <CreateDialog
              compact
              trigger="Supportzugriff freigeben"
              title="Zeitlich begrenzten Supportzugriff erteilen"
              description="Die Freigabe läuft automatisch ab und kann jederzeit sofort widerrufen werden."
              action={grantSupportAccess}
              submit="Freigabe erteilen"
            >
              <SelectField
                name="scope"
                label="Umfang"
                defaultValue="diagnostic"
              >
                <option value="diagnostic">
                  Diagnose (Status, Sync, Audit-Kennzahlen)
                </option>
                <option value="readonly">Nur Lesen (erweiterte Analyse)</option>
              </SelectField>
              <SelectField
                name="durationHours"
                label="Gültigkeitsdauer"
                defaultValue="24"
              >
                <option value="1">1 Stunde</option>
                <option value="4">4 Stunden</option>
                <option value="24">24 Stunden</option>
                <option value="72">72 Stunden</option>
              </SelectField>
              <TextField
                name="reason"
                label="Anlass / Ticket-Referenz"
                placeholder="z. B. Unterstützung bei sevDesk-Abgleich"
                maxLength={300}
                required
              />
            </CreateDialog>
          }
        >
          <DataTable
            columns={["Umfang", "Anlass", "Gültig bis", "Status", ""]}
            empty="Aktuell ist kein Supportzugriff freigegeben."
            rows={supportAccess.grants.map((grant) => [
              <span
                key="sc"
                className="inline-flex items-center gap-1.5 font-medium"
              >
                <LifeBuoyIcon
                  aria-hidden
                  className="size-4 text-muted-foreground"
                />
                {grant.scope === "diagnostic" ? "Diagnose" : "Nur Lesen"}
              </span>,
              grant.reason,
              formatDateTime(grant.expiresAt),
              grant.active ? (
                <Badge key="st" variant="warning">
                  Aktiv
                </Badge>
              ) : (
                <Badge key="st" variant="outline">
                  {grant.revokedAt ? "Widerrufen" : "Abgelaufen"}
                </Badge>
              ),
              grant.active ? (
                <ActionForm
                  key="rev"
                  action={revokeSupportAccess.bind(null, grant.id)}
                  submit="Sofort widerrufen"
                  variant="destructive"
                  size="sm"
                />
              ) : null,
            ])}
          />

          {supportAccess.logs.length > 0 && (
            <div className="mt-4">
              <DataTable
                columns={["Betreiber", "Aktion", "Hinweis", "Zeitpunkt"]}
                empty="Noch keine protokollierten Supportzugriffe."
                rows={supportAccess.logs.map((log) => [
                  <span key="op" className="inline-flex items-center gap-1.5">
                    <ShieldCheckIcon
                      aria-hidden
                      className="size-4 text-muted-foreground"
                    />
                    {log.operatorEmail || "Betreiber"}
                  </span>,
                  log.action,
                  log.note || "–",
                  formatDateTime(log.createdAt),
                ])}
              />
            </div>
          )}
        </SettingsSection>
      )}
    </div>
  )
}
