import { portalLegalLabels } from "@/components/legal/portal-legal-kinds"
import { PortalLegalForm } from "@/components/settings/portal-legal-form"
import { SettingsSection } from "@/components/settings-list"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { api, type PortalLegalText, type PortalLegalTexts } from "@/lib/api"
import { optionalFeature } from "@/lib/roles"

const kinds = Object.keys(portalLegalLabels) as PortalLegalText["kind"][]

export async function PortalLegalSection() {
  const legal = await optionalFeature(
    api<PortalLegalTexts>("/v1/portal-legal-texts")
  )
  if (!legal) return null

  return (
    <SettingsSection
      title="Allgemeine Rechtstexte im Kundenportal"
      subtitle="Gespeicherte Texte und Links erscheinen unter „Konto → Rechtstexte“. Für die öffentliche Buchungsseite lässt sich jedes Dokument einzeln freigeben."
    >
      <Tabs defaultValue="terms" className="mt-2 gap-4">
        <TabsList
          variant="chips"
          aria-label="Allgemeine Rechtstexte im Kundenportal"
        >
          {kinds.map((kind) => (
            <TabsTrigger key={kind} value={kind}>
              {portalLegalLabels[kind]}
            </TabsTrigger>
          ))}
        </TabsList>
        {kinds.map((kind) => (
          <TabsContent key={kind} value={kind} keepMounted>
            <PortalLegalForm
              kind={kind}
              saved={legal.items.find((item) => item.kind === kind)}
            />
          </TabsContent>
        ))}
      </Tabs>
    </SettingsSection>
  )
}
