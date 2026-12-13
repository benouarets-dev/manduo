# Manduo als MCP-Server

Manduo stellt über `/mcp` einen MCP-Server für Clients bereit, die Streamable HTTP
oder einen lokalen stdio-Prozess unterstützen. Der Server verwendet das offizielle
Go-SDK für MCP.

| Umgebung | URL |
| --- | --- |
| `opngw dev` auf dem Standardport | `http://127.0.0.1:8787/mcp` |
| Produktion nach Deployment | `https://api.manduo.app/mcp` |

## Schlüssel erstellen

Öffne **Einstellungen → API & Sicherheit → API-Schlüssel erstellen**. Aktiviere
**MCP-Zugang** und **Lesen** für einen reinen Lesezugang. Aktiviere zusätzlich
**Abrechnung lesen** für Rechnungen und den Abrechnungs-Eingang oder **Schreiben**
für die Schreibwerkzeuge. Jeder Schlüssel gehört zu einem Mandanten. Die
aktuelle Rolle des Schlüsselerstellers begrenzt jeden Aufruf. Ein widerrufener Schlüssel verliert
den Zugriff auch bei einem bereits verbundenen Client.

Der Schlüssel wird einmal angezeigt. Hinterlege ihn anschließend in der
Secret-Verwaltung oder den lokalen Einstellungen deines MCP-Clients.

## Streamable HTTP

Konfiguriere die URL aus der Tabelle und den Header
`Authorization: Bearer <Manduo-API-Schlüssel>`. Optional kannst du mit
`X-Manduo-Tenant: <Mandanten-UUID>` den erwarteten Mandanten fest vorgeben.
Der Schlüssel bestimmt den Mandanten auch ohne diesen Header.

Der HTTP-Transport arbeitet zustandslos. Der Client übernimmt die
Protokollverhandlung und HTTP-Header für MCP. Browser-CORS und OAuth-Anmeldung
sind für diesen Endpunkt nicht eingerichtet.

## stdio

Baue aus dem Verzeichnis `api/` das Manduo-Binary, falls es lokal noch nicht
vorhanden ist.

```sh
go build -o /tmp/manduo ./cmd/manduo
```

Trage den Pfad zum Binary als Prozessbefehl und `mcp` als Argument ein.
Setze `MANDUO_MCP_URL` und `MANDUO_MCP_API_KEY` in der Prozessumgebung.
`MANDUO_MCP_TENANT` ist optional. Der Prozess spricht MCP über stdin/stdout und
benötigt ausschließlich den MCP-Endpunkt und den API-Schlüssel.

```json
{
  "mcpServers": {
    "manduo": {
      "command": "/tmp/manduo",
      "args": ["mcp"],
      "env": {
        "MANDUO_MCP_URL": "http://127.0.0.1:8787/mcp",
        "MANDUO_MCP_API_KEY": "<aus lokaler Secret-Verwaltung>"
      }
    }
  }
}
```

## Verfügbare Funktionen

| Zugang | Tools und Inhalte |
| --- | --- |
| Lesen | Kunden und Ansprechpartner, Anfragen, Projekte und Aufgaben, Angebote und Aufträge, Artikel, Dokument-Metadaten sowie Tickets, Nachrichten und interne Notizen. Dazu die Ressource `manduo://workspace` und der Prompt `service_inbox`. |
| Abrechnung lesen | Zusätzlich Rechnungen und abrechenbare Projektarbeit, die Ressource `manduo://billing/work` und der Prompt `billing_review`. |
| Schreiben | Zusätzlich Tickets mit kundenöffentlicher Erstnachricht, interne Ticketnotizen und interne Projektaufgaben anlegen. |

Listen liefern strukturierte Daten mit bis zu 50 Datensätzen pro Aufruf. Die
Toolbeschreibung gibt die jeweils verfügbare Seitennavigation an. Verwende für
Schreibaufrufe eine neue `operationId` im UUID-Format. Bei einer Wiederholung
desselben Aufrufs bleiben Argumente und `operationId` gleich. Die API erkennt
die Wiederholung und legt den Eintrag nur einmal an. Vor einem kundenöffentlichen
Ticket überprüft der Anwender Empfänger und Nachricht im Client.

Der Toolkatalog umfasst weder Zahlungen und Löschungen noch den Zugriff auf
beliebige API-Pfade oder Datei-Downloads.
