---
name: Manduo
description: Kundenportal für Dienstleister und Handwerk; schwarz, weiß und grau, Komponenten nach dem Vorbild von Notion.
colors:
  ground: "oklch(0.977 0 0)"
  surface: "oklch(1 0 0)"
  raised: "oklch(1 0 0)"
  subtle: "oklch(0.968 0 0)"
  hover: "oklch(0.946 0 0)"
  line: "oklch(0.922 0 0)"
  line-strong: "oklch(0.87 0 0)"
  text: "oklch(0.21 0 0)"
  text-strong: "oklch(0.13 0 0)"
  text-muted: "oklch(0.5 0 0)"
  text-faint: "oklch(0.55 0 0)"
  ink: "oklch(0.205 0 0)"
  ink-hover: "oklch(0.32 0 0)"
  focus: "oklch(0.45 0 0)"
  danger: "oklch(0.55 0.2 27)"
  danger-tint: "oklch(0.965 0.02 27)"
  chart-blue: "oklch(0.55 0.2 262)"
  on-ink: "oklch(1 0 0)"
typography:
  kpi:
    fontFamily: "Geist, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "24px"
    fontWeight: 600
    lineHeight: 1.333
    letterSpacing: "-0.025em"
    fontFeature: "\"tnum\""
  title:
    fontFamily: "Geist, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1.176
  body:
    fontFamily: "Geist, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.176
  body-input:
    fontFamily: "Geist, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Geist, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "12px"
    fontWeight: 500
    lineHeight: 1.333
  mono:
    fontFamily: "Geist Mono, ui-monospace, monospace"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.333
rounded:
  sm: "4.8px"
  md: "6.4px"
  lg: "8px"
  xl: "11.2px"
spacing:
  row: "10px"
  cell: "12px"
  cell-x: "20px"
  gap: "24px"
  page-x: "40px"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-ink}"
    rounded: "{rounded.md}"
    padding: "0 14px"
    height: "36px"
    typography: "{typography.body}"
  button-primary-hover:
    backgroundColor: "{colors.ink-hover}"
  button-outline:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.md}"
    padding: "0 14px"
    height: "36px"
  button-outline-hover:
    backgroundColor: "{colors.hover}"
    textColor: "{colors.text-strong}"
  button-destructive:
    backgroundColor: "{colors.danger}"
    textColor: "{colors.on-ink}"
    rounded: "{rounded.md}"
    height: "36px"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "36px"
    typography: "{typography.body-input}"
  badge-neutral:
    backgroundColor: "{colors.subtle}"
    textColor: "{colors.text-strong}"
    rounded: "{rounded.md}"
    padding: "2px 6px"
    typography: "{typography.label}"
  badge-destructive:
    backgroundColor: "{colors.danger-tint}"
    textColor: "{colors.danger}"
  card:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.xl}"
    padding: "16px 20px"
  kpi-strip:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.xl}"
    padding: "16px 20px"
    typography: "{typography.kpi}"
  table-head:
    textColor: "{colors.text-muted}"
    height: "40px"
    padding: "0 12px"
    typography: "{typography.label}"
  sidebar:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.text}"
    width: "16rem"
  sidebar-item-active:
    backgroundColor: "{colors.hover}"
    textColor: "{colors.text-strong}"
    rounded: "{rounded.md}"
---

# Design System: Manduo

## Overview

**Creative North Star: "Das leere Blatt"**

Manduo ist schwarz, weiß und warm-grau wie Notion. Farbe tragen nur Diagramme und Rot für Fehler, Überfälliges und Endgültiges. Für die Komponenten ist Notion das Vorbild: flache Flächen, graue Hover-Hinterlegungen statt Rahmen und Schatten, ruhige Typografie. Bei Verarbeitung und Dichte messen wir uns an Vercel, Linear, Stripe und Attio. Die Seitenleiste liegt bündig am linken Rand auf einem warmen, fast weißen Grau; daneben liegt die Arbeit direkt auf Weiß, ohne Rahmen um die Fläche und ohne Linie unter der Kopfzeile. Seitentitel sind groß und fett (28 px, 700), wie Notion-Seiten.

Die Oberfläche ist kompakt gesetzt, weil hier täglich in Listen und Detailseiten gearbeitet wird: 13 px als Arbeitsgröße, Hairline-Ränder, keine Schatten in der Fläche. Zahlen stehen tabellarisch, damit Beträge in Sekunden lesbar sind.

Beide Modi kommen aus einer Quelle: Jede Farbe der `--m-*`-Palette ist mit `light-dark()` definiert und folgt `color-scheme`, das `next-themes` über die Klasse `.dark` setzt. Im Dunkelmodus kehrt sich Tinte um: Hauptaktionen sind dort weiß mit dunkler Schrift. Im Kundenportal und auf Buchungsseiten tritt Manduo zurück: Dort übernimmt die Akzentfarbe des Mandanten `--primary`.

**Key Characteristics:**
- Warme Graureihe (Farbton 85, Chroma ≤ 0,008), Tinte fast Schwarz als Hauptaktion
- Farbe nur in Diagrammen; Rot nur für Fehler, Überfälliges und Endgültiges
- Systemschrift wie Notion (ui-sans-serif, -apple-system, Segoe UI), kompakte Stufung 12/13/14/16 px, tabellarische Ziffern bei allen Beträgen
- Flach: Hover und Auswahl als graue Fläche, keine Schatten außer bei schwebenden Ebenen
- Je Bereich eine sichtbare Hauptaktion; weitere Aktionen im Menü daneben (SplitButton) oder als ButtonGroup

## Colors

Eine warme Graureihe (OKLCH, Farbton 85, kaum Sättigung) mit fast schwarzer Tinte als einziger Stimme; alle Werte mit eigenem Dunkelwert über `light-dark()` in `web/app/globals.css`.

### Tinte
- **Tinte** (`--m-accent`, hell oklch(0.205 0 0), dunkel oklch(0.95 0 0)): `--primary` für Hauptaktionen, Auswahl, Schalter, aktive Symbole. Schrift darauf `--m-accent-fg` (weiß bzw. fast schwarz).
- **Tinte Hover** (`--m-accent-hover`): `--primary-hover`.
- **Fokus** (`--m-focus`, oklch(0.45 0 0) bzw. 0.75): `--ring`, mindestens 3:1 zur Fläche.
- **Links** (`text-link`): Text stark, Unterstreichung bei Hover. Links unterscheiden sich durch Gewicht und Kontext, nicht durch Farbe.

### Zustände
- **Gefahr** (`--m-danger`, oklch(0.55 0.2 27)): `--destructive`, Überfälliges, Fehler, endgültige Aktionen; Tönung `--m-danger-tint`. Die einzige Farbe außerhalb von Diagrammen.
- **Erfolg, Warnung, Info** (`success`, `warning`, `info` und ihre Tönungen) sind neutral: starker Text auf grauer Fläche. Der Zustand steckt im Wort („Bezahlt“, „Entwurf“), nicht in der Farbe.

### Neutral
- **Grund** (`--m-ground`, oklch(0.977 0 0)): Hintergrund hinter der Arbeitsfläche, zugleich `--sidebar`.
- **Arbeitsfläche** (`--m-surface`, weiß): `--background` und `--card`.
- **Erhöht** (`--m-raised`): `--popover`, im Dunkelmodus eine Stufe heller als die Fläche.
- **Dezent** (`--m-subtle`): `--muted` und `--secondary`, ruhige Hinterlegungen und neutrale Badges.
- **Hover** (`--m-hover`): `--accent`, Hover und aktive Navigation.
- **Hairline** (`--m-line`): `--border`; **Hairline kräftig** (`--m-line-strong`): `--input`.
- **Text** (`--m-text`), **Text stark** (`--m-text-strong`), **Text gedämpft** (`--m-text-muted`, `--muted-foreground`), **Text blass** (`--m-text-faint`).

### Diagramme
Diagramme dürfen Farbe tragen: `--chart-1` Blau (Farbton 262), `--chart-2` Petrol, `--chart-3` Amber, `--chart-4` Violett, `--chart-5` Rot, danach `--m-text-faint`. Eine Reihe zuerst; weitere nur, wenn die Daten sie verlangen.

### Mandantenfarbe
Kundenportal- und Buchungsseiten überschreiben `--primary`, `--primary-hover` (`color-mix(in oklch, <accent>, black 10%)`), `--primary-foreground` (nach YIQ-Kontrast) und `--ring` mit `brand_accent` (Ersatz #0052CC), dazu `--brand-accent`, `--brand-secondary`, `--brand-accent-fg`. Umgesetzt in `web/components/booking/booking-brand-shell.tsx`. Das Kundenportal (`app/portal/[slug]/(konto)/layout.tsx`) setzt die Mandantenfarbe noch nicht; das ist offen.

### Named Rules
**The Ink Rule.** Schwarz (im Dunkelmodus Weiß) ist die einzige Akzentfarbe der Verwaltung: Hauptaktion, Auswahl, Fokus. Keine Farbe als Dekoration.

**The Red Means Stop Rule.** Rot steht nur für Fehler, Überfälliges und endgültige Aktionen.

**The Charts Only Rule.** Bunt sind ausschließlich Datenreihen in Diagrammen; Dokumentvorschauen (A4, Signaturen) zeigen die Farben, die der Mandant gewählt hat.

**The Tenant Leads Rule.** Im Kundenportal und auf Buchungsseiten verwenden Komponenten nur `primary`, `ring` und `--brand-*`, nie `--m-accent` direkt.

## Typography

**Arbeitsschrift:** die Systemschrift wie bei Notion (`ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI Variable Display", "Segoe UI", Helvetica, Arial`). Keine Webschrift zu laden, auf jedem Gerät vertraut.
**Mono:** Geist Mono (`--font-geist-mono`) für Code, Schlüssel und Kennungen. `--font-heading` ist identisch mit der Arbeitsschrift: Es gibt keine eigene Display-Schrift.

Die Tailwind-Stufen sind in `@theme` bewusst verkleinert: `text-xs` 12 px, `text-sm` 13 px, `text-base` 14 px, `text-lg` 16 px.

### Hierarchy
- **Kennzahl** (600, 24 px, `tracking-tight`, `tabular-nums`): Werte der Kennzahlenleiste und hervorgehobene Statistiken.
- **Titel** (600, 13 px): Kartentitel und Abschnittsüberschriften wie „Zu erledigen“.
- **Body** (400 bis 500, 13 px): Standardtext, Tabellenzellen, Knöpfe, Listeneinträge.
- **Body Eingabe** (400, 14 px, Zeilenhöhe 1,5): Texteingaben, Befehlssuche.
- **Label** (500, 12 px): Tabellenköpfe, Badges, Hilfs- und Zeitangaben in `text-muted-foreground`.

### Named Rules
**The 12 px Floor Rule.** In der App ist 12 px (`text-xs`) die kleinste Schrift. Kleiner nur auf Dokumentpapier und in Vorschauen, die ein fremdes Medium nachbilden (PDF, E-Mail), in Zählern auf Symbolen und in dichten Kalender- und Wiedergabeansichten.

**The Tabular Figures Rule.** Jeder Betrag, jede Anzahl und jede Seitenzahl wird mit `tabular-nums` gesetzt, damit Spalten fluchten und Zahlen beim Aktualisieren nicht springen.

## Layout

- **Shell:** shadcn-Sidebar in der Standardvariante, bündig links mit Hairline rechts, einklappbar auf Symbolbreite (16rem, mobil 18rem als Overlay, eingeklappt 3rem). Einträge 14 px, 30 px hoch, Text in `--m-sidebar-text`; die Suche ist ein Eintrag wie jeder andere (Symbol, „Suchen“, ⌘K).
- **Kopfzeile:** 48 px hoch, sticky, ohne Trennlinie (wie Notion), mit Seitenleisten-Umschalter, Breadcrumb und rechts Benachrichtigungen und Thema.
- **Inhalt:** `main#main-content` mit maximal 1400 px Breite, zentriert, Abstand 16 px (mobil), 24 px (`sm`), 40 px (`lg`) seitlich und 24 bis 32 px vertikal; Blöcke stehen in 24 px Abstand.
- **Seitenpanele:** Assistent und Leitfaden schieben den Inhalt ab `lg` bzw. `xl` um 24rem (`pr-96`) ein, statt ihn zu überdecken.
- **Raster:** Kennzahlen zweispaltig, ab `lg` vierspaltig. Karten mit 20 px Innenabstand seitlich und 16 px oben.
- **Breakpoints:** Tailwind-Standard (`sm` 640, `md` 768, `lg` 1024, `xl` 1280 px). Desktop und Handy sind gleichwertig.
- **Druck:** DIN A4 hochformatig ohne Rand; Seitenleiste, Kopfzeile und schwebende Elemente werden ausgeblendet.

## Elevation & Depth

Flach wie Notion, mit tonaler Schichtung: Grund (Grau) unter Arbeitsfläche (Weiß) unter Popover (im Dunkelmodus heller). Tiefe in der Fläche entsteht durch Hairlines und graue Hinterlegungen, nicht durch Schatten.

**Shadow Vocabulary:**
- Keine Schatten auf Knöpfen, Feldern, Karten, Listen und Navigation.
- `shadow-lg` / `shadow-2xl`: nur schwebende Ebenen wie Befehlssuche, Dialoge, Popover, Menüs; Hintergrundabdunklung `bg-black/30`.

### Named Rules
**The Float Only Rule.** Schatten gibt es nur für Ebenen, die über dem Inhalt schweben. Karten, Listen und Tabellen liegen flach mit Hairline.

## Shapes

Basisradius `--radius` 0.5rem; abgeleitet `rounded-sm` 4.8 px, `rounded-md` 6.4 px, `rounded-lg` 8 px, `rounded-xl` 11.2 px. Knöpfe, Felder, Badges und Menüeinträge nutzen `rounded-md`, die kleinsten Größen `rounded-sm`. Karten, Kennzahlenleiste und die Befehlssuche nutzen `rounded-xl`. Zustandspunkte sind runde 8-px-Kreise. Ränder sind immer 1-px-Hairlines in `--border` (Flächen) oder `--input` (Bedienelemente).

## Components

### Buttons
Ruhige, flache Knöpfe auf Base UI (`render` für Links und Auslöser), ohne Schatten. Höhe 36 px (`default`), 28 px (`sm`), 24 px (`xs`), 40 px (`lg`); quadratische Symbolgrößen gleicher Höhe. Schrift 13 px, 500.
- **default:** Tinte (Schwarz, im Dunkelmodus Weiß), Hover `--primary-hover`.
- **outline:** Fläche, Rand `--input`, Hover `--accent`.
- **secondary / ghost:** graue bzw. keine Fläche, Hover `--accent` (wie Notion).
- **destructive:** `--destructive`; für Stornieren, Löschen und ähnlich Endgültiges.
- **link:** `text-link`, Unterstreichung bei Hover.
- **Zustände:** Fokus `ring-3` in `ring/35`, deaktiviert 50 % Deckkraft, `aria-invalid` mit rotem Rand.

### Aktionsgruppen
**The One Primary Rule.** Je Bereich (Seitenkopf, Karte, Dialog) ist höchstens eine Aktion gefüllt. Weitere Aktionen stehen
- im Menü einer **SplitButton** (`web/components/ui/split-button.tsx`): links die Hauptaktion, rechts der Pfeil zum Menü mit verwandten Aktionen; oder
- in einer **ButtonGroup** (`web/components/ui/button-group.tsx`), wenn zwei bis drei gleichrangige Umriss-Aktionen nebeneinander nötig sind.
Lose Reihen aus drei und mehr Einzelknöpfen gibt es nicht.

### Inputs
Feld, Textbereich, Auswahl und Kalender teilen `inputVariants`: Fläche, Rand `--input`, ohne Schatten, 36 px hoch, 14 px Text. Fokus färbt den Rand in `--ring` mit `ring-3` in `ring/20`; Fehler über `aria-invalid` mit `--destructive`. Platzhalter in `--muted-foreground`. Auf Touch-Handys haben Eingaben mindestens 16 px, damit iOS beim Antippen nicht zoomt.
- **Bausteine:** `Input`, `Textarea`, `NativeSelect` (Liste des Betriebssystems, für Filter, Gruppen und kurze Listen), `OptionSelect` (gestaltete Auswahl), `DateInput`. Im Dokument-Studio `studioInputClass` (gleicher Stil, 12 px). Eigene `<input>`, `<select>` oder `<textarea>` nur auf Dokumentpapier und in Eingaben, die selbst einen Rahmen haben (Assistent, Chat).
- **Formularfelder:** `TextField`, `SelectField`, `TextAreaField`, `DateField` bringen Beschriftung, Hinweis (i), Fehlermeldung und Pflicht-Sternchen mit. Freie Paare aus `Label` und Feld stehen in `FieldScope`, das beide per ID verknüpft.
- **Pflichtfelder:** rotes Sternchen über `RequiredMark`; Screenreader hören „(Pflichtfeld)“. Das Feld selbst trägt `required`.
- **Fehler:** `ActionForm` prüft im Browser, fokussiert das erste ungültige Feld, verknüpft Meldungen neben dem Feld automatisch und nennt im Kasten oben nur Fehler, die nirgends am Feld stehen.
- **Schlüssel und Fremdpasswörter:** `type="password"` in `TextField` (oder `secretField`) hält Passwortmanager fern.

### Badges
Graue Fläche mit starkem Text, 12 px, 500, `rounded-md`, 2 × 6 px Innenabstand. Nur `destructive` ist rot getönt; `default`, `success`, `warning`, `secondary` sind neutral, `outline` hat einen Rand.

### Tables
Hairline zwischen Zeilen, keine Außenlinien in der Tabelle selbst. Kopf 40 px, 12 px, 500, `--muted-foreground`. Zellen 12 px seitlich, 10 px vertikal. Hover `bg-muted/50`, ausgewählt `bg-muted`. Seitennavigation (`Pager`) darunter mit „von–bis von gesamt“ links und Umriss-Symbolknöpfen rechts.

### Cards
`rounded-xl`, Hairline, weiße Fläche. Kopf mit 13-px-Titel, Inhalt 20 px Innenabstand, Fußzeile mindestens 48 px mit Hairline oben: links Zeitraum, rechts eine Link-Aktion mit Pfeil (`DashboardCardLink`).

### Navigation
Seitenleiste auf dem Grund mit Wortmarke, Bereichsumschalter (Segmentsteuerung in `rounded-lg` mit Hairline), Suchfeld und gruppierter Navigation. Einträge 13 px, Symbole 16 px in `--muted-foreground`; aktiv mit grauer Hinterlegung (`--accent`), Schrift 500 und Symbol in Tinte, wie in Notion.

### Befehlssuche
Suchfeld in der Seitenleiste (32 px, `rounded-md`, Hairline, Tastenhinweis „⌘K“ bzw. „Ctrl K“). Öffnet eine Palette bei 12 vh von oben, maximal 36rem breit, `rounded-xl`, `shadow-2xl`, mit 48-px-Eingabezeile und gruppierten Treffern.

### Empty States
Zentriert, 48 px vertikaler Innenabstand: optional Symbol, Titel 13 px 500, Erklärung in `--muted-foreground` (maximal `max-w-sm`), darunter optional die nächste Aktion.

### Detail-Panel
Rechte Spalte auf Detailseiten aus `SidebarCard` (Kopf mit Symbol, Titel, optional Anzahl und Aktion) und `Detail`-Zeilen (Label links, Wert rechtsbündig, mindestens 40 px hoch). Unter `lg` öffnet es als `DetailSheet` von unten.

### Zeilenaktionen
Aktionen, die erst beim Überfahren einer Zeile erscheinen, stehen in `RowActions`; die Zeile trägt `group/row`. Sie werden auch bei Tastaturfokus und auf Touch-Geräten immer sichtbar. Die Lint-Regel `manduo/hover-reveal-focus` erzwingt das.

### Positionslisten
Angebot und Rechnung teilen `components/documents/position-list.tsx`: Karten in der Seitenleiste (Ziehen, Bearbeiten, Hoch/Runter, Entfernen, je 24 px) und Zeilen auf dem Papier. Jede Position hat einen festen `rowKey`.

### Rückfragen
Endgültiges fragt über `AlertDialog` nach: in Formularen über `ActionForm` mit `confirm`, sonst über `ConfirmAction`. Browser-Dialoge (`prompt`, `confirm`, `alert`) gibt es nicht; Eingaben wie eine Link-Adresse fragt ein Popover ab.

### Meldungen
Bestätigungen und Fehler als `toast` in ganzen Sätzen mit Punkt („Angebot versendet.“). Stille Zustandswechsel, etwa „Kopiert“ an einem Knopf, sagt zusätzlich eine `role="status"`-Region an.

### Links in neuem Tab
Immer mit `rel="noreferrer"` und `<NewTabHint />` im Linktext (Screenreader hören „öffnet in neuem Tab“); bei reinen Symbolknöpfen steht „(neuer Tab)“ in der Beschriftung. Ein Pfeil-Symbol allein reicht nicht.

### Laden und Fehler
Seitenwechsel zeigen nach 0,2 s `PageLoading` (Kopf, Werkzeugleiste, Liste) im Inhaltsbereich; Seitenleiste und Kopfzeile bleiben stehen. Fehler zeigen in Verwaltung und Portal eine Meldung mit „Erneut versuchen“ im Inhaltsbereich, auf öffentlichen Seiten eine `PortalCard`.

### Signature: Kennzahlenleiste
Eine einzige durchgehende Leiste (`rounded-xl`, Hairline) mit vier Zellen und Hairline-Trennern statt vier Karten, zweispaltig auf schmalen Bildschirmen. Jede Zelle ist ein Link zu ihrer Liste: Label 13 px gedämpft, Wert 24 px 600 tabellarisch, Notiz 12 px. Überfälliges steht in `--destructive`. Hover und Fokus hinterlegen die Zelle mit `bg-muted/60`.

### Signature: Zu erledigen
Liste in einer Karte, dringendstes zuerst. Jede Zeile: 8-px-Zustandspunkt (Rot für Überfälliges, sonst Tinte oder Grau), Titel und Detail, rechts Betrag tabellarisch und ein Chevron, der bei Hover 2 px nach rechts rückt. Leer: „Alles erledigt“ mit Häkchen.

## Do's and Don'ts

### Do:
- **Do** Farben ausschließlich über die semantischen Tokens (`primary`, `muted-foreground`, `border`, `destructive` …) oder die `--m-*`-Palette setzen, damit Hell- und Dunkelmodus aus einer Quelle kommen.
- **Do** mehrere Aktionen als SplitButton oder ButtonGroup bündeln.
- **Do** Beträge, Anzahlen und Seitenzahlen mit `tabular-nums` setzen.
- **Do** Inhalte gruppieren mit Hairlines (`border`, `--m-line`) und `rounded-xl`-Containern statt mit eingefärbten Flächen.
- **Do** Endgültiges (Festsetzen, Versenden, Stornieren, Löschen) mit der Variante `destructive` oder einer klar benannten Hauptaktion auszeichnen.
- **Do** den Fokus sichtbar lassen: globaler 2-px-Umriss in `--ring` mit 2 px Abstand, `scroll-margin-top` 4.5rem unter der festen Kopfzeile.
- **Do** im Portal und auf Buchungsseiten `--primary` mit der Mandantenfarbe überschreiben und den Vordergrund nach Kontrast wählen.
- **Do** Klickflächen mindestens 24 × 24 px groß machen (WCAG 2.5.8), auch für Symbolknöpfe in dichten Listen.
- **Do** vor dem Commit `pnpm lint` laufen lassen: Es prüft Barrierefreiheit (jsx-a11y) und die Projektregeln in `web/eslint-rules/manduo.mjs`.

### Don't:
- **Don't** Farbe außerhalb von Diagrammen und Rot-für-Fehler einführen.
- **Don't** Kennzahlen als Reihe einzelner Karten bauen; dafür gibt es die Kennzahlenleiste.
- **Don't** Karten, Listen oder Tabellen mit Schatten anheben; Schatten sind schwebenden Ebenen vorbehalten.
- **Don't** Tailwind-Rohfarben (`amber-500`, `emerald-600`, `sky-*`) verwenden; außer in Dokumentvorschauen gibt es sie nicht.
- **Don't** Schatten auf Knöpfe, Felder oder Karten legen.
- **Don't** im Kundenportal `--m-accent` direkt verwenden; dort führt die Marke des Mandanten.
- **Don't** Text oder Symbole mit Deckkraft unter 100 % oder Hellgrau (`slate-400`) abschwächen, wenn sie etwas bedeuten; der Kontrast fällt sonst unter 4,5 : 1 bzw. 3 : 1.
