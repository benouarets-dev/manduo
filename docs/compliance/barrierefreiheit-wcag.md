# Barrierefreiheit & WCAG 2.2 AA – Prüfprotokoll (Manduo)

> **Stand:** 2026-12-18 · **Zielstandard:** WCAG 2.2 Level AA (EN 301 549 / BFSG-Vorbereitung)
> Weitere Arbeit: [ROADMAP_IMPROVE.md](../../ROADMAP_IMPROVE.md)

---

## 1. Umgesetzte Maßnahmen nach WCAG 2.2 AA

Spalte „Prüfung“: **live** = im Browser mit axe-core und Fokus-Probe bestätigt (zuletzt 2026-12-17, 0 Befunde);
**statisch** = per Typecheck, Lint und Code-Suche geprüft, Live-Bestätigung offen (Roadmap I0).

| WCAG-Kriterium | Anforderung | Umsetzung in Manduo (`web/`) | Prüfung |
|---|---|---|---|
| **1.1.1 Nicht-Text-Inhalte** | Dekorative Icons ausblenden, Icon-Buttons beschriften | Dekorative Icons mit `aria-hidden`; Icon-Buttons mit deutschem `aria-label`/`sr-only`. Symbole, die eine Bedeutung tragen (Bankkonto, Systemstandard), haben `role="img"` und Namen statt nur `title`. | live / statisch (Symbole) |
| **1.3.1 Info & Beziehungen** | Landmarks, Tabellenköpfe, Formularverknüpfungen | `<header>`, `<main id="main-content">`, Navigation als Landmark, `<th scope="col">`. Beschriftungen werden über `FieldScope` automatisch mit ihrem Feld verknüpft (73 Formularpaare). Eine Überschrift erster Ordnung je Seite. Pflichtfelder: Sternchen für Screenreader ausgeblendet, stattdessen „(Pflichtfeld)“ (`RequiredMark`). | live / statisch (Pflichtfelder) |
| **1.3.5 Zweck von Eingaben** | `autocomplete` für persönliche Daten | Name, E-Mail, Telefon, Firma, Adresse in Registrierung, Profil, Buchung, Firmendaten und Abo. Schlüssel- und Fremdpasswortfelder mit `new-password` und Ausschluss für Passwortmanager. | statisch |
| **1.4.3 Kontrast (Text)** | ≥ 4,5 : 1 | Design-Tokens im Hell- und Dunkelmodus; abgeschwächte Texte (Deckkraft, Hellgrau auf Papier) auf volle Hinweisfarbe bzw. `slate-500` angehoben. | live / statisch (Anhebungen) |
| **1.4.11 Kontrast (Nicht-Text)** | UI-Komponenten und Fokus ≥ 3 : 1 | Fokusrahmen in Assistent, Signatur-Editor und Fragekarten auf volle Ring-Farbe; Info-Symbol, Sterne und Schloss ohne Abschwächung. | statisch |
| **1.4.4 / 1.4.10 Zoom & Umbruch** | Nutzbar bis 400 %, kein waagerechtes Scrollen bei 320 px | Mobile Navigation, öffentliche Kopfzeile mit Fußleiste am Handy, Tabellen mit Mindestbreite der ersten Spalte; Eingaben auf Touch-Handys mit 16 px (kein Auto-Zoom in iOS). | live / statisch (16 px) |
| **2.1.1 Tastatur** | Vollständig ohne Maus bedienbar | Base-UI-Primitives; Projektboard per Tastatur; Hover-Aktionen erscheinen auch bei Tastaturfokus; Farbwähler und Editor-Werkzeuge fokussierbar. | live / statisch (Hover-Aktionen) |
| **2.3.3 Animation bei Interaktion** | Reduzierte Bewegung respektieren | Globale `prefers-reduced-motion`-Regel; Scrollen per Code über `scrollBehavior()` ebenfalls ohne Animation. | live / statisch (Scrollen) |
| **2.4.1 Blöcke umgehen** | Sprunglink | „Zum Hauptinhalt springen“ → `#main-content` in Verwaltung und Kundenportal. | live |
| **2.4.2 Seitentitel** | Sprechende Titel | Vorlage `%s · Manduo` bzw. Portalname; eigene Titel für Anmeldeprobleme und Fehlerseiten. | live / statisch (Fehlerseiten) |
| **2.4.3 Fokusreihenfolge** | Fokus geht nicht verloren | Blätter-Knöpfe bleiben beim Laden fokussierbar; Listensuche behält den Fokus nach Enter; Fehler im Formular fokussieren das erste ungültige Feld. | statisch |
| **2.4.4 Linkzweck** | Ziel aus dem Link erkennbar | Links in neuem Tab kündigen das an („öffnet in neuem Tab“, `NewTabHint`). | statisch |
| **2.4.7 / 2.4.11 Fokus sichtbar & nicht verdeckt** | Deutlicher Fokus, nicht unter Sticky-Elementen | Globales `:focus-visible` (2 px Ring, Abstand), `scroll-margin-top`; Diagramme mit eigenem Fokusrahmen. | live |
| **2.5.7 Ziehbewegungen** | Alternative zum Ziehen | Positionen per Hoch/Runter-Knöpfen, Board per Tastatur und Statusfeld, Signaturfelder per Klick platzierbar. | statisch |
| **2.5.8 Zielgröße (Minimum)** | ≥ 24 × 24 px oder ausreichender Abstand | Positionsknöpfe in Angebot/Rechnung, Entfernen in der Papiervorschau, Farbfelder auf 24 px. | statisch |
| **3.1.1 / 3.1.2 Sprache** | Dokumentsprache, deutsche Bedientexte | `<html lang="de">` auch auf der globalen Fehlerseite; Kalender mit deutscher Locale; Zahlen in `de-DE`; deutsche Texte in allen Primitives. | live / statisch (Kalender, Diagramme) |
| **3.3.1 Fehleridentifikation** | Fehler am Feld, programmatisch verknüpft | Standardfelder setzen `aria-invalid`/`aria-describedby`; das Formular-Gerüst verknüpft auch frei platzierte Fehlermeldungen automatisch. Nicht am Feld gezeigte Fehler nennt der Fehlerkasten mit Feldbeschriftung. | live / statisch (automatische Verknüpfung) |
| **3.3.2 Beschriftungen** | Sichtbare Labels, Pflicht erkennbar | Sichtbare Labels für alle Felder; Pflichtfelder technisch `required` (auch eigene CMS-Felder). | statisch (CMS) |
| **3.3.8 Barrierefreie Anmeldung** | Kein Gedächtnistest, Einfügen erlaubt | Anmeldung über OIDC; keine Einfüge-Sperren in Passwort- oder Codefeldern. | statisch |
| **4.1.2 Name, Rolle, Wert** | Zustände maschinenlesbar | `aria-current` in Navigation, Tabs und Schritten; `aria-busy` beim Absenden und Laden; Eingabe-Dialoge statt `window.prompt`. | live / statisch (Dialoge) |
| **4.1.3 Statusmeldungen** | Ohne Fokuswechsel angesagt | Meldungen über Sonner (Live-Region); Kopier-Knöpfe mit `role="status"`; Ladeplatzhalter „Seite wird geladen …“; Seitenanzeige der Blätterleiste als Live-Region. | statisch |

---

## 2. Prüfwerkzeuge

- **Automatisiert:** TypeScript, ESLint (`eslint-config-next`), Go-Tests, Produktionsbuild.
- **Im Browser (bis 2026-12-17):** axe-core über Playwright (WCAG 2.2 AA und Best Practices) und eine Fokus-Probe über alle Bedienelemente der Verwaltung, des Portals, der Administration und der öffentlichen Seiten – jeweils 0 Befunde. Die Skripte liegen noch nicht im Repo (Roadmap I1).
- **Seit 2026-12-18:** Live-Tests ausgesetzt, bis das devcmd-Testfeature steht. Alle als „statisch“ markierten Punkte werden in Roadmap I0 bestätigt.

## 3. Offene Prüfpunkte vor dem B2C-Produktivstart

1. Live-Abnahme aller statisch geprüften Maßnahmen (Roadmap I0).
2. Manuelle Screenreader-Durchläufe (VoiceOver macOS/iOS, NVDA Windows) über den B2C-Kernprozess: Anfrage → Angebot → Widerrufsdialog → Rechnung → Online-Zahlung → Datenschutzexport.
3. Barrierefreiheit der erzeugten PDFs (Tags, Sprache, Lesereihenfolge).
4. Juristische Prüfung der BFSG-Anwendbarkeit und Veröffentlichung einer finalen Erklärung zur Barrierefreiheit auf `manduo.app`.
