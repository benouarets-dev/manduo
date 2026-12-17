---
version: 1
slug: "web-app-verwaltung-overview-page-tsx"
primary_target: "web/app/(verwaltung)/overview/page.tsx"
related_targets: ["web/components/shell.tsx","web/app/globals.css"]
---

## Scope

Shell der Verwaltung (Seitenleiste, Kopfzeile, Inhaltsfläche) und die Übersicht `/overview`, als Muster für die Neugestaltung von Verwaltung, Kundenportal und Administration. Mode: Operate.

## Audience and job

Inhaber, Büro und Teams von Dienstleistungs- und Handwerksbetrieben, am Schreibtisch und am Handy. Auf der Übersicht sehen sie morgens, was heute dran ist, wie das Geschäft läuft, und springen in die Arbeit.

## Constraints

Manduo-Wortmarke bleibt, WCAG 2.2 AA, shadcn/ui als Basis (Kumo-Primitive werden über Tokens umgefärbt), alle Funktionen der bisherigen Übersicht bleiben erreichbar. Messlatte: Stripe Dashboard, Linear, Attio, Vercel.

## Direction contract

- **THESIS:** Der Kategoriestandard, kompromisslos sauber umgesetzt: ruhige Shell, klare Typografie und Zahlen, die man in Sekunden liest. Kein Themen-Kostüm und keine Spielerei, aber auch nicht die grobe Standardoptik mit Kartenwüste und bunten Diagrammen.
- **OWN-WORLD:** Kühles, fast weißes Grau als Grund. Inhalte liegen auf einer weißen, abgesetzten Arbeitsfläche (Inset-Panel) neben der Seitenleiste. Eine Akzentfarbe Manduo-Blau für Aktionen, Auswahl und Fokus. Rot, Amber und Grün nur für Zustände. Geist Sans als Arbeitsschrift, tabellarische Ziffern bei allen Beträgen, Hairline-Ränder, Radien 8 und 12 px, Schatten nur für schwebende Ebenen.
- **STORY:** Die Person versteht beim Öffnen, wie es um das Geschäft steht (Offene Posten, Überfälliges, Umsatz, Gewinn), sieht, was auf sie wartet, und erledigt es per Klick. Danach kann sie die Finanzdetails vertiefen.
- **FIRST VIEWPORT:** Links die Seitenleiste mit Wortmarke, Bereichsumschalter, Suche ⌘K und gruppierter Navigation. Rechts die weiße Arbeitsfläche mit schmaler Kopfzeile (Breadcrumb, Benachrichtigungen, Assistent, Thema). Darin die Begrüßung („Guten Morgen, Björn“ mit Datum), rechts die Hauptaktion „Rechnung schreiben“ und weitere Schnellaktionen. Darunter eine durchgehende Kennzahlenleiste mit vier Zellen und dann zwei Spalten: links „Zu erledigen“ als Liste mit Zustandspunkten und Beträgen, rechts der Umsatzverlauf der letzten zwölf Monate.
- **FORM:** Kategoriestandard („Das Übliche“), vom Nutzer bewusst gewählt statt der zugeteilten Richtung (ordered list position 4 assigned, canon chosen). seed:7ad6ce607e5d287e
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"

## Signature

Die Kennzahlenleiste: eine einzige, durchgehende Leiste mit vier Zellen und Hairline-Trennern statt vier Karten. Jede Zahl ist mit ihrer Liste verlinkt, und Überfälliges ist in Rot genannt.

## Open decisions

Kundenportal und Administration folgen nach Freigabe dieses Musters.
