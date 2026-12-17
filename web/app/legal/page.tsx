import { PublicFooter, PublicHeader } from "@/components/public-header"
import type { Metadata } from "next"

import { ManduoLegalDocuments } from "@/components/legal/manduo-legal-documents"

export const metadata: Metadata = { title: "Rechtliches" }

export default function Page() {
  return (
    <div className="min-h-screen bg-background">
      <PublicHeader current="/legal" />

      <main
        id="main-content"
        className="mx-auto flex max-w-4xl flex-col gap-10 px-6 py-12"
      >
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">
            Rechtliche Hinweise
          </h1>
          <p className="mt-2 text-sm text-muted-foreground">
            Entwurfsfassung der Plattform-Rechtstexte (vor Produktivstart
            juristisch zu finalisieren, siehe M0 Rechtsprüfung).
          </p>
        </div>

        <section id="impressum" className="rounded-xl border bg-card p-6">
          <h2 className="mb-3 text-xl font-semibold">Impressum (§ 5 DDG)</h2>
          <p className="text-sm text-muted-foreground">
            Anbieter der SaaS-Plattform Manduo: Benouarets DigITal (Angaben zu
            ladungsfähiger Anschrift, Kontakt-E-Mail, USt-IdNr. und
            Verantwortlichem werden vor dem produktiven Start auf manduo.app
            vervollständigt).
          </p>
        </section>

        <div id="privacy">
          <ManduoLegalDocuments openPrivacy />
        </div>

        <section id="agb" className="rounded-xl border bg-card p-6">
          <h2 className="mb-3 text-xl font-semibold">
            Allgemeine Geschäftsbedingungen (SaaS-Nutzung)
          </h2>
          <ul className="list-disc space-y-2 pl-5 text-sm text-muted-foreground">
            <li>
              Jeder neu registrierte Mandant startet mit einer 14-tägigen
              unverbindlichen Testphase.
            </li>
            <li>
              Kündigungen sind jederzeit zum Ablauf der laufenden
              Abrechnungsperiode in den Einstellungen möglich. Ein vollständiger
              Mandanten-Datenexport (ZIP) steht jederzeit zur Verfügung.
            </li>
            <li>
              Supportzugriffe durch den Betreiber erfolgen ausschließlich nach
              expliziter, zeitlich begrenzter Freigabe durch den Mandanten und
              werden unveränderlich protokolliert.
            </li>
          </ul>
        </section>

        <section
          id="barrierefreiheit"
          className="rounded-xl border bg-card p-6"
        >
          <h2 className="mb-3 text-xl font-semibold">
            Erklärung zur Barrierefreiheit (WCAG 2.2 AA)
          </h2>
          <p className="text-sm text-muted-foreground">
            Manduo wird nach den Richtlinien der WCAG 2.2 Level AA entwickelt
            (Sprunglinks, Tastaturbedienbarkeit, semantische Landmarks, klare
            Fokusindikatoren, Fehlerverknüpfung und Unterstützung für reduzierte
            Bewegungen). Rückmeldungen zu Barrieren werden über den
            Plattform-Support entgegengenommen.
          </p>
        </section>
      </main>
      <PublicFooter current="/legal" />
    </div>
  )
}
