import {
  PauseIcon,
  PlayIcon,
  SendIcon,
  Trash2Icon,
  WebhookIcon,
} from "lucide-react"

import {
  createWebhook,
  deleteWebhook,
  sendTestWebhook,
  toggleWebhook,
  type WebhookItem,
} from "./actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { CheckboxField, TextField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"

const webhookEvents: [string, string][] = [
  ["customer.created", "Kunde angelegt"],
  ["request.created", "Anfrage eingegangen"],
  ["ticket.created", "Ticket erstellt"],
  ["ticket.replied", "Ticket beantwortet"],
  ["quote.accepted", "Angebot angenommen"],
  ["invoice.created", "Rechnung erstellt"],
  ["invoice.paid", "Rechnung bezahlt"],
  ["project.created", "Projekt erstellt"],
  ["booking.created", "Termin gebucht (Cal.eu)"],
  ["booking.rescheduled", "Termin umgebucht"],
  ["booking.cancelled", "Termin storniert"],
  ["form.submitted", "Formular eingesendet"],
  ["cms_entry.published", "CMS-Beitrag veröffentlicht"],
]

export function WebhooksSection({ webhooks }: { webhooks: WebhookItem[] }) {
  return (
    <SettingsSection
      title="Signierte Webhooks"
      description="Ausgehende Ereignisse mit HMAC-SHA256-Signatur (X-Manduo-Signature) für n8n und eigene Integrationen."
      action={
        <CreateDialog
          compact
          trigger="Webhook anlegen"
          title="Neuer Webhook"
          action={createWebhook}
          submit="Anlegen"
        >
          <TextField
            name="name"
            label="Bezeichnung"
            placeholder="z. B. n8n Automatisierung"
            maxLength={100}
            required
          />
          <TextField
            name="url"
            label="Ziel-URL"
            type="url"
            placeholder="https://n8n.beispiel.de/webhook/manduo"
            required
          />
          <div className="flex flex-col gap-2">
            <span className="text-sm font-medium">Ereignisse</span>
            {webhookEvents.map(([value, label]) => (
              <CheckboxField
                key={value}
                name={`event_${value}`}
                label={label}
                defaultChecked={value === "ticket.created"}
              />
            ))}
          </div>
        </CreateDialog>
      }
    >
      <DataTable
        columns={["Name", "Ziel-URL", "Ereignisse", "Status", ""]}
        empty="Noch keine Webhooks eingerichtet."
        rows={webhooks.map((hook) => [
          <span key="n" className="inline-flex items-center gap-2 font-medium">
            <WebhookIcon aria-hidden className="size-4 text-muted-foreground" />
            {hook.name}
          </span>,
          <code
            key="u"
            className="block max-w-64 truncate font-mono text-xs text-muted-foreground"
            title={hook.url}
          >
            {hook.url}
          </code>,
          <span key="e" className="flex flex-wrap gap-1">
            {hook.events.map((ev) => (
              <Badge key={ev} variant="secondary">
                {ev}
              </Badge>
            ))}
          </span>,
          <Badge key="s" variant={hook.active ? "success" : "outline"}>
            {hook.active ? "Aktiv" : "Pausiert"}
          </Badge>,
          <div key="a" className="flex justify-end gap-1">
            <ActionForm
              action={sendTestWebhook.bind(null, hook.id)}
              submit="Test-Ping senden"
              icon={<SendIcon />}
              className="flex"
            />
            <ActionForm
              action={toggleWebhook.bind(null, hook.id)}
              submit={hook.active ? "Pausieren" : "Aktivieren"}
              icon={hook.active ? <PauseIcon /> : <PlayIcon />}
              className="flex"
            />
            <ActionForm
              action={deleteWebhook.bind(null, hook.id)}
              submit="Webhook löschen"
              icon={<Trash2Icon />}
              confirm="Der Webhook und sein Zustellungsprotokoll werden gelöscht."
              className="flex"
            />
          </div>,
        ])}
      />
    </SettingsSection>
  )
}
