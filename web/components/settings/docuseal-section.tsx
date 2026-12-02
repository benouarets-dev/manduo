import {
  CheckCircle2Icon,
  FileSignatureIcon,
  InfoIcon,
  Trash2Icon,
} from "lucide-react"

import {
  configureDocuSeal,
  disconnectDocuSeal,
  migrateDocuSealToManduo,
  testDocuSeal,
} from "./docuseal-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextField } from "@/components/field"
import { SettingsCard, SettingsRow } from "@/components/settings-list"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"
import type { DocuSealConfig } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

const levelLabels: Record<string, string> = {
  ses: "SES (Einfache elektronische Signatur)",
  aes: "AES (Fortgeschrittene elektronische Signatur)",
  qes: "QES (Qualifizierte elektronische Signatur)",
}

export function DocuSealActions({
  config,
  customers = [],
}: {
  config: DocuSealConfig
  customers?: { id: string; name: string }[]
}) {
  return (
    <>
      {config.connected && (
        <ActionForm
          action={testDocuSeal}
          submit={
            <>
              <CheckCircle2Icon /> Verbindung testen
            </>
          }
          variant="outline"
          size="sm"
        />
      )}
      <CreateDialog
        compact
        trigger="Migrieren"
        title="DocuSeal-Inhalte nach Manduo migrieren"
        description={
          config.connected
            ? "Übernimmt bestehende Signaturvorgänge, signierte PDFs und Audit-Protokolle idempotent in den Manduo-Dokumentenbestand (Ordner „DocuSeal-Migration“)."
            : "Übernimmt bestehende Signaturvorgänge einmalig per API-Schlüssel nach Manduo, ohne DocuSeal dauerhaft zu verbinden. Der Schlüssel wird nicht gespeichert."
        }
        action={migrateDocuSealToManduo}
        submit="Migration starten"
      >
        {!config.connected && (
          <>
            <TextField
              name="baseUrl"
              label="DocuSeal API-URL"
              defaultValue="https://api.docuseal.eu"
              placeholder="https://api.docuseal.eu"
              required
            />
            <TextField
              name="apiKey"
              label="Einmaliger API-Schlüssel (wird nicht gespeichert)"
              type="password"
              placeholder="docuseal_..."
              autoComplete="off"
              required
            />
          </>
        )}
        <SelectField
          name="customerId"
          label="Fallback-Zielkunde (falls Unterzeichner-E-Mail keinem Kontakt zugeordnet ist)"
          defaultValue={customers[0]?.id ?? ""}
        >
          <option value="">Automatisch (erster aktiver Kunde)</option>
          {customers.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </SelectField>
        {config.connected && (
          <label className="flex items-center gap-2 text-sm">
            <Checkbox name="disconnectAfter" />
            <span>
              DocuSeal-Verbindung nach erfolgreicher Migration trennen und nativ
              in Manduo weiterarbeiten
            </span>
          </label>
        )}
      </CreateDialog>
      <CreateDialog
        compact
        trigger={config.connected ? "Bearbeiten" : "Verbinden"}
        title="DocuSeal verbinden"
        description="API-Schlüssel und Webhook-Secret werden mandantenbezogen verschlüsselt gespeichert. Das Webhook-Secret wird nach dem Speichern einmalig angezeigt."
        action={configureDocuSeal}
        submit="Speichern"
      >
        <TextField
          name="baseUrl"
          label="DocuSeal API-URL"
          defaultValue={config.baseUrl || "https://api.docuseal.eu"}
          placeholder="https://api.docuseal.eu"
          required
        />
        <TextField
          name="apiKey"
          label={
            config.connected
              ? "API-Schlüssel (leer lassen, um bestehenden zu behalten)"
              : "API-Schlüssel (X-Auth-Token)"
          }
          type="password"
          placeholder="docuseal_..."
          required={!config.connected}
        />
        <SelectField
          name="signatureLevel"
          label="Standard-Signaturstufe (eIDAS)"
          defaultValue={config.signatureLevel || "ses"}
        >
          <option value="ses">SES – Einfach</option>
          <option value="aes">AES – Fortgeschritten</option>
          <option value="qes">QES – Qualifiziert</option>
        </SelectField>
        <TextField
          name="webhookSecret"
          label="Webhook-Secret (optional, sonst automatisch generiert)"
          type="password"
          placeholder="whsec_..."
          hint="In DocuSeal als Custom Header X-DocuSeal-Secret oder HMAC X-DocuSeal-Signature konfigurieren."
        />
      </CreateDialog>
      {config.connected && (
        <ActionForm
          action={disconnectDocuSeal}
          submit="Trennen"
          icon={<Trash2Icon />}
          variant="destructive"
          size="sm"
          confirm="DocuSeal-Verbindung wirklich trennen? Bestehende signierte Dokumente und Audit-Protokolle bleiben erhalten."
        />
      )}
    </>
  )
}

export function DocuSealSection({ config }: { config: DocuSealConfig }) {
  return (
    <div className="flex w-full flex-col gap-4">
      <Alert>
        <InfoIcon className="size-4" />
        <AlertTitle>Auch vollständig ohne DocuSeal nutzbar</AlertTitle>
        <AlertDescription>
          Alle Signaturfunktionen (Mehrparteien-Unterschrift aus einer festen
          PDF-Version, signierte Fassung und Audit-Protokoll-PDF) stehen in
          Manduo auch nativ ohne externe DocuSeal-Verbindung zur Verfügung.
          Bestehende Vorgänge aus DocuSeal lassen sich jederzeit nach Manduo
          migrieren.
        </AlertDescription>
      </Alert>

      {config.lastTestError && (
        <Alert variant="destructive">
          <AlertTitle>Letzter Verbindungstest fehlgeschlagen</AlertTitle>
          <AlertDescription>{config.lastTestError}</AlertDescription>
        </Alert>
      )}

      <SettingsCard>
        <SettingsRow label="Status">
          <span className="inline-flex items-center gap-2 text-sm">
            <FileSignatureIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
            {!config.connected ? (
              <Badge variant="outline">
                Nicht verbunden (Manduo nativ aktiv)
              </Badge>
            ) : config.lastTestError ? (
              <Badge variant="destructive">Fehler</Badge>
            ) : (
              <Badge variant="success">Verbunden</Badge>
            )}
          </span>
        </SettingsRow>
        <SettingsRow label="Instanz-URL">
          <code className="font-mono text-xs text-muted-foreground">
            {config.baseUrl || "–"}
          </code>
        </SettingsRow>
        <SettingsRow label="Signaturstufe">
          <span className="text-sm text-muted-foreground">
            {levelLabels[config.signatureLevel] ?? config.signatureLevel}
          </span>
        </SettingsRow>
        <SettingsRow label="Webhook-Pfad">
          <code className="font-mono text-xs text-muted-foreground">
            POST {config.webhookPath}
          </code>
        </SettingsRow>
        <SettingsRow label="Letzter Verbindungstest">
          <span className="text-sm text-muted-foreground">
            {config.lastTestedAt ? formatDateTime(config.lastTestedAt) : "–"}
          </span>
        </SettingsRow>
      </SettingsCard>
    </div>
  )
}
