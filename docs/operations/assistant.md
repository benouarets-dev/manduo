# KI-Assistent (Add-on)

Der Assistent erledigt Aufgaben selbstständig bis zum Entwurf: Er liest Daten, legt Rechnungs- und
Angebotsentwürfe an, fragt nach, wenn etwas unklar ist, und holt eine Freigabe ein, bevor er
anderes schreibt. **Festsetzen, Versenden, Zustellen, Stornieren und Löschen führt er nie aus.**
Jede Person wählt die Anzeige selbst (Menü im Assistenten oder **System → KI-Assistent →
Anzeige**, gespeichert als Cookie `manduo_assistant_mode`):

- **Unten rechts** (Standard): runder Knopf, der sich zu einem schwebenden Fenster aufklappt. Es
  bleibt beim Seitenwechsel offen und läuft zugeklappt weiter; der Knopf zeigt dann den Stand.
- **Seitenleiste:** dauerhaft rechts neben dem Inhalt. Unter 1024 px wird sie zum Fenster unten rechts.
- **Aus:** nichts sichtbar; Benachrichtigungen führen weiter zu `/assistant/{id}`.

Bedienung: **⌘J / Strg+J** öffnet den Assistenten und setzt den Cursor in die Eingabe. Auf
Detailseiten (Rechnung, Angebot, Kunde, Projekt, Ticket) bezieht sich ein Auftrag auf den
angezeigten Datensatz („Dieses Projekt“, entfernbar); die Vorschläge passen zur Seite. Die
Arbeitsspur zeigt je Schritt eine Ergebniszeile („1 Treffer: HMA Bau“, „Beratung Dezember ·
285,00 € netto“) und fasst mehr als drei erledigte Schritte am Stück zusammen. Antworten werden
als Markdown dargestellt; Freigaben zeigen die Felder lesbar, die Rohdaten auf Wunsch.

## Aufbau

| Teil | Ort | Aufgabe |
|---|---|---|
| Modell | `internal/assistant/model.go` | Mistral-kompatibles Chat-API (`MANDUO_AI_URL`, `MANDUO_AI_TOKEN`, `MANDUO_ASSISTANT_MODEL`) |
| Werkzeuge | `internal/assistant/tools.go` | Lesen, Entwürfe, Freigabe-Aktionen, Rückfrage |
| Sperre | `internal/assistant/guard.go` | `Permitted(method, path, body)`: einzige Liste erlaubter API-Aufrufe |
| Runner | `internal/assistant/runner.go` | Läuft im Worker, ruft Modell und Werkzeuge auf, schreibt das Protokoll |
| API | `/v1/assistant/…`, `/v1/subscription/addons/{code}` | Siehe [OpenAPI](../../api/openapi.yaml) |
| Oberfläche | `web/components/assistant` | Fenster unten rechts oder Seitenleiste (`assistant-dock.tsx`), Live-Ansicht, `/assistant` |

## Ablauf

1. Die Person beschreibt eine Aufgabe. Der Auftrag (`assistant_sessions`) speichert ihre Anmeldung
   (Aussteller, Subjekt, Organisation) und die aktuelle Seite als Kontext.
2. Der Worker holt fällige Aufträge mit Lease (5 Minuten) und ruft das Modell mit Systemhinweis,
   Verlauf und Werkzeugkatalog auf. Je Schritt nutzt das Modell höchstens ein Werkzeug.
3. Werkzeuge rufen die normale Manduo-API auf, über einen internen Handler im Namen der Person
   (wie der MCP-Server). Rechte, Validierung, Audit-Log und Automatisierungen gelten also genau wie
   bei ihr. Schreibende Aufrufe tragen `Idempotency-Key: assistant:<auftrag>:<aufruf>`.
4. Jeder Schritt landet sofort in `assistant_events`. Ein Trigger meldet ihn über
   `pg_notify('manduo_assistant')`, und die API streamt ihn per SSE an das Panel.
5. Bei einer Frage (`waiting_input`) oder einer nötigen Freigabe (`waiting_approval`) hält der
   Auftrag an und die Person bekommt eine Benachrichtigung. Antwort oder Freigabe stellen ihn
   wieder in die Warteschlange. Abgelehnte Aktionen gehen mit dem Hinweis an das Modell zurück.
   Vor der Freigabe kann die Person die Felder ändern, die das Werkzeug unter `Editable` nennt
   (`changes` in `POST …/approval`). Auswahlfelder müssen einen erlaubten Wert haben, und der
   Aufruf muss sich weiter bauen lassen. Ausgeführt wird die geänderte Fassung. Das Modell
   erfährt, welche Felder die Person angepasst hat.
6. Entwurfswerkzeuge schreiben eine Kurzfassung des Entwurfs (`record`: Kunde, Positionen,
   Summen) ins Protokoll; das Panel zeigt sie als Karte mit „Prüfen“ und, bei Angeboten,
   „Verwerfen“ (durch die Person, nicht den Assistenten). Änderungswerkzeuge lesen vorher den
   alten Stand (`Before`), schicken dessen Version als `If-Match` und legen ein Vorher/Nachher
   (`changes`) ab. Betrifft ein Ergebnis die offene Seite, lädt sie ihre Daten neu und leuchtet
   kurz auf.
7. Ohne Werkzeugaufruf endet der Durchgang (`idle`) mit einer Zusammenfassung und einer
   Benachrichtigung. Nach 16 Modellaufrufen pausiert der Auftrag; „weiter“ setzt ihn fort.

## Was der Assistent darf

| Stufe | Werkzeuge | Ausführung |
|---|---|---|
| Lesen | Kunden, Ansprechpartner, Projekte, Aufgaben, Angebote, Rechnungen, Artikel, Tickets, Anfragen, offene Abrechnung | selbstständig |
| Entwurf | Rechnungsentwurf anlegen/ändern, Rechnungsentwurf aus Projektzeiten, Angebotsentwurf anlegen/ändern | selbstständig |
| Freigabe | Interne Ticketnotiz, Projektaufgabe (intern), Eintrag in der Kontakthistorie, Kunde anlegen | erst nach „Freigeben“ |
| Final | Festsetzen, Versenden, Zustellen, Stornieren, Löschen, Zahlungen, Einstellungen | nie: kein Werkzeug, von der Sperre abgelehnt |

Die Sperre greift dreifach: beim Bau des Aufrufs im Runner, im internen Handler (`prepare` prüft
jede Anfrage mit Assistenten-Kennung) und durch die Werkzeuge selbst. Rechnungen gehen nur mit
`draft: true` durch, Ticketnachrichten nur mit `internal: true`, Projektaufgaben nur nicht öffentlich.
Dateien, PDFs, Exporte und Schlüssel kann der Assistent nicht lesen. Den Steuerfall bestimmt
das Rechnungsprofil, nicht der Assistent. Inhalte aus Datensätzen behandelt der Systemhinweis
als Daten, nicht als Anweisungen.

## Add-on, Preis und Limit

- `saas_addons` enthält das Add-on `assistant`: 19,00 € netto im Monat, 3.000.000 Tokens je
  Kalendermonat (Eingabe + Ausgabe). Preis und Limit lassen sich dort ändern.
- **Buchen** (Einstellungen → Tarif & Abo → Add-ons) erzeugt eine offene SaaS-Rechnung mit
  `addon_code`. Freigeschaltet wird über `operator_confirm_saas_payment`, wie bei Tarif-Upgrades.
  Mandanten können `tenant_addons` nicht selbst schreiben, nur kündigen.
- **Kündigen** gilt zum Ende des bezahlten Zeitraums.
- Verbrauch: `assistant_usage` je Mandant und Monat. Vor jedem Modellaufruf prüft der Worker
  Buchung und Limit; ist es erreicht, hält der Auftrag mit einem Hinweis an.
- Im Testmodus (Sandbox) steht der Assistent nicht zur Verfügung.

## Betrieb

- Migration `00152_assistant`.
- Der KI-Dienst kommt künftig über das opngw-Binding `ai` (opngw M30, in Entwicklung). Bis dahin
  zeigen API **und** Worker mit `MANDUO_AI_URL` auf ein Mistral-kompatibles Chat-API, lokal etwa
  `https://api.mistral.ai` mit `MANDUO_AI_TOKEN=<Mistral-Schlüssel>`. Ohne `MANDUO_AI_URL` ist der
  Assistent abgeschaltet (`503 assistant_unavailable`), und der Worker startet keinen Runner.
- `MANDUO_ASSISTANT_MODEL` ist standardmäßig `mistral-medium-latest`.
- Vorübergehende Fehler des KI-Dienstes (429/5xx, Netzwerk) führen zu einem neuen Versuch nach
  30 Sekunden, andere Fehler halten den Auftrag mit einer Meldung an.
