# Manduo als MCP-Server

Manduo stellt über `/mcp` einen MCP-Server für Clients bereit, die Streamable HTTP
oder einen lokalen stdio-Prozess unterstützen. Der Server verwendet das offizielle
Go-SDK für MCP.

| Umgebung | URL |
| --- | --- |
| `opngw dev` auf dem Standardport | `http://127.0.0.1:8787/mcp` |
| Produktion nach Deployment | `https://api.manduo.app/mcp` |

## Mit ChatGPT oder Claude verbinden

Verwende nach dem Deployment die HTTPS-URL `https://api.manduo.app/mcp`.
Wähle im Konnektor **OAuth** mit **automatischer Client-Registrierung (DCR)**.
ChatGPT und Claude registrieren ihren Client selbst. Manduo öffnet anschließend
die eigene Anmelde- und Freigabeseite. Kontrolliere dort den angezeigten
Mandanten und die angefragten Rechte, bevor du die Verbindung freigibst.

Die Konnektoren verwenden die bestehende Manduo-Anmeldung. Der OAuth-Server
bindet die Freigabe an Mandant, Nutzer, Client und MCP-Ressource. Er verwendet
Authorization Code mit PKCE (S256), kurzlebige Zugriffstokens und rotierende
Refresh-Tokens. Manduo prüft die aktuelle Mitgliedschaft und Rolle beim
Tokenwechsel und bei Werkzeugaufrufen. Unter **Einstellungen → Allgemein →
Verbundene MCP-Konnektoren** lässt sich eine Verbindung trennen.

Die Produktions-Allowlist umfasst den stabilen und den verbindungsspezifischen
ChatGPT-Callback sowie den Claude-Callback
`https://claude.ai/api/mcp/auth_callback`. Die Registrierung erfolgt per DCR.
Wähle in Claude **Automatic registration (DCR)**. Wähle bei der
ChatGPT-Konfiguration **Dynamic client registration**, falls ein Modus
abgefragt wird.

- [OAuth-Vorgaben für ChatGPT](https://developers.openai.com/plugins/build/auth)
- [Eigene Konnektoren mit Claude verbinden](https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp)
- [Autorisierung in der MCP-Spezifikation](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization)

### Betrieb

`opngw.yaml` enthält die Routen und die kanonischen HTTPS-Ursprünge
`MANDUO_MCP_ORIGIN` für die API und `MANDUO_MCP_CONSENT_ORIGIN` für das Web.
Führe vor dem Start der neuen API die Datenbankmigration aus. Die Manduo-API
veröffentlicht die Resource-Metadaten unter
`/.well-known/oauth-protected-resource/mcp` und die
Authorization-Server-Metadaten unter `/.well-known/oauth-authorization-server`.
Der Resource-URL-Wert ist immer der exakte MCP-Endpunkt.

`opngw dev` nutzt den jeweiligen Loopback-Port. Lokale OAuth-Clients können
mit einem Loopback-Callback testen. Für ChatGPT und Claude ist der öffentlich
erreichbare HTTPS-Endpunkt vorgesehen.

## API-Schlüssel für eigene Clients

Öffne **Einstellungen → API & Sicherheit → API-Schlüssel erstellen**. Aktiviere
**MCP-Zugang** und **Lesen** für einen reinen Lesezugang. Aktiviere zusätzlich
**Abrechnung lesen** für Rechnungen und den Abrechnungs-Eingang oder **Schreiben**
für die Schreibwerkzeuge. Der Schlüssel wird beim Erstellen einmal angezeigt.

Verwende die MCP-URL aus der Tabelle und den Header
`Authorization: Bearer <Manduo-API-Schlüssel>`. Optional kannst du mit
`X-Manduo-Tenant: <Mandanten-UUID>` den erwarteten Mandanten fest vorgeben.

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
