# n8n-nodes-manduo

Community-Knoten für [n8n](https://n8n.io), mit denen Workflows Daten in Manduo lesen und schreiben, Manduo-Automatisierungen starten und signierte Manduo-Ereignisse empfangen.

Das Paket enthält:

- **Manduo**: Aktionsknoten für Kunden, Ansprechpartner, Anfragen, Tickets, Projekte, Rechnungen und Automatisierungen. Der Knoten ist auch als Werkzeug für KI-Agenten in n8n nutzbar.
- **Manduo Trigger**: Startet einen Workflow, sobald Manduo ein Ereignis meldet. Der Knoten legt den Webhook in Manduo selbst an und entfernt ihn beim Deaktivieren wieder.
- **Manduo API**: Zugangsdaten für beide Knoten.

## Installation

1. Öffne in n8n **Einstellungen → Community Nodes**.
2. Wähle **Install** und gib `n8n-nodes-manduo` ein.
3. Bestätige den Hinweis zu Community-Knoten und installiere das Paket.

Bei selbst gehosteten Instanzen ohne Oberfläche geht es auch per `npm install n8n-nodes-manduo` im Verzeichnis `~/.n8n/nodes`. Starte n8n danach neu.

## Zugangsdaten

Lege in Manduo unter **Einstellungen → API & Sicherheit** einen API-Schlüssel an und kopiere den einmal angezeigten Wert. Lege in n8n anschließend Zugangsdaten vom Typ **Manduo API** an:

| Feld | Bedeutung |
| --- | --- |
| Basis-URL | `https://api.manduo.app` im Betrieb, lokal etwa `http://localhost:8787`. Ohne abschließenden Schrägstrich. |
| API-Schlüssel | Wird als `Authorization: Bearer <Schlüssel>` gesendet. |
| Mandanten-ID | Optional. Wird als `X-Manduo-Tenant` gesendet. Ohne Angabe bestimmt der Schlüssel den Mandanten. |

n8n prüft die Zugangsdaten mit `GET /v1/me`.

Welche Berechtigung der Schlüssel braucht:

| Zweck | Berechtigung |
| --- | --- |
| Lesen von Kunden, Tickets, Projekten, Anfragen | Lesen |
| Rechnungen lesen | Abrechnung lesen |
| Anlegen von Kunden, Tickets, Aufgaben, Notizen; Automatisierung starten | Schreiben |
| Automatisierungslauf abrufen, vollständige Flow-Definitionen | Verwaltung |
| **Manduo Trigger** (Webhook anlegen und löschen) | Verwaltung |

Lege für Trigger und schreibende Workflows am besten getrennte Schlüssel an.

## Vorgänge

| Ressource | Vorgänge |
| --- | --- |
| Kunde | Abrufen, Alle abrufen (Suche, archivierte), Anlegen |
| Ansprechpartner | Alle abrufen (je Kunde) |
| Anfrage | Alle abrufen (Status, Kunde, Suche) |
| Ticket | Abrufen, Alle abrufen (Status, Typ, Priorität, Kunde, Projekt, Queue, Suche), Anlegen, Interne Notiz hinzufügen |
| Projekt | Abrufen, Alle abrufen, Aufgabe anlegen |
| Rechnung | Abrufen, Alle abrufen (Status, Suche) |
| Automatisierung | Alle abrufen, Starten (mit JSON-Eingabe), Lauf abrufen |

Hinweise:

- **Alle abrufen** folgt automatisch `nextCursor` (bzw. `page` bei Ansprechpartnern), bis alle Einträge oder das gewünschte Limit erreicht sind.
- Jeder `POST` sendet einen eigenen `Idempotency-Key` (UUID je Element). Manduo erkennt damit doppelt eingegangene identische Anfragen. Eine erneute Ausführung des Workflows erzeugt neue Schlüssel und legt Datensätze daher erneut an.
- Fehler der API (RFC 9457, `application/problem+json`) erscheinen als lesbare Meldung mit Code, etwa „Dem API-Schlüssel fehlt die nötige Berechtigung (forbidden)“. Feldfehler aus `errors` stehen in der Beschreibung.
- **Automatisierung → Starten** ruft `POST /v1/automations/{id}/run` auf und liefert den eingeplanten Lauf (HTTP 202). Die Eingabe steht im Flow unter `trigger.data` und zusätzlich direkt unter `trigger.<feld>` bereit. Den Stand des Laufs liefert **Lauf abrufen**, sofern der Schlüssel Verwaltungsrechte hat.
- Ohne Verwaltungsrechte liefert **Automatisierung → Alle abrufen** nur ID, Name, Beschreibung, Aktiv-Status und Auslösertyp.

## Manduo Trigger

Wähle die gewünschten Ereignisse, etwa **Rechnung bezahlt** oder **Ticket erstellt**, und aktiviere den Workflow. Der Knoten

1. legt mit `POST /v1/webhooks` einen Webhook auf seine n8n-Adresse an,
2. speichert ID und das einmal ausgegebene Geheimnis in den statischen Daten des Workflows,
3. prüft bei jeder Zustellung die Signatur und
4. entfernt den Webhook beim Deaktivieren mit `DELETE /v1/webhooks/{id}`.

Ändern sich Ereignisse oder Adresse, ersetzt der Knoten den Webhook beim nächsten Aktivieren.

### Signaturprüfung

Manduo signiert jede Zustellung im Header `X-Manduo-Signature`:

```
X-Manduo-Signature: t=<Unix-Sekunden>,v1=<Hex-HMAC-SHA256>
```

Signiert wird der Text `<t>.<unveränderter Body>` mit dem Geheimnis des Webhooks. Der Trigger berechnet die Signatur am rohen Body nach, vergleicht zeitkonstant und lehnt Zustellungen mit HTTP 401 ab, wenn die Signatur fehlt, falsch ist oder der Zeitstempel mehr als fünf Minuten abweicht (einstellbar unter **Optionen → Toleranz für Zeitstempel**).

Die Ausgabe enthält den Body (`event`, `tenantId`, `deliveryId`, `timestamp`, `objectType`, `objectId`) und unter `headers` die Werte von `X-Manduo-Event` und `X-Manduo-Delivery`. Mit den IDs lädst du das Objekt im nächsten Schritt über den Manduo-Knoten, etwa **Rechnung → Abrufen** mit `{{ $json.objectId }}`.

Manduo wiederholt fehlgeschlagene Zustellungen. Die Option **Doppelte Zustellungen ignorieren** (Standard: an) merkt sich die letzten 200 `deliveryId`s und quittiert Wiederholungen mit HTTP 200, ohne den Workflow erneut zu starten.

## Manduo-Flow per Webhook aus n8n starten

Flows mit Webhook-Auslöser haben eine öffentliche Adresse `POST /v1/automation-hooks/{token}`. Der Token wird beim Anlegen oder Erneuern der Zugangsdaten des Flows einmal angezeigt. Ein API-Schlüssel ist nicht nötig. Der Body steht im Flow als `trigger.body` bereit.

Ohne Signaturpflicht genügt der Knoten **HTTP Request**:

- Methode: `POST`
- URL: `https://api.manduo.app/v1/automation-hooks/<token>`
- Body: JSON, etwa `{ "orderId": "{{ $json.id }}", "total": {{ $json.total }} }`

Die Antwort ist HTTP 202 mit `{ "runId": "…" }`.

Verlangt der Flow eine Signatur, berechne sie vorher in einem **Code**-Knoten (dafür muss `NODE_FUNCTION_ALLOW_BUILTIN=crypto` gesetzt sein) und sende denselben Text als Body:

```js
const crypto = require('crypto');
const secret = $env.MANDUO_FLOW_SECRET; // Geheimnis des Flows
const body = JSON.stringify({ orderId: $json.id, total: $json.total });
const t = Math.floor(Date.now() / 1000);
const v1 = crypto.createHmac('sha256', secret).update(`${t}.${body}`).digest('hex');
return [{ json: { body, signature: `t=${t},v1=${v1}` } }];
```

Im anschließenden **HTTP Request**-Knoten:

- Methode `POST`, URL wie oben
- Header `Content-Type: application/json` und `X-Manduo-Signature: {{ $json.signature }}`
- Body-Inhaltstyp **Raw** mit dem Wert `{{ $json.body }}`

Der Body muss byte-genau dem signierten Text entsprechen; lass ihn deshalb nicht von n8n neu serialisieren.

## Entwicklung

```bash
npm install
npm run build   # TypeScript nach dist/, Icons und Codex-Dateien kopieren
npm run lint    # ESLint mit eslint-plugin-n8n-nodes-base
npm run dev     # tsc im Watch-Modus
```

Zum lokalen Testen das Paket bauen und in `~/.n8n/custom` verlinken (`npm link` im Paket, dann `npm link n8n-nodes-manduo` in `~/.n8n/custom`) und n8n neu starten.

## Lizenz

MIT
