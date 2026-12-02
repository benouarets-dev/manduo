# Barrierefreiheit & WCAG 2.2 AA – Prüfprotokoll (Manduo)

> **Stand:** 2026-11-26 · **Zielstandard:** WCAG 2.2 Level AA (EN 301 549 / BFSG-Vorbereitung)

---

## 1. Umgesetzte Maßnahmen nach WCAG 2.2 AA

| WCAG-Kriterium | Anforderung | Umsetzung in Manduo (`web/`) |
|---|---|---|
| **1.1.1 Nicht-Text-Inhalte** | Dekorative Icons ausblenden, sinnvolle Beschriftungen für Icon-Buttons | Dekorative Icons tragen `aria-hidden="true"`; Icon-Buttons (Benachrichtigungen, Designwechsel, Seitenleiste, Tabellenaktionen) erhalten klare deutsche `aria-label`- bzw. `sr-only`-Texte. |
| **1.3.1 Info & Beziehungen** | Semantische Landmarks, Tabellenköpfe, Formularverknüpfungen | `<header>`, `<main id="main-content">`, `<nav>`/`aria-label="Hauptnavigation"`, `<th scope="col">` inkl. `sr-only`-Kopfzeile für Aktionsspalten in `DataTable`, eindeutige `<label htmlFor>`-Zuordnung in `TextField`, `SelectField`, `TextAreaField`, `CheckboxField`. |
| **1.4.3 / 1.4.11 Kontrast** | Text ≥ 4,5:1, UI-Komponenten ≥ 3:1 | Design-Tokens aus `@cloudflare/kumo` im Hell- und Dunkelmodus (`--color-kumo-*`), konsistente Kontrastpaare auf Karten, Badges, Eingabefeldern und Fokusrändern. |
| **2.1.1 Tastatur** | Vollständige Bedienbarkeit ohne Maus | Base-UI/shadcn-Primitives (Dialoge, Tabs, Dropdowns, Menüs), Projektboard mit Tastaturbedienung, Dokumenten- und Signaturdialoge fokussierbar. |
| **2.3.3 Animation bei Interaktion** | Respektierung reduzierter Bewegung | Globale `@media (prefers-reduced-motion: reduce)`-Regel in `web/app/globals.css`. |
| **2.4.1 Blöcke umgehen** | Sprunglink zum Hauptinhalt | Fokus-sichtbarer Skip-Link (`Zum Hauptinhalt springen` → `#main-content`) in `web/components/shell.tsx` für Verwaltung und Kundenportal. |
| **2.4.2 Seitentitel** | Eindeutige, sprechende Titel | Next.js `Metadata`-Template `%s · Manduo` auf allen Seiten von Verwaltung und Portal. |
| **2.4.7 / 2.4.11 Fokus sichtbar & nicht verdeckt** | Deutlicher Fokusindikator, kein Verdecken durch Sticky-Header | Globales `:focus-visible` mit `outline: 2px solid var(--ring)`, `outline-offset: 2px` und `scroll-margin-top: 4.5rem` in `web/app/globals.css`. |
| **3.1.1 / 3.1.2 Sprache** | Dokumentsprache und deutsche Bedientexte | `<html lang="de">` in `web/app/layout.tsx`, durchgängig deutsche Screenreader-Beschriftungen (z. B. `ThemeToggle`, `NotificationsMenu`, `DataTable`). |
| **3.3.1 / 3.3.2 Fehleridentifikation & Labels** | Fehler programmatisch mit Eingabefeld verknüpft | `aria-invalid` und `aria-describedby` auf `TextField`, `SelectField`, `TextAreaField` und `CheckboxField` verweisen direkt auf Hinweis- und Fehlermeldungs-IDs (`*-hint`, `*-error`). |
| **4.1.2 Name, Rolle, Wert** | Aktiver Navigationszustand & Status | `aria-current="page"` auf aktiven Navigationslinks in `AppSidebar`, `aria-busy` auf absendenden Formularen (`SubmitButton`), semantische Rollen auf Alerts (`role="alert"`). |

---

## 2. Geprüfte Kernabläufe & offene Pilot-Prüfpunkte

- **Automatisierte Prüfungen:** TypeScript, ESLint (`eslint-config-next`), SSR-Tests für interaktive Regler (Aufbewahrungsregler mit Screenreader-Texten), Tastatur-Tooltip-Prüfung und Produktionsbuild bestanden.
- **Vor B2C-Produktivstart zusätzlich empfohlen (M0/M10 Rechts- & Abnahmeprüfung):**
  1. Manuelle Screenreader-Durchläufe (VoiceOver macOS/iOS, NVDA Windows) über den kompletten B2C-Kernprozess (Anfrage → Angebot → Widerrufsdialog → Rechnung → Online-Zahlung → Datenschutzexport).
  2. Juristische Prüfung der BFSG-Anwendbarkeit und Veröffentlichung einer finalen Erklärung zur Barrierefreiheit auf der produktiven Domain `manduo.app`.
