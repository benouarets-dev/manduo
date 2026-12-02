import { ShieldCheckIcon, ShieldIcon, ShieldPlusIcon } from "lucide-react"

import { saveSignatureSettings } from "./docuseal-actions"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextAreaField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"
import type { SignatureSettings } from "@/lib/api"

const eidasLevels = [
  {
    code: "SES",
    title: "Einfache elektronische Signatur",
    legal: "Art. 3 Nr. 10 eIDAS",
    badge: "Standard · Nativ in Manduo",
    badgeVariant: "success" as const,
    icon: ShieldIcon,
    summary:
      "Formfreie elektronische Willenserklärung mit kryptografischem Dokument- & Signatur-Hash (SHA-256), Zeitstempel, IP und Audit-Protokoll.",
    useCases:
      "Angebote, Werk- und Dienstleistungsverträge, Bau- und Projektabnahmen, Nachträge, Auftragsbestätigungen.",
    requirement:
      "Direkt nativ in Manduo ohne externe Integration oder Zusatzkosten nutzbar.",
  },
  {
    code: "AES",
    title: "Fortgeschrittene elektronische Signatur",
    legal: "Art. 26 eIDAS",
    badge: "Erhöhte Beweiskraft",
    badgeVariant: "default" as const,
    icon: ShieldPlusIcon,
    summary:
      "Eindeutig dem Unterzeichner zugeordnet, ermöglicht Identifizierung und erkennt jede nachträgliche Veränderung des signierten PDFs.",
    useCases:
      "Höherwertige B2B-Verträge, Rahmen- und Wartungsverträge, kritische Abnahmeprotokolle, Datenschutzvereinbarungen (AVV).",
    requirement:
      "Nutzt persönliche Identitätsprüfung (z. B. verifizierter Portalzugang / 2FA oder angeschlossene DocuSeal-/AES-Instanz).",
  },
  {
    code: "QES",
    title: "Qualifizierte elektronische Signatur",
    legal: "Art. 3 Nr. 12 eIDAS · § 126a BGB",
    badge: "Schriftform-Ersatz",
    badgeVariant: "outline" as const,
    icon: ShieldCheckIcon,
    summary:
      "Rechtlich der eigenhändigen Unterschrift auf Papier gleichgestellt; basiert auf einem qualifizierten Zertifikat nach Ident-Verfahren.",
    useCases:
      "Verträge mit gesetzlicher Schriftform (z. B. bestimmte Bürgschaften, Arbeitnehmerüberlassung, Verbraucherdarlehen, Befristungen).",
    requirement:
      "Erfordert einen akkreditierten qualifizierten Vertrauensdiensteanbieter (QTSP, z. B. D-Trust, Swisscom AIS, Namirial) über den Signatur-Adapter.",
  },
] as const

export function SignatureSettingsSection({
  settings,
  docusealConnected,
}: {
  settings: SignatureSettings
  docusealConnected: boolean
}) {
  return (
    <div className="flex w-full flex-col gap-6">
      <SettingsSection
        title="Signatur-Vorgaben"
        description="Mandantenweite Standardwerte für elektronische Unterschriften auf PDF-Dokumenten – gelten sowohl nativ in Manduo als auch für verbundene Signaturanbieter."
      >
        <ActionForm
          key={`${settings.defaultLevel}-${settings.preferredProvider}-${settings.retentionYears}-${settings.requireIdentityCheckForAes}-${settings.updatedAt ?? ""}`}
          action={saveSignatureSettings}
          submit="Speichern"
          className="flex w-full flex-col gap-5 rounded-xl border bg-card p-6"
        >
          <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-3">
            <SelectField
              name="defaultLevel"
              label="Standard-Signaturstufe (eIDAS)"
              defaultValue={settings.defaultLevel}
              hint="Vorauswahl beim Starten neuer Unterschriftsanfragen."
            >
              <option value="ses">SES – Einfach (Standard)</option>
              <option value="aes">AES – Fortgeschritten</option>
              <option value="qes">QES – Qualifiziert (§ 126a BGB)</option>
            </SelectField>
            <SelectField
              name="preferredProvider"
              label="Bevorzugter Signaturweg"
              defaultValue={settings.preferredProvider}
              hint={
                docusealConnected
                  ? "DocuSeal ist verbunden; Manduo nativ bleibt jederzeit wählbar."
                  : "Ohne DocuSeal-Verbindung nutzt Manduo automatisch den nativen Signaturweg."
              }
            >
              <option value="manduo">
                Manduo nativ (ohne externe Verbindung)
              </option>
              <option value="docuseal">
                DocuSeal{" "}
                {docusealConnected ? "(verbunden)" : "(falls verbunden)"}
              </option>
            </SelectField>
            <SelectField
              name="retentionYears"
              label="Aufbewahrungsfrist (GoBD)"
              defaultValue={String(settings.retentionYears)}
              hint="Standard-Aufbewahrung für archivierte Signaturdokumente."
            >
              <option value="0">Keine automatische Frist</option>
              <option value="6">6 Jahre (Geschäftsbriefe)</option>
              <option value="8">8 Jahre (Buchungsbelege &amp; Verträge)</option>
              <option value="10">10 Jahre (Bücher &amp; Abschlüsse)</option>
            </SelectField>
          </div>
          <TextAreaField
            name="defaultMessage"
            label="Standard-Begleittext für Signaturanfragen"
            defaultValue={settings.defaultMessage}
            placeholder="Bitte prüfen und elektronisch unterzeichnen."
            rows={2}
          />
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              name="requireIdentityCheckForAes"
              defaultChecked={settings.requireIdentityCheckForAes}
            />
            <span>
              Zusätzliche Identitätsprüfung (verifizierter Account / 2FA) für
              AES-Signaturanfragen empfehlen bzw. voraussetzen
            </span>
          </label>
        </ActionForm>
      </SettingsSection>

      <SettingsSection
        title="Die drei eIDAS-Signaturstufen im Überblick"
        description="Rechtliche Einordnung nach EU-eIDAS-Verordnung und deutschem BGB als Entscheidungshilfe für Ihre Vorgänge."
      >
        <div className="grid w-full grid-cols-1 gap-4 lg:grid-cols-3">
          {eidasLevels.map((lvl) => {
            const Icon = lvl.icon
            return (
              <div
                key={lvl.code}
                className="flex flex-col gap-3 rounded-xl border bg-card p-5"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <Icon
                      aria-hidden
                      className="size-4 shrink-0 text-muted-foreground"
                    />
                    <span className="font-semibold">
                      {lvl.code} · {lvl.title}
                    </span>
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={lvl.badgeVariant}>{lvl.badge}</Badge>
                  <span className="text-xs text-muted-foreground">
                    {lvl.legal}
                  </span>
                </div>
                <p className="text-sm text-foreground">{lvl.summary}</p>
                <div className="mt-auto flex flex-col gap-1.5 border-t pt-3 text-xs text-muted-foreground">
                  <p>
                    <strong className="text-foreground">Typische Fälle:</strong>{" "}
                    {lvl.useCases}
                  </p>
                  <p>
                    <strong className="text-foreground">Umsetzung:</strong>{" "}
                    {lvl.requirement}
                  </p>
                </div>
              </div>
            )
          })}
        </div>
      </SettingsSection>
    </div>
  )
}
