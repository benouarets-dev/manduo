import Link from "next/link"
import { BookOpenIcon } from "lucide-react"
import type { Metadata } from "next"

import { ManduoLogo } from "@/components/manduo-brand"

export const metadata: Metadata = { title: "Hilfe & Dokumentation" }

const guides = [
  {
    title: "1. Schnellstart & Einrichtung",
    items: [
      "Unternehmensdaten, Rechtsform, Bankverbindung (IBAN/BIC) und Steuereinstellungen (§ 19 UStG oder Regelbesteuerung) unter Einstellungen → Unternehmen & Steuern pflegen.",
      "Eigenes Logo und Farben unter Einstellungen → Branding hinterlegen; alle DIN-5008-PDFs (Rechnungen, Angebote, Mahnungen, Lieferscheine, Geschäftsbriefe) übernehmen das Design automatisch.",
      "Kunden anlegen oder per CSV importieren und Kontakte per Einladungslink ins Kundenportal einladen.",
    ],
  },
  {
    title: "2. Angebote, Freigaben, Projekte & Abrechnung",
    items: [
      "Angebote mit optionalen Positionen, Artikelübernahme und Gültigkeit erstellen – inkl. Live-A4-Vorschau und PDF-Abruf im Portal.",
      "Endkunden-Admins definieren unter Freigaberegel Betragsgrenzen (netto/brutto), Vertretungen, zweistufige Freigaben und Budgets.",
      "Aus angenommenen Angeboten entstehen Projekte mit Aufgabenboard, Meilensteinen, sekundengenauer Zeiterfassung (im Portal auf 15 Minuten gerundet) sowie Abschlags-, Teil- und Schlussrechnungen (inkl. Bauabzugsteuer §§ 48, 48b EStG).",
      "Native Rechnungen erzeugen automatisch XRechnung 3.0 (UBL 2.1) und ZUGFeRD 2.3 PDF/A-3b – alternativ übernimmt sevDesk als führendes System.",
    ],
  },
  {
    title: "3. Dokumente, Signaturen & Kommunikation",
    items: [
      "Dokumente versioniert hochladen, gezielt für Kunden oder einzelne Kontakte freigeben und per kurzlebigem Download-Link ausliefern.",
      "Signierbare Dokumente im Dokumenten-Builder mit Unterschriftsfeldern versehen und nativ in Manduo oder über DocuSeal signieren lassen (inkl. signierter PDF-Version & Audit-Protokoll).",
      "Tickets und Projektchats trennen Kundenantworten und interne Mitarbeiternotizen strikt in der Datenbank.",
    ],
  },
  {
    title: "4. GoBD, DSGVO & Supportzugriff",
    items: [
      "GoBD-Prüferexport (ZIP mit index.xml, CSVs, Originalbelegen & Audit-Hashkette) unter Einstellungen → API & Sicherheit abrufen.",
      "DSGVO-Datenexporte (Art. 15/20) und Lösch-/Einschränkungsvorgänge (Art. 17/18 mit automatischem GoBD-Aufbewahrungsschutz) unter Einstellungen → Datenschutz bzw. am Kunden verwalten.",
      "Für technischen Support unter Einstellungen → Tarif & Abo einen zeitlich begrenzten Supportzugriff erteilen – jeder Betreiberzugriff wird im Audit-Protokoll dokumentiert.",
    ],
  },
]

export default function Page() {
  return (
    <div className="min-h-screen bg-background">
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-4xl items-center justify-between px-6 py-4">
          <Link href="/" aria-label="Manduo Startseite">
            <ManduoLogo className="h-6 w-auto" />
          </Link>
          <nav aria-label="Öffentliche Navigation" className="flex items-center gap-4 text-sm">
            <Link href="/register" className="text-muted-foreground hover:text-foreground">
              Registrieren
            </Link>
            <Link href="/status" className="text-muted-foreground hover:text-foreground">
              Status
            </Link>
            <Link href="/legal" className="text-muted-foreground hover:text-foreground">
              Rechtliches
            </Link>
          </nav>
        </div>
      </header>

      <main id="main-content" className="mx-auto flex max-w-4xl flex-col gap-8 px-6 py-12">
        <div className="flex items-center gap-3">
          <BookOpenIcon aria-hidden className="size-7 text-muted-foreground" />
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">
              Hilfe &amp; Handbuch
            </h1>
            <p className="text-muted-foreground">
              Kurzanleitung zu allen Kernprozessen in Manduo.
            </p>
          </div>
        </div>

        <div className="grid gap-6">
          {guides.map((guide) => (
            <section
              key={guide.title}
              className="rounded-xl border bg-card p-6"
            >
              <h2 className="mb-3 text-lg font-semibold">{guide.title}</h2>
              <ul className="list-disc space-y-2 pl-5 text-sm text-muted-foreground">
                {guide.items.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </main>
    </div>
  )
}
