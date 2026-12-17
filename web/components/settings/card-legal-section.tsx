import { saveCardLegal } from "@/components/settings/card-legal-actions"
import { LegalTextForm } from "@/components/settings/legal-text-form"
import { SettingsSection } from "@/components/settings-list"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { api, type CardLegal } from "@/lib/api"
import { optionalFeature } from "@/lib/roles"

const documents = [
  { field: "terms", tab: "AGBs", label: "Allgemeine Geschäftsbedingungen" },
  {
    field: "privacyNotice",
    tab: "Datenschutzerklärung",
    label: "Datenschutzerklärung (optional)",
  },
] as const

export async function CardLegalSection() {
  const legal = await optionalFeature(api<CardLegal>("/v1/payment-card/legal"))
  if (!legal) return null

  return (
    <SettingsSection
      title="Rechtliche Texte für Kartenzahlungen"
      subtitle="Kunden sehen diese Texte, bevor sie im Portal eine Karte hinterlegen oder wechseln."
    >
      <Tabs defaultValue="terms" className="mt-2 gap-4">
        <TabsList variant="chips" aria-label="Rechtstexte">
          {documents.map(({ field, tab }) => (
            <TabsTrigger key={field} value={field}>
              {tab}
            </TabsTrigger>
          ))}
        </TabsList>
        {documents.map(({ field, label, tab }) => (
          <TabsContent key={field} value={field} keepMounted>
            <LegalTextForm
              action={saveCardLegal.bind(null, field)}
              name={field}
              label={label}
              content={legal[field]}
              submit={`${tab} speichern`}
              required={field === "terms"}
              hint={
                field === "privacyNotice"
                  ? "Ergänzt den automatisch angezeigten Hinweis zur Weitergabe an Mollie oder Stripe."
                  : undefined
              }
            />
          </TabsContent>
        ))}
      </Tabs>
    </SettingsSection>
  )
}
