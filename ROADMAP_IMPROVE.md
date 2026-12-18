# Roadmap Verbesserungen (Design, UX, Barrierefreiheit)

> Ergänzt [ROADMAP.md](ROADMAP.md) um die laufende Qualitätsarbeit an der Oberfläche.
> Ein Punkt wird in dem Commit abgehakt, der ihn abschließt.
> Zielstandard: WCAG 2.2 AA, siehe [Prüfprotokoll](docs/compliance/barrierefreiheit-wcag.md).
>
> Stand: 2026-12-18

| Phase | Ziel | Status | Abhängigkeit |
|---|---|---|---|
| [I0 – Live-Abnahme](#i0--live-abnahme) | Alles statisch Geprüfte einmal im Browser bestätigen | ⚪ offen | devcmd-Testfeature |
| [I1 – Automatische Wächter](#i1--automatische-wächter) | Rückfälle verhindern, ohne dass jemand daran denken muss | 🟡 in Arbeit | – (Teile brauchen I0-Umgebung) |
| [I2 – Einheitliche Bausteine](#i2--einheitliche-bausteine) | Weniger Sonderwege, gleiches Verhalten überall | 🟢 fertig | – |
| [I3 – Abläufe und Rückmeldungen](#i3--abläufe-und-rückmeldungen) | Häufige Wege schneller und klarer | 🟡 in Arbeit | I0 für Messungen |
| [I4 – Mobil](#i4--mobil) | Handy als vollwertiger Arbeitsplatz | ⚪ offen | I0 |
| [I5 – Leistung](#i5--leistung) | Spürbar schnellere Seiten | 🟡 in Arbeit | I0 |
| [I6 – Nachweis und Recht](#i6--nachweis-und-recht) | Barrierefreiheit belegbar machen (BFSG) | 🟡 in Arbeit | I0, I1 |

Legende: ⚪ offen · 🟡 in Arbeit · 🟢 fertig · ⏸️ zurückgestellt

**Reihenfolge (abgestimmt am 2026-12-18):** I1 (statischer Teil) und I2 zuerst, ohne Testumgebung.
I0 sobald das devcmd-Testfeature steht, danach I3–I5 nach Messwerten. Aus I6 jetzt nur das
Prüfprotokoll; Rechtliches vor dem B2C-Produktivstart. Vorerst keine CI-Pipeline.

---

## Bereits erledigt (Dezember 2026)

Statisch geprüft (Typecheck, Lint, Code-Suche), Teile vor dem 17.12. auch mit axe und Fokus-Probe:
Detail-Panels vereinheitlicht, Feld-Beschriftungen automatisch verknüpft, Fehler am Feld verknüpft,
Fokusanzeigen, Klickflächen ≥ 24 px, Hover-Aktionen per Tastatur und Touch, Kopier-Ansagen,
Pflichtfeld-Kennzeichnung, Passwortmanager-Schutz für Schlüsselfelder, Fehler- und Ladeseiten,
reduzierte Bewegung, Blättern und Suche ohne Fokusverlust, 16 px Eingaben auf Handys,
deutsche Texte und Zahlenformate, einheitliche Meldungen.

---

## I0 – Live-Abnahme

Ziel: Die seit dem 17.12. nur statisch geprüften Änderungen einmal real bestätigen.
Wartet auf das neue devcmd-Testfeature; bis dahin keine Dev-Server und kein Colima.

- [ ] Testlauf mit axe (WCAG 2.2 AA + Best Practices) über Verwaltung, Portal, Administration, öffentliche Seiten – Ziel 0 Befunde
- [ ] Fokus-Probe (sichtbarer Fokus auf jedem Bedienelement) – Ziel 0 Befunde
- [ ] Gezielte Sichtprüfung der offenen Punkte:
  - [ ] Kalender mit deutscher Sprache (Wochentage, Monatsnamen)
  - [ ] Fehlerkasten mit Feldbeschriftungen; Artikel-Dialog zeigt Fehler nur einmal
  - [ ] Dunkelmodus: Senden-Knopf, Studio-Chip
  - [ ] Signatur-Editor: Link/Bild-Feld behält die Textauswahl (Safari, Chrome, Firefox)
  - [ ] Fehlerseiten (Verwaltung, Portal, öffentlich, global) einmal auslösen
  - [ ] Ladeplatzhalter flackert nicht bei schnellen Seiten
  - [ ] Listensuche: Fokus bleibt nach Enter, Zurück-Knopf synchronisiert das Feld
  - [ ] iPhone: kein Zoom beim Antippen; schmale Felder (Board-Karten, Automationen) passen
  - [ ] Passwortmanager bietet in Schlüsselfeldern nichts an
  - [ ] Klickflächen: X auf Signaturfeldern, Ziehgriff der Auswertungskacheln
- [ ] **Ergebnis:** Prüfprotokoll mit Datum, Browsern und Befunden aktualisiert

## I1 – Automatische Wächter

Ziel: Was wir von Hand gefunden haben, soll nicht wiederkommen.

- [x] `eslint-plugin-jsx-a11y` (empfohlene Regeln) eingeschaltet; 153 Befunde abgebaut: Fehlalarme durch eigene Bausteine per Konfiguration, bewusste Muster mit begründeter Ausnahme, echte Lücke im Formular-Baukasten behoben
- [x] Eigene Lint-Regeln (`web/eslint-rules/manduo.mjs`): kein `window.prompt/confirm/alert`, Hover-Aktionen nur mit Fokus-Variante, `target="_blank"` nur mit `rel` und `NewTabHint`, Meldungen enden mit Satzzeichen; 17 Altfälle behoben
- [ ] axe-Test als Playwright-Suite im Repo (heute nur im Scratchpad) mit festen Routen und Testdaten
- [ ] Kontrast-Prüfung der Design-Tokens (hell und dunkel) als Unit-Test
- [ ] ⏸️ CI-Lauf (Typecheck, Lint, Go-Tests, axe) – vorerst bewusst keine Pipeline
- [ ] **Ergebnis:** Ein Barrierefreiheits-Rückfall fällt bei `npm run lint` auf

## I2 – Einheitliche Bausteine

Ziel: Gleiche Aufgabe, gleicher Baustein. Heute gibt es viele Eigenbauten mit eigenem Verhalten.

- [x] Rohe `<select>` und `<textarea>` umgestellt: neuer Baustein `NativeSelect` (Filter, Einstellungen, Datenbank), `Textarea` (Artikel, Vertrag, CMS). Bewusst eigen: Eingaben im Assistenten und im Chat, Felder auf dem Dokumentpapier, Formular-Vorschau, Status-Auswahl im Ticket-Panel, Gruppenwechsel auf Board-Karten
- [x] Rohe `<input>` gesichtet: 211 Stellen, davon 142 versteckte Felder und 42 Texteingaben. Studio-Felder (36 Verwendungen), Artikel-Dialog, Buchungszeiten und Ordnerpfad nutzen jetzt den Stil von `Input`; bewusst eigen bleiben Papierfelder und die Eingaben im Assistenten
- [x] `RequiredMark` in `TextField`, `DateField`, `SelectField`, `TextAreaField` eingebaut; Pflichtfelder zeigen überall dasselbe rote Sternchen
- [x] Hover-Aktionen als gemeinsames Muster: `RowActions` (Maus beim Überfahren, Tastatur beim Fokus, Touch immer); die Lint-Regel verweist darauf
- [x] Schriftgrößen unter 12 px: 73 Stellen in der App auf 12 px angehoben (Badges auf Standardgröße, Kürzel-Pillen 11 px). Bewusst kleiner bleiben Papier und Vorschauen (Dokumente, E-Mail-Fußzeile, Branding), der Zähler am Glockensymbol, Beschriftungen auf dem PDF im Unterschriften-Baukasten sowie dichte Kalender- und Wiedergabeansichten
- [x] Positionslisten von Angebot und Rechnung zusammengeführt (`components/documents/position-list.tsx`, `divRound` nur noch in `lib/money.ts`); rund 400 Zeilen weniger. Zeilen- und Steuerberechnung bleiben bewusst getrennt, sie rechnen inhaltlich verschieden
- [x] Sehr große Dateien aufgeteilt: zehn Komponenten über 1000 Zeilen in Abschnittsmodule zerlegt (z. B. `billing/invoice-create/`, `sales/quote-create/`), keine Datei mehr über 1000 Zeilen; Exporte und Importpfade unverändert
- [x] Angebot an Rechnung angeglichen (beim Aufteilen gefunden): Positionsrabatt begrenzt und beim Speichern verständlich gemeldet, stabile Zeilenschlüssel, Rabatt in der Seitenleiste sichtbar
- [x] **Ergebnis:** DESIGN.md beschreibt jeden Baustein; neue Seiten brauchen keine Eigenbauten

## I3 – Abläufe und Rückmeldungen

Ziel: Weniger Klicks und Unsicherheit in den häufigsten Wegen.

- [x] Suchergebnisse ansagen: nach Suche oder Filter „12 Treffer“ für Screenreader, sichtbar „1–25 von 120“; leere Treffer zeigen „Keine Treffer“ mit „Suche und Filter zurücksetzen“
- [x] Speichern-Knöpfe: Fokus bleibt beim Absenden erhalten; ein zweites Absenden per Enter wird abgefangen
- [x] Ungespeicherte Änderungen: Rückfrage „Änderungen verwerfen?“ beim Schließen von Angebot, Rechnung, Brief, Vertrag, Beleg, Kunde und allen `CreateDialog`s (Escape, Klick daneben, X, Abbrechen); CMS-Editor warnt beim Neuladen oder Schließen des Tabs (`useLeaveGuard`); auch Links innerhalb der App fragen nach (Zurück-Knopf des Browsers nicht abfangbar)
- [x] Leere Zustände: Tabellen nutzen einheitlich `ListEmpty`; durch Suche oder Filter leere Listen sagen „Keine Treffer“ statt „Noch keine … angelegt“
- [x] Tastenkürzel-Übersicht auf ⌘/ bzw. Strg+/ (nicht `?`, WCAG 2.1.4); Thema-Wechsel von Einzeltaste D auf ⌥⇧D verlegt. ⌘S speichert, ⌥⇧N öffnet die Hauptaktion
- [x] Mehrfachauswahl und Sammelaktionen: Archivieren für Kontakte, Tickets, Dokumente, Artikel und in der Datenbank-Ansicht (Projekte u. a.); Rechnungen als PDF- oder XRechnung-ZIP und gesammelter E-Mail-Versand ausgestellter Rechnungen; die Auswahl wird angesagt
- [x] Ladeplatzhalter je Seitentyp: Listen wie bisher, 27 Detailrouten in Verwaltung und Portal mit Kopf, Inhaltsspalte und Detail-Panel
- [ ] **Ergebnis:** Kernabläufe Anfrage → Angebot → Rechnung → Zahlung ohne Sackgasse durchgespielt

## I4 – Mobil

Ziel: „Alles irgendwie möglich“ auch am Handy (PRODUCT.md).

- [ ] Breite Tabellen am Handy als Kartenliste statt seitlichem Scrollen
- [ ] Angebots- und Rechnungsdialog am Handy: Schritte statt Zweispalter
- [ ] Untere Aktionsleiste für die Hauptaktion auf Detailseiten
- [ ] Ziehen-und-Ablegen am Touchscreen (Board, Positionen) prüfen
- [ ] **Ergebnis:** Kernabläufe auf iPhone und Android einmal komplett durchgeführt

## I5 – Leistung

Ziel: Gefühlt sofortige Seitenwechsel.

- [ ] Messung: Core Web Vitals (LCP, INP, CLS) der zehn meistbesuchten Seiten
- [x] Bilder: Brand-Kit-Raster und CMS-Bildfelder laden verzögert (`loading="lazy"`, `decoding="async"`); Logos oben bleiben sofort. Feste Maße entfallen, weil Logos und Uploads beliebige Seitenverhältnisse haben und die Container die Höhe begrenzen
- [ ] Große Client-Bundles nachladen: Sitzungsansicht des Assistenten (Markdown, Karten) lädt nicht mehr mit jeder Verwaltungsseite, Umsatzdiagramm der Kundenseite erst im Reiter „Analysen“; pdf.js lädt schon bei Bedarf. Offen: Messung mit Bundle-Analyse (braucht Build)
- [ ] Streaming: langsame Bereiche einer Seite einzeln nachladen statt die ganze Seite zu blockieren
- [ ] **Ergebnis:** Zielwerte LCP < 2,5 s, INP < 200 ms, CLS < 0,1 erreicht

## I6 – Nachweis und Recht

Ziel: Barrierefreiheit belegbar, bevor B2C-Kunden produktiv zahlen.

- [ ] Manuelle Screenreader-Durchläufe: VoiceOver (macOS, iOS), NVDA (Windows) über den B2C-Kernprozess
- [x] [Prüfprotokoll](docs/compliance/barrierefreiheit-wcag.md) auf den Stand Dezember 2026 gebracht (mit Kennzeichnung live/statisch)
- [ ] Juristische Klärung der BFSG-Anwendbarkeit (Portal mit Online-Zahlung für Verbraucher)
- [ ] Erklärung zur Barrierefreiheit auf der Produktivdomain mit Feedback-Weg
- [ ] Barrierefreiheit der erzeugten PDFs (Angebote, Rechnungen): Tags, Sprache, Lesereihenfolge
- [ ] **Ergebnis:** Veröffentlichte Erklärung, gestützt auf Protokoll und Tests
