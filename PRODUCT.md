# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Manduo hat drei Gruppen von Nutzern, jede mit eigener Oberfläche:

- **Mandanten in der Verwaltung** (`manduo.app`): Dienstleister- und Handwerksbetriebe jeder Größe. Das reicht vom Einzelunternehmer, der alles selbst macht, bis zu Teams mit getrennten Rollen (Vertrieb, Buchhaltung, Support, Projektleitung). Gearbeitet wird am Schreibtisch und unterwegs am Handy. Laut Nutzer soll alles „irgendwie möglich sein“; keine Situation ist zweitrangig.
- **Endkunden der Mandanten im Kundenportal** (Subdomain oder eigene Domain, im Branding des Mandanten): Firmen- und Privatkunden. Sie stellen Anfragen, geben Angebote frei, sehen Rechnungen und zahlen online, laden Mitarbeiter ein, schreiben Tickets und unterschreiben Dokumente.
- **Betreiber in der Administration**: SaaS-Betrieb von Manduo selbst (Mandanten, Abos, Zahlungen, Add-ons).

## Product Purpose

Manduo ist das Kundenportal für Dienstleister und Handwerk: von der Anfrage bis zur bezahlten Rechnung. Ein Mandant verwaltet Kunden, Anfragen, Angebote mit Freigaben, Aufträge, Projekte mit Zeiten, Rechnungen nach deutschem Umsatzsteuerrecht, Tickets, Dokumente und Managed Services. Seine Kunden erledigen ihren Teil selbst im Portal. Erfolg heißt: weniger Hin und Her per E-Mail und Telefon, schnellere Freigaben und schneller bezahlte Rechnungen.

## Positioning

Verwaltung und white-label Kundenportal sind ein System: Was der Mandant anlegt, sieht und bearbeitet sein Kunde im eigenen Portal. Dazu kommen Freigaben mit Betragsgrenzen und Vier-Augen-Prinzip beim Kunden und rechtssichere deutsche Abrechnung (E-Rechnung, revisionssicheres Archiv), wahlweise nativ oder über sevDesk.

Neue Ausrichtung (Dezember 2026): Manduo wird anpassbar und modular. Die Datenstruktur ist offen wie bei Twenty (eigene Felder auf allen Standardobjekten, eigene Objekte, Relationen, alles per API erreichbar). Die Modularität folgt Salesforce (Funktionsbereiche als installierbare Apps mit Objekten, Ansichten, Automatisierungen und Rechten). Die Gestaltung folgt Notion.

## Operating Context

- Tägliche Arbeit in Listen und Detailseiten: Kontakte, CRM, Aufträge, Projekte, Termine, Angebote, Rechnungen, Ausgaben, Zahlungen, Artikel, Lager, Tickets, Nachrichten, Automatisierungen, Integrationen, Einstellungen.
- Belege als PDF (Angebote, Rechnungen, Briefe), Versand per E-Mail, Post (Druckservice) oder Portal.
- Integrationen: sevDesk, clockin, Twenty CRM, Stripe, Mollie, Cal.eu, Stalwart (E-Mail), n8n über API und Webhooks.
- KI-Assistent als Add-on: arbeitet selbstständig an Entwürfen, fragt nach und holt Freigaben ein, führt nie finale Aktionen aus.
- Sandbox- bzw. Testmodus je Mandant.

## Capabilities and Constraints

- Mandantentrennung in Anwendung und Datenbank; zwei getrennte Rollenwelten (Mitarbeiter des Mandanten, Mitarbeiter des Endkunden).
- Ein führendes System: Ist sevDesk aktiv, sind die entsprechenden Funktionen in Manduo gesperrt.
- Organisation = B2B, Kunde ohne Organisation = Privatkunde.
- Stack: Next.js (eigene Version mit abweichenden APIs), Tailwind, Go-API, opngw. Die UI baut auf shadcn/ui auf; die heutige Kumo/base-ui-Schicht darf dafür neu gedacht werden.
- Oberfläche und Texte auf Deutsch.

## Brand Commitments

- Das Manduo-Logo (Wortmarke) bleibt.
- Das Kundenportal trägt das Branding des Mandanten (Logo, Akzentfarbe `brand_accent`); die Verwaltung und Team-Benachrichtigungen tragen das Manduo-Branding.
- Alles andere an der heutigen Optik darf grundlegend neu gedacht werden, solange alle Funktionen erhalten bleiben.
- Bewusste Entscheidung (Dezember 2026): Manduo folgt dem Kategoriestandard eines sehr sauberen SaaS-Produkts, ohne eigene Themenwelt, minimalistisch in Schwarz, Weiß und warmem Grau; Farbe nur in Diagrammen. Vorbild für Komponenten ist Notion, Messlatte für die Verarbeitung sind Vercel, Linear, Stripe und Attio. Mehrere Aktionen erscheinen als Gruppe oder als Hauptaktion mit Menü.

## Evidence on Hand

- Produktbeschreibung, Plan und Fortschritt: `README.md`, `PLAN.md`, `ROADMAP.md`.
- E-Mail-Gestaltung: `DESIGN.html` (gilt für E-Mails, nicht für die App).
- Echte Demo-Mandanten in der Entwicklungsdatenbank (Benouarets DigITal mit Kunde HMA Bau). Kundennamen, Kennzahlen und Referenzen dürfen nicht erfunden werden.

## Product Principles

1. Eine Oberfläche für jede Betriebsgröße: einfach genug für die Ein-Personen-Firma, strukturiert genug für Teams mit Rollen.
2. Der nächste Schritt ist immer sichtbar: offene Freigaben, fällige Rechnungen und wartende Kunden stehen vor allem anderen.
3. Endgültiges bleibt bewusst: Festsetzen, Versenden, Stornieren und Löschen sind klar erkennbare, bewusste Handlungen.
4. Desktop und Handy sind gleichwertig.
5. Das Portal gehört dem Mandanten: Seine Marke führt, Manduo tritt zurück.
6. Offen und anpassbar: Jeder Betrieb formt Manduo selbst, mit eigenen Feldern, Objekten und Ansichten, ohne Code und ohne die rechtssicheren Kernabläufe (Rechnung, Steuer, Archiv) aufzuweichen.
7. Modular: Funktionsbereiche lassen sich als Apps zu- und abschalten; was ein Betrieb nicht braucht, sieht er nicht.

## Accessibility & Inclusion

WCAG 2.2 AA ist Pflicht für alle drei Oberflächen.
