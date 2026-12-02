import { CreditCardIcon, Trash2Icon } from "lucide-react"

import {
  configurePaymentProvider,
  disconnectPaymentProvider,
  type PaymentProviderItem,
} from "./actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { SettingsCard, SettingsRow } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { formatDateTime } from "@/lib/dates"

const meta = {
  stripe: {
    name: "Stripe",
    description:
      "Stripe Connect für den direkten Online-Rechnungsausgleich im Kundenportal inklusive Verrechnungskonto für sevDesk.",
    accountLabel: "Stripe Connect Account-ID",
    accountPlaceholder: "z. B. acct_1234567890",
    apiKeyPlaceholder: "sk_live_... oder sk_test_...",
  },
  mollie: {
    name: "Mollie",
    description:
      "Mollie für europäische Zahlungsarten (SEPA, iDEAL, Kreditkarte, Klarna) im Kundenportal inklusive Verrechnungskonto.",
    accountLabel: "Mollie Profil-ID",
    accountPlaceholder: "z. B. pfl_1234567890",
    apiKeyPlaceholder: "live_... oder test_...",
  },
} as const

export function PaymentProviderActions({
  provider,
  config,
}: {
  provider: "stripe" | "mollie"
  config?: PaymentProviderItem
}) {
  const info = meta[provider]
  const connected = Boolean(config?.active)
  return (
    <>
      <CreateDialog
        compact
        trigger={connected ? "Bearbeiten" : "Verbinden"}
        title={`${info.name} verbinden`}
        description="API-Schlüssel und Webhook-Secret werden mandantenbezogen verschlüsselt gespeichert. Das Webhook-Secret wird nach dem Speichern einmalig angezeigt."
        action={configurePaymentProvider}
        submit={connected ? "Speichern" : "Verbinden"}
      >
        <input type="hidden" name="provider" value={provider} />
        <TextField
          name="accountId"
          label={info.accountLabel}
          defaultValue={config?.accountId ?? ""}
          placeholder={info.accountPlaceholder}
          maxLength={120}
        />
        <TextField
          name="apiKey"
          label="API-Schlüssel (verschlüsselt gespeichert)"
          type="password"
          placeholder={info.apiKeyPlaceholder}
          required
        />
        <TextField
          name="webhookSecret"
          label="Webhook-Secret (optional, sonst automatisch generiert)"
          type="password"
          placeholder="whsec_..."
        />
        <TextField
          name="clearingAccount"
          label="Verrechnungskonto (z. B. SKR03 1360 / sevDesk)"
          defaultValue={config?.clearingAccount ?? ""}
          placeholder="1360"
          maxLength={80}
        />
      </CreateDialog>
      {connected && (
        <ActionForm
          action={disconnectPaymentProvider.bind(null, provider)}
          submit="Trennen"
          icon={<Trash2Icon />}
          variant="destructive"
          size="sm"
          confirm={`${info.name}-Verbindung wirklich trennen?`}
        />
      )}
    </>
  )
}

export function PaymentProviderPanel({
  provider,
  config,
  tenantId,
}: {
  provider: "stripe" | "mollie"
  config?: PaymentProviderItem
  tenantId: string
}) {
  const info = meta[provider]
  const connected = Boolean(config?.active)
  return (
    <div className="flex w-full flex-col gap-4">
      <p className="text-sm text-muted-foreground">{info.description}</p>
      <SettingsCard>
        <SettingsRow label="Status">
          <span className="inline-flex items-center gap-2 text-sm">
            <CreditCardIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
            <Badge variant={connected ? "success" : "outline"}>
              {connected ? "Verbunden" : "Nicht verbunden"}
            </Badge>
          </span>
        </SettingsRow>
        <SettingsRow label={info.accountLabel}>
          <code className="font-mono text-xs text-muted-foreground">
            {config?.accountId || "–"}
          </code>
        </SettingsRow>
        <SettingsRow label="Verrechnungskonto">
          <span className="text-sm text-muted-foreground">
            {config?.clearingAccount || "–"}
          </span>
        </SettingsRow>
        <SettingsRow label="Webhook-Pfad">
          <code className="font-mono text-xs text-muted-foreground">
            POST /v1/webhooks/payments/{provider}/{tenantId}
          </code>
        </SettingsRow>
        <SettingsRow label="Aktualisiert">
          <span className="text-sm text-muted-foreground">
            {config?.updatedAt ? formatDateTime(config.updatedAt) : "–"}
          </span>
        </SettingsRow>
      </SettingsCard>
    </div>
  )
}
