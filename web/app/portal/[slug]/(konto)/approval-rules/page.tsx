import { ShieldCheckIcon } from "lucide-react"
import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import {
  CheckboxField,
  SelectField,
  DateField,
  TextField,
} from "@/components/field"
import { PageHeader } from "@/components/page-header"
import {
  createDelegation,
  revokeDelegation,
  saveRule,
  type ApprovalDelegationList,
} from "@/components/sales/actions"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { api, type ApprovalRule, type ContactPage } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { centsToInput, formatCents } from "@/lib/money"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Freigaberegel" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  if (me.contact.role !== "admin" || me.customer.kind !== "organization") {
    notFound()
  }
  const [rule, delegations, contacts] = await Promise.all([
    api<ApprovalRule>("/v1/portal/approval-rule"),
    api<ApprovalDelegationList>("/v1/portal/approval-delegations"),
    api<ContactPage>("/v1/portal/contacts?limit=200"),
  ])
  const version = rule.version ?? 0
  const activeContacts = contacts.items.filter((c) => c.status === "active")
  const approverContacts = activeContacts.filter(
    (c) => c.role === "admin" || c.approver
  )
  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        icon={ShieldCheckIcon}
        title="Freigaberegel"
        description="Ein- und zweistufige Freigabegrenzen, Periodenbudgets und zeitlich begrenzte Vertretungen."
      />
      <ActionForm
        key={version}
        action={saveRule.bind(null, version)}
        submit="Speichern"
        className="flex max-w-2xl flex-col gap-6 rounded-xl border bg-card p-6"
      >
        <CheckboxField
          name="enabled"
          label="Freigabe verlangen"
          defaultChecked={rule.enabled || version === 0}
        />
        <div className="grid gap-4 sm:grid-cols-3">
          <TextField
            name="threshold"
            label="Stufe 1 ab Betrag (€)"
            hint="Der Betrag selbst ist eingeschlossen."
            inputMode="decimal"
            defaultValue={centsToInput(version ? rule.thresholdCents : 25000)}
            required
          />
          <TextField
            name="secondThreshold"
            label="Stufe 2 ab Betrag (€, optional)"
            hint="Zwei getrennte Freigeber erforderlich."
            inputMode="decimal"
            defaultValue={
              rule.secondThresholdCents != null
                ? centsToInput(rule.secondThresholdCents)
                : ""
            }
          />
          <SelectField name="basis" label="Grundlage" defaultValue={rule.basis}>
            <option value="net">Netto</option>
            <option value="gross">Brutto</option>
          </SelectField>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            name="budget"
            label="Auftragsbudget je Zeitraum (€, optional)"
            hint={
              rule.budgetCents != null
                ? `Aktuell genutzt: ${formatCents(rule.budgetUsedCents ?? 0)} von ${formatCents(rule.budgetCents)}`
                : "Bei Überschreitung wird eine Freigabe verlangt."
            }
            inputMode="decimal"
            defaultValue={
              rule.budgetCents != null ? centsToInput(rule.budgetCents) : ""
            }
          />
          <SelectField
            name="budgetPeriod"
            label="Budgetzeitraum"
            defaultValue={rule.budgetPeriod ?? "monthly"}
          >
            <option value="monthly">Monatlich</option>
            <option value="quarterly">Quartalsweise</option>
            <option value="yearly">Jährlich</option>
          </SelectField>
        </div>
        <TextField
          name="windowDays"
          label="Zeitraum gegen Stückelung (Tage)"
          hint="Ohne Freigabe erteilte Aufträge dieses Zeitraums zählen mit. 0 schaltet das ab."
          inputMode="numeric"
          defaultValue={String(rule.windowDays)}
          required
        />
        <CheckboxField
          name="allowSelf"
          label="Eigene Vorgänge selbst freigeben"
          hint="Freigabeberechtigte dürfen eigene einstufige Vorgänge ohne zweite Person freigeben."
          defaultChecked={rule.allowSelf}
        />
      </ActionForm>

      <SettingsSection
        title="Vertretungen mit Zeitraum"
        description="Während einer aktiven Vertretung darf die vertretende Person ausstehende Freigaben erteilen oder ablehnen (Vier-Augen-Prinzip bleibt bestehen)."
      >
        {activeContacts.length >= 2 && approverContacts.length >= 1 && (
          <ActionForm
            action={createDelegation}
            submit="Vertretung anlegen"
            className="mb-6 flex max-w-2xl flex-col gap-4 rounded-xl border bg-card p-6"
          >
            <div className="grid gap-4 sm:grid-cols-2">
              <SelectField
                name="approverId"
                label="Vertretener Freigeber"
                required
              >
                {approverContacts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.firstName} {c.lastName}
                  </option>
                ))}
              </SelectField>
              <SelectField name="delegateId" label="Vertretung" required>
                <option value="">Bitte wählen</option>
                {activeContacts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.firstName} {c.lastName}
                  </option>
                ))}
              </SelectField>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <DateField name="startsOn" label="Von" required />
              <DateField name="endsOn" label="Bis" required />
            </div>
            <TextField
              name="note"
              label="Hinweis (optional)"
              placeholder="z. B. Urlaubsvertretung"
            />
          </ActionForm>
        )}
        <DataTable
          columns={["Freigeber", "Vertretung", "Zeitraum", "Status", ""]}
          empty="Noch keine Vertretungen eingerichtet."
          rows={delegations.items.map((d) => [
            d.approver,
            d.delegate,
            `${formatDate(d.startsOn)} – ${formatDate(d.endsOn)}`,
            d.revokedAt ? (
              <Badge key="s" variant="outline">
                Widerrufen
              </Badge>
            ) : d.active ? (
              <Badge key="s" variant="success">
                Aktiv
              </Badge>
            ) : (
              <Badge key="s" variant="secondary">
                Geplant / Abgelaufen
              </Badge>
            ),
            !d.revokedAt ? (
              <div key="a" className="flex justify-end">
                <ActionForm
                  action={revokeDelegation.bind(null, d.id)}
                  submit="Beenden"
                  variant="outline"
                  size="sm"
                />
              </div>
            ) : null,
          ])}
        />
      </SettingsSection>
    </div>
  )
}
