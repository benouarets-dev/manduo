# Manduo für macOS (SwiftUI)

Stand: 17. Dezember 2026 · Status: Plan, noch nicht umgesetzt

## Ziel

Eine Mac-App im Stil der Notion-App, die sich von der Web-Anwendung kaum bis gar nicht unterscheidet. Wer im Browser arbeitet, findet in der App dieselben Seiten, dieselbe Navigation und dieselben Bedienelemente. Die App ergänzt nur, was ein Browser nicht kann: ein natives Fenster mit Tabs, Menüleiste und Tastenkürzel, Mitteilungen und Dock-Badge, Drag & Drop von Belegen, Offline-Hinweise und Deep Links.

## Grundsatzentscheidung: native Hülle, gemeinsame Oberfläche

| Weg | Gleichheit zum Web | Aufwand | Pflege |
|---|---|---|---|
| **A. SwiftUI-Hülle mit WKWebView (empfohlen)** | identisch, weil es dieselbe Oberfläche ist | klein bis mittel | eine Oberfläche, neue Funktionen sofort in beiden |
| B. Komplett native SwiftUI-Oberfläche | nur durch Nachbauen jeder Seite, driftet mit jeder Änderung | sehr groß (über 100 Seiten) | zwei Oberflächen dauerhaft synchron halten |
| C. Mischform: native Seitenleiste, Web-Inhalt | Seitenleiste weicht zwangsläufig ab | mittel | Navigation doppelt pflegen |

**Empfehlung: Weg A.** Notion macht es selbst so: Die Notion-Desktop-App zeigt dieselbe Web-Oberfläche in einem nativen Fensterrahmen. Nur so ist die Vorgabe „kaum bis gar nicht unterscheiden“ dauerhaft haltbar. SwiftUI übernimmt Fenster, Titelleiste mit Tabs, Menüs, Einstellungen, Mitteilungen und die Brücke zum System. Die Inhalte kommen aus der Web-App.

## Aufbau

```mermaid
flowchart LR
    subgraph Mac["Manduo.app (SwiftUI)"]
      W["Fenster und Tabs<br/>(WindowGroup, eigene Tab-Leiste)"]
      V["WKWebView je Tab<br/>(gemeinsamer WKWebsiteDataStore)"]
      B["Brücke<br/>(WKScriptMessageHandler)"]
      N["Systemdienste<br/>(Mitteilungen, Badge, Keychain, Spotlight)"]
    end
    V -- "https" --> G["opngw → Manduo Web + API"]
    V <-- "postMessage" --> B
    B --> N
```

- **Fenster:** `WindowGroup` mit verstecktem Titel (`.windowStyle(.hiddenTitleBar)`), eigene Titelleiste wie im Notion-Screenshot: Ampel, Seitenleisten-Umschalter, Zurück/Vor, Tabs mit Seitentitel und Symbol, „+“ für neuen Tab. Mehrere Fenster sind erlaubt.
- **Tabs:** eigene SwiftUI-Tab-Leiste statt der systemeigenen Fenster-Tabs, damit sie exakt wie bei Notion aussieht. Jeder Tab hält eine `WKWebView`. Alle Tabs teilen einen `WKWebsiteDataStore`, damit die Anmeldung in allen Tabs gilt. Geschlossene Tabs lassen sich mit ⌘⇧T wieder öffnen.
- **Inhalt:** die normale Web-App unter `https://manduo.app` bzw. der Portal-Domain. Die Web-App erkennt die Hülle (User-Agent-Zusatz `ManduoDesktop/<Version>`) und schaltet in den **Desktop-Modus**:
  - Die eigene Kopfzeile entfällt. Breadcrumb und Seitenaktionen wandern in eine Zeile direkt unter den Tabs, wie bei Notion („General / Projekte · Bearbeitet 25. Aug. · Teilen · ☆ · …“).
  - Die Seitenleiste lässt oben Platz für die Ampel und rückt in die Titelleiste.
  - Der Seitenleisten-Umschalter der Titelleiste steuert die Seitenleiste der Web-App über die Brücke.
- **Anmeldung:** OIDC über opngw läuft im WebView selbst. opngw ist ein Erstanbieter-IdP, deshalb ist keine `ASWebAuthenticationSession` nötig. Die Sitzung liegt im persistenten Datenspeicher. Optional entsperrt Touch ID die App nach Inaktivität, die Sitzung bleibt dabei bestehen.

## Brücke zwischen Web und App

Die Web-App bekommt eine kleine Bibliothek `web/lib/desktop.ts`. Sie ist nur aktiv, wenn `window.webkit?.messageHandlers?.manduo` existiert; im Browser bleibt alles wie heute.

| Richtung | Nachricht | Wirkung |
|---|---|---|
| Web → App | `title { text, icon }` | Tab-Titel und Symbol |
| Web → App | `unread { count }` | Dock-Badge und Symbol in der Titelleiste |
| Web → App | `notify { title, body, href }` | macOS-Mitteilung; ein Klick öffnet `href` im passenden Tab |
| Web → App | `download { url, filename }` | Speichern-Dialog bzw. Downloads-Ordner (PDFs, DATEV-Export) |
| Web → App | `print { url }` | natives Druckfenster für Belege |
| Web → App | `openExternal { url }` | fremde Links im Standardbrowser |
| App → Web | `command { name }` | Menübefehle: Suche (⌘K), Neu (⌘N), Seitenleiste (⌘\\), Assistent (⌘J) |
| App → Web | `navigate { href }` | Deep Links, Mitteilungen, Spotlight |
| App → Web | `files { items }` | Belege aus Finder oder Mail per Drag & Drop an „Ausgabe erfassen“ |

Die Nachrichten sind versioniert (`v: 1`) und werden auf beiden Seiten geprüft. Nachrichten nimmt die App nur von der eigenen Domain bzw. den registrierten Portal-Domains an.

## Native Ergänzungen

- **Menüleiste:** Ablage (Neuer Tab ⌘T, Neues Fenster ⌘⇧N, Tab schließen ⌘W), Bearbeiten (systemeigen), Gehe zu (Übersicht, Kunden, Verkauf, Finanzen, Artikel, Kommunikation mit ⌘1–⌘6), Fenster, Hilfe.
- **Mitteilungen:** Benachrichtigungen aus Manduo (`/v1/notifications`, live über den vorhandenen Event-Strom) erscheinen als macOS-Mitteilungen, auch bei geschlossenem Fenster, solange die App läuft. APNs für Mitteilungen ohne laufende App kommt später.
- **Deep Links:** `manduo://` und Universal Links auf `manduo.app` öffnen die Seite in einem Tab.
- **Drag & Drop:** PDF- und Bild-Belege auf das Dock-Symbol oder ins Fenster ziehen, um eine Ausgabe zu erfassen (`ExpenseStudioDialog`).
- **Spotlight:** zuletzt geöffnete Kunden, Rechnungen und Projekte über `CSSearchableItem`; geöffnet wird per Deep Link.
- **Offline:** Ohne Verbindung zeigt die App eine native Seite mit „Erneut versuchen“, ohne Browser-Fehlerseite.
- **Mehrere Arbeitsbereiche:** Manduo-Verwaltung und Kundenportale (eigene Domains) als Arbeitsbereiche, umschaltbar wie Notion-Workspaces.
- **Updates:** Sparkle (Developer ID, notarisiert), alternativ Mac App Store. Die Inhalte aktualisieren sich ohnehin mit jedem Web-Deployment.

## Was die Web-App für die Gleichheit mit Notion noch braucht

Der Screenshot zeigt Notion-Bausteine, die es im Web noch nicht gibt. Sie gehören in die Web-App und erscheinen damit automatisch auch in der Mac-App:

1. **Seitenkopf wie Notion:** Symbol, großer Titel, Beschreibung darunter; rechts oben „Bearbeitet …“, Favorit (☆), Link kopieren, „…“-Menü.
2. **Ansichten je Liste** („Nach Status“, „Alle Projekte“, „Gantt“): gespeicherte Ansichten als Reiter mit Symbol, dazu Board, Tabelle, Kalender und Zeitleiste. Das ist der Schritt „Ansichten wie Notion“ aus dem Plan zur offenen Datenstruktur.
3. **Werkzeugleiste je Ansicht:** Filter, Sortierung, Automatisierungen, KI, Suche, Ansichtseinstellungen als Symbole, dazu „Neu ▾“ als Split-Button.
4. **Board-Spalten** mit Status-Pills, Zähler und „+ … erstellen“ am Spaltenende.
5. **Seitenleiste anpassen:** Favoriten, Bereiche ein- und ausblenden und sortieren; die Erste-Schritte-Liste unten in der Seitenleiste statt auf der Übersicht.
6. **Bereichsumschalter oben** mit Symbol und Text, wie „Home · Chat · Meetings“: vorhanden als Verwaltung/Administration.

## Projektstruktur

- Neues Verzeichnis `apps/macos/` im Monorepo (Xcode-Projekt `Manduo.xcodeproj`, Swift 6, SwiftUI, Mindestversion macOS 14).
- Ziele: `Manduo` (App), `ManduoBridge` (Swift-Paket für die Brücke, testbar ohne UI), später `ManduoShare` (Share Extension für Belege).
- Web-seitig: `web/lib/desktop.ts` (Brücke), Desktop-Modus in `Shell` (`data-desktop` am `<html>`), Kopfzeilen-Variante.
- CI: Build und Unit-Tests der Brücke auf macOS-Runnern; Signieren und Notarisieren beim Release.

## Meilensteine

| # | Inhalt | Ergebnis |
|---|---|---|
| D1 | Hülle: Fenster, eigene Titelleiste, ein WebView, Anmeldung, Desktop-Modus im Web | Manduo läuft im Mac-Fenster, optisch wie im Browser ohne Browserrahmen |
| D2 | Tabs, Zurück/Vor, mehrere Fenster, Menüleiste mit Kürzeln | Arbeiten wie in Notion mit Tabs |
| D3 | Brücke: Titel, Badge, Mitteilungen, Downloads, Drucken, externe Links | Alltag ohne Browser |
| D4 | Drag & Drop von Belegen, Deep Links, Spotlight, Offline-Seite | Nativ spürbarer Mehrwert |
| D5 | Notion-Bausteine im Web: Seitenkopf, Ansichten, Werkzeugleiste, Board, Seitenleiste anpassen | Web und App sehen aus wie im Screenshot |
| D6 | Verteilung: Sparkle oder App Store, Signierung, Notarisierung, Updatekanal | Auslieferbar |
| D7 | (später) iPad und iPhone mit derselben Hülle (`WKWebView`, angepasste Titelleiste) | eine Codebasis für alle Apple-Geräte |

## Offene Entscheidungen

| Frage | Vorschlag |
|---|---|
| Hülle (A) oder komplett nativ (B)? | A |
| Verteilung: Developer ID mit Sparkle oder Mac App Store? | Developer ID mit Sparkle zuerst, App Store später |
| iPad und iPhone im selben Projekt? | ja, nach D4 |
| Kundenportale in der App oder nur die Verwaltung? | beides als Arbeitsbereiche |
| Mindestversion macOS | 14 (Sonoma) |
