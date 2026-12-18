# Roadmap Verbesserungen (Design, UX, Barrierefreiheit)

> Ergänzt [ROADMAP.md](ROADMAP.md) um die laufende Qualitätsarbeit an der Oberfläche.
> Ein Punkt wird in dem Commit abgehakt, der ihn abschließt.
> Zielstandard: WCAG 2.2 AA, siehe [Prüfprotokoll](docs/compliance/barrierefreiheit-wcag.md).
>
> Stand: 2026-12-18

| Phase | Ziel | Status | Abhängigkeit |
|---|---|---|---|
| [I0 – Live-Abnahme](#i0--live-abnahme) | Alles statisch Geprüfte einmal im Browser bestätigen | 🟢 fertig | devcmd (NB-UNIX001) |
| [I1 – Automatische Wächter](#i1--automatische-wächter) | Rückfälle verhindern, ohne dass jemand daran denken muss | 🟡 in Arbeit | – (Teile brauchen I0-Umgebung) |
| [I2 – Einheitliche Bausteine](#i2--einheitliche-bausteine) | Weniger Sonderwege, gleiches Verhalten überall | 🟢 fertig | – |
| [I3 – Abläufe und Rückmeldungen](#i3--abläufe-und-rückmeldungen) | Häufige Wege schneller und klarer | 🟡 in Arbeit | I0 für Messungen |
| [I4 – Mobil](#i4--mobil) | Handy als vollwertiger Arbeitsplatz | 🟡 in Arbeit | I0 |
| [I5 – Leistung](#i5--leistung) | Spürbar schnellere Seiten | 🟡 in Arbeit | Staging für Verwaltung |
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
Testumgebung seit 2026-12-18: Postgres per `devcmd compose` auf NB-UNIX001 (Port per
`devcmd forward`), API, Worker und Web lokal; Testdaten über die API angelegt.

- [x] axe (WCAG 2.2 AA) über 32 Verwaltungsseiten, Dunkelmodus und Detailseiten mit Daten – 0 Befunde; Best Practices auf fünf Kernseiten – 0 Befunde
- [x] Fokus-Probe Verwaltung – 0 Befunde
- [x] Administration (8 Seiten) und öffentliche Seiten (Buchung, Hilfe, Status, Registrierung, Rechtliches) mit axe, hell und dunkel – 0 Befunde
- [x] Portal mit echtem Kundenzugang (Portalnutzer per Einladung angelegt): 19 Seiten axe, Dunkelmodus und Fokus – 0 Befunde
- Gezielte Prüfung (Chrome, Playwright):
  - [x] Kalender mit deutscher Sprache (Dezember, Mo–So)
  - [x] Artikel-Dialog: Pflichtfeld, ⌘S prüft und fokussiert das leere Feld, Meldung nur einmal
  - [x] Rückfrage „Änderungen verwerfen?“ (Artikel-Dialog, Angebots-Studio); ohne Eingabe keine Rückfrage
  - [x] Listensuche: Fokus bleibt nach Enter, „Keine Treffer“, Ansage, Zurücksetzen leert das Feld
  - [x] Tastenkürzel: ⌘/, ⌥⇧N (Hauptaktion), ⌥⇧D (Thema); Taste D allein tut nichts
  - [x] Rechnungen: Auswahl angesagt, PDF- und XRechnung-ZIP laden, Sammelversand fragt nach und meldet fehlendes Postfach klar
  - [x] Kundenseite: Umsatzdiagramm lädt im Reiter „Analysen“ nach
  - [x] iPhone: Suchfeld 16 px (kein Zoom); 404-Seite deutsch; keine Laufzeitfehler
  - Gefunden und behoben: Zeilen-Checkboxen hießen nur „Auswählen“ (jetzt mit Zeilenname); ⌥⇧N fand auf sechs Seiten keine Hauptaktion
  - [x] Dunkelmodus: Angebots-Studio und Schalter sauber (Senden-Knopf des Assistenten nicht prüfbar, kein KI-Dienst angebunden)
  - [ ] Signatur-Editor: Link/Bild-Feld behält die Textauswahl (braucht verbundenes Postfach; Safari, Firefox)
  - [x] Fehlerseiten bei ausgefallener API: Verwaltung, Portal und Buchung zeigen „Etwas ist schiefgelaufen“ mit „Erneut versuchen“; Statusseite meldet „Eingeschränkter Betrieb“
  - [x] Ladeplatzhalter: blitzte bei ~0,5 s Ladezeit kurz halb sichtbar auf; Verzögerung auf 0,3 s erhöht
  - [x] Schmale Felder am iPhone passen (Board-Karten, Automationen); dabei gefunden: Spaltenwahl auf Board-Karten war auf Touch unsichtbar – behoben, ebenso Aktionen in Benachrichtigungen
  - [ ] Passwortmanager bietet in Schlüsselfeldern nichts an (manuell)
  - [ ] Klickflächen: X auf Signaturfeldern, Ziehgriff der Auswertungskacheln
- [x] **Ergebnis:** [Prüfprotokoll](docs/compliance/barrierefreiheit-wcag.md) mit Datum, Browsern und Befunden aktualisiert. Manuelle Restpunkte (Signatur-Editor, Passwortmanager, Klickflächen ohne Testdaten, Safari/Firefox) wandern nach I6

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

- [x] Breite Tabellen am Handy als Karten (alle `DataTable`s unter 640 px: Titel, beschriftete Felder, Aktionen oben rechts, Checkbox links; explizite ARIA-Rollen für VoiceOver). Live geprüft: Kontakte, Rechnungen, Artikel, Angebote, Portal – kein waagerechter Überlauf, axe ohne Befund
- [x] Angebots- und Rechnungsdialog am Handy: hatte schon Schritte (Steuerung/Dokument, Reiter); live gefunden und behoben: Summe und Speichern waren nur in der Dokumentansicht sichtbar, jetzt in beiden
- [x] Untere Aktionsleiste auf Detailseiten: live geprüft und verworfen – Detailseiten sind kurz (≈ 1,5 Bildschirme), die Hauptaktion steht direkt unter dem Titel, „Details“ schwebt bereits unten
- [x] Ziehen am Touchscreen: Projekt-Board per dnd-kit (Halten 0,2 s, dann ziehen); Positionen, Formularfelder und Datenbank-Board nutzen natives Ziehen, das iPhones nicht können – dort führen Hoch/Runter-Knöpfe bzw. die (jetzt sichtbare) Spaltenwahl; nutzlose Ziehgriffe auf Touch ausgeblendet
- [ ] **Ergebnis:** Kernabläufe auf iPhone und Android einmal komplett durchgeführt

## I5 – Leistung

Ziel: Gefühlt sofortige Seitenwechsel.

- [x] Messung im Produktions-Build (2026-12-18, eigenständiger Server, Chrome):
  - Öffentliche Seiten (Status, Hilfe, Registrierung, Buchung, Rechtliches): LCP 0,07–0,16 s am Desktop, 0,40–0,48 s als gedrosseltes Handy (4× CPU, langsames Netz); CLS 0; INP 0–90 ms, nur das Info-Symbol der Registrierung 230 ms bei 4× Drosselung
  - Verwaltung und Portal lassen sich im Produktionsmodus nur mit echtem OIDC-Login messen; dort gilt die Bundle-Analyse: Erstladen 344–463 KB gz je Seite, öffentliche Seiten 212–272 KB
  - Offen: Web Vitals der Verwaltung mit Testzugang auf einer Staging-Umgebung
- [x] Bilder: Brand-Kit-Raster und CMS-Bildfelder laden verzögert (`loading="lazy"`, `decoding="async"`); Logos oben bleiben sofort. Feste Maße entfallen, weil Logos und Uploads beliebige Seitenverhältnisse haben und die Container die Höhe begrenzen
- [x] Große Client-Bundles nachladen, per `next analyze` bestätigt: pdf.js und Sitzungsansicht des Assistenten (Markdown) kommen erst bei Bedarf (≈ 327 KB je Verwaltungsseite nicht mehr im Erstladen), Umsatzdiagramm der Kundenseite im Reiter „Analysen“, Kalender (react-day-picker, date-fns) erst beim Öffnen (−21 KB gz je Verwaltungsseite). Bewusst sofort: Diagramme der Startseite (oben sichtbar, Nachladen würde springen). Größter verbleibender Block: Base UI (≈ 80 KB über den öffentlichen Seiten) und die Studio-Dialoge auf Listenseiten
- [ ] Streaming: langsame Bereiche einer Seite einzeln nachladen statt die ganze Seite zu blockieren
- [ ] **Ergebnis:** Zielwerte LCP < 2,5 s, INP < 200 ms, CLS < 0,1 erreicht

## I6 – Nachweis und Recht

Ziel: Barrierefreiheit belegbar, bevor B2C-Kunden produktiv zahlen.

- [ ] Manuelle Screenreader-Durchläufe: VoiceOver (macOS, iOS), NVDA (Windows) über den B2C-Kernprozess
- [ ] Manuelle Restpunkte aus I0: Safari und Firefox, Passwortmanager in Schlüsselfeldern, Signatur-Editor mit verbundenem Postfach (Textauswahl beim Link), Klickflächen auf Signaturfeldern und Auswertungskacheln
- [x] [Prüfprotokoll](docs/compliance/barrierefreiheit-wcag.md) auf den Stand Dezember 2026 gebracht (mit Kennzeichnung live/statisch)
- [ ] Juristische Klärung der BFSG-Anwendbarkeit (Portal mit Online-Zahlung für Verbraucher)
- [ ] Erklärung zur Barrierefreiheit auf der Produktivdomain mit Feedback-Weg
- [ ] Barrierefreiheit der erzeugten PDFs (Angebote, Rechnungen): Tags, Sprache, Lesereihenfolge
- [ ] **Ergebnis:** Veröffentlichte Erklärung, gestützt auf Protokoll und Tests
