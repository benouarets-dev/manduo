import { RotateCcwIcon } from "lucide-react"

import { ActionForm } from "@/components/action-form"
import { resetMailLegalFooter } from "@/components/settings/outlook-actions"
import { SignatureEditor } from "@/components/settings/signature-editor"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { api, type OutlookMailOverview } from "@/lib/api"
import { optionalFeature } from "@/lib/roles"

/**
 * Rechtliche Fußzeile unter jeder E-Mail an Kunden. Ohne eigene Fassung baut Manduo sie aus den
 * Firmendaten (Inhaber, Impressum, Datenschutz, Vertraulichkeitshinweis).
 */
export async function MailLegalSection() {
  const mail = await optionalFeature(
    api<OutlookMailOverview>("/v1/integrations/outlook/mail")
  )
  if (!mail) return null
  const custom = mail.legalFooterCustom

  return (
    <SettingsSection
      title="Rechtliche Fußzeile für E-Mails"
      subtitle="Steht klein unter jeder E-Mail an Kunden, unter der Signatur. Standardmäßig aus Unternehmen und Rechtstexten erstellt; du kannst sie anpassen. Benachrichtigungen an Mitarbeiter bekommen sie nicht."
      action={
        <div className="flex flex-wrap gap-2">
          {custom && (
            <ActionForm
              action={resetMailLegalFooter}
              submit={
                <>
                  <RotateCcwIcon aria-hidden /> Standard wiederherstellen
                </>
              }
              success="Standard-Fußzeile wiederhergestellt."
              size="sm"
              variant="ghost"
              confirm="Eigene Fußzeile verwerfen? Danach erstellt Manduo sie wieder aus den Firmendaten."
            />
          )}
          <SignatureEditor
            target={{ legalFooter: true }}
            title="Rechtliche Fußzeile für E-Mails an Kunden"
            initial={mail.legalFooterHtml}
            variant="outline"
          />
        </div>
      }
    >
      <div className="space-y-2">
        <Badge variant={custom ? "secondary" : "outline"}>
          {custom ? "Eigene Fassung" : "Standard aus den Firmendaten"}
        </Badge>
        {/* So wie in der E-Mail; die API hat das HTML beim Speichern bereinigt. */}
        <div
          className="rounded-lg border bg-white px-4 py-5 text-center font-[Segoe_UI,Arial,sans-serif] text-[11.5px] leading-relaxed text-[#8a919c]"
          dangerouslySetInnerHTML={{ __html: mail.legalFooterHtml }}
        />
      </div>
    </SettingsSection>
  )
}
