# Manduo

**Das Kundenportal für Dienstleister und Handwerk: von der Anfrage bis zur bezahlten Rechnung.**

> ⚠️ **Status: frühe Entwicklung.** Umgesetzt sind das Fundament und die ersten Teile von
> Kundenverwaltung, Kundenportal Angebote mit Freigaben
> und Aufträgen sowie der Abgleich mit sevDesk und Projekte mit Zeiterfassung. Es gibt noch **keine Anmeldung**, die Anwendung läuft nur lokal. Der Plan steht in [PLAN.md](PLAN.md), der
> Fortschritt in [ROADMAP.md](ROADMAP.md).

## Was ist Manduo?

Manduo ist eine mandantenfähige SaaS-Anwendung. Unternehmen stellen ihren Kunden damit ein eigenes
Portal bereit, unter einer Manduo-Subdomain oder einer eigenen Domain.

| Adresse | Zweck |
|---|---|
| `manduo.app` | Verwaltung für SaaS-Kunden (Mandanten) |
| `benouarets.manduo.app` | Portal des Mandanten für seine Kunden |
| `portal.firma.de` | Dasselbe Portal unter eigener Domain |
| `api.manduo.app` (vorgeschlagen) | Öffentliche API über opngw |

**Beispiel:** Benouarets DigITal ist Mandant, HMA Bau ist dort Kunde. Herr Muster (HMA) lädt seinen
Mitarbeiter Herrn Otto ins Portal ein. Herr Otto fragt ein Angebot an. Ab 250 € muss Herr Muster es
freigeben. Danach wird es angenommen, berechnet und online bezahlt. HMA Bau kann zugleich selbst
Mandant mit eigenem Portal sein.

## Funktionen (geplant)

### Vertrieb und Abrechnung
- Anfragen, Angebote, Aufträge und Rechnungen
- Freigaben mit Betragsgrenzen, Vertretung und Vier-Augen-Prinzip
- E-Rechnung (XRechnung, ZUGFeRD), deutsches Umsatzsteuerrecht, revisionssicheres Archiv
- Abrechnung **in Manduo oder in sevDesk**, nie in beiden gleichzeitig
- Online-Zahlung über Stripe oder Mollie

### Zusammenarbeit
- Kundenstamm für Organisationen und Privatkunden
- Mitarbeiterverwaltung durch den Kunden selbst
- Dokumente und gemeinsame Dateien
- Elektronische Unterschrift
- Nachrichten, Tickets und Echtzeit-Chat
- Aufgaben, Meilensteine und Abnahmen

### Managed Services
- **E-Mail (Stalwart):** Domains, Postfächer und Pakete mit verknüpften Artikeln, Kundenportal
- **Druckservice** *(geplant, M20)*: Endkunden geben im Portal Briefe auf. Ein Druck-Gateway beim
  Mandanten verbindet sich ausgehend per gRPC/WebSocket mit Manduo und druckt auf einem
  Netzwerkdrucker. Manduo stellt aus Druck, Papier, Umschlag und Porto (Deutsche Post, nach Gewicht)
  selbst das Paket zusammen und bucht es als eine Position vom Guthaben ab, z. B. „Druckservice (S)“.
  Das Guthaben (Pay-as-you-go) kaufen Kunden auf dem Marktplatz.
  Das Gateway ist ein eigenes Projekt. Details in [PLAN.md §12a](PLAN.md#12a-managed-service-druckservice-v).

### Plattform
- Subdomains, eigene Domains und White-Label
- Login, RBAC sowie SAML/OpenID Connect für SaaS-Kunden über [opngw](../opngw)
- API und Webhooks für n8n, andere Automatisierungen und eigene Lösungen
- Integrationen: sevDesk, clockin, Twenty CRM und weitere
- Audit-Log, DSGVO-Export und Löschkonzept

## Grundregeln

1. **Ein führendes System:** Ist sevDesk aktiv, sind die entsprechenden Funktionen in Manduo
   serverseitig gesperrt, auch für die API.
2. **Organisation oder Privatkunde:** Kunden mit Organisation sind standardmäßig B2B, Kunden ohne
   Organisation sind Privatkunden.
3. **Zwei Rollenwelten:** Mitarbeiter des Mandanten und Mitarbeiter des Endkunden haben getrennte Rollen.
4. **Mandantentrennung** wird in Anwendung und Datenbank erzwungen.

## Architektur (Vorschlag)

```mermaid
flowchart LR
    u["Browser"] --> g["opngw"]
    n["n8n / API-Clients"] --> g
    g --> w["Web: Verwaltung und Portale"]
    g --> a["Manduo API (Go)"]
    w -->|"API-Aufrufe"| g
    a --> db[("PostgreSQL")]
    a --> s3[("S3-Speicher")]
    a --> q["Worker"]
    q --> x["sevDesk, Stripe, Mollie, ..."]
```

Stack: Portal primär mit **Next.js** und **shadcn/ui**, API primär in **Go**, Authentifizierung über
**opngw** (festgelegt). Noch zu bestätigen: TypeScript im Frontend, PostgreSQL, S3, Docker.

## Dokumentation

- [HANDOFF.md](HANDOFF.md): aktueller Arbeitsstand, lokale Umgebung, Prüfungen und offene Punkte für die Übergabe
- [PLAN.md](PLAN.md): Umfang, Fachregeln, Datenmodell, Architektur, Risiken und offene Entscheidungen
- [ROADMAP.md](ROADMAP.md): Meilensteine und Fortschritt

## Entwicklung

Voraussetzungen: Go, Node.js mit pnpm und Docker.

```bash
scripts/dev.sh      # Standalone ohne opngw für Entwicklung und Tests
scripts/check.sh    # alle Prüfungen und Tests
scripts/clean.sh    # bereinigt Build-Caches, alte Hilfs-Binaries und verwaiste Test-DBs (--all leert auch Go-Cache)
```

| Verzeichnis | Inhalt |
|---|---|
| `api/` | Go-API, Migrationen, `openapi.yaml` |
| `web/` | Next.js-Frontend |

Nach Änderungen an `api/openapi.yaml` in `web/` `pnpm generate` ausführen. Für die Bereitstellung
gilt der Standardbuild `go build ./cmd/manduo` aus `api/` mit `MANDUO_AUTH=opngw`. Der
Web-Produktionsbuild bietet den OIDC-Einladungsdialog.

Die API benötigt für den Postfach-Self-Service dieselbe `OIDC_CLIENT_ID` wie das
Web. Sie prüft bei Postfachaktionen das OIDC-ID-Token zusätzlich zur signierten
Gateway-Identität. Der Stalwart-Zugang braucht JMAP-Rechte für die gezielte
Verwaltung von App-Passwörtern und Konto-Speicherkontingenten.

### Lokale Entwicklung mit `opngw dev`

In diesem Verzeichnis starten:

```bash
opngw dev
opngw dev --port 8788   # in einem zweiten Terminal für eine unabhängige Instanz
```

Die CLI lädt `opngw.dev.yaml`, startet API, Worker und Next.js als lokale Prozesse und
leitet die Anfragen über den Gateway-Port weiter. Die Verwaltung ist unter
`http://localhost:8787`, das Beispielportal unter `http://benouarets.localhost:8787` erreichbar.
Die Entwicklungsidentität und die Beispieldaten entsprechen dem Standalone-Modus.

Vorausgesetzt sind Go, Node.js mit pnpm, eine gebaute Strata-CLI und native PostgreSQL-18-Programme.
Die CLI wird unter `../opngw-platform/opngw-strata/dist` gesucht. Mit `MANDUO_STRATA_DIST`
lässt sich das Verzeichnis angeben. Auf macOS erkennt
das Startskript Homebrews `postgresql@18`. Alternativ kann `MANDUO_PG_BIN` auf dessen
`bin`-Verzeichnis zeigen. Jede Instanz startet ihre eigene Datenbank über einen privaten
Unix-Socket und speichert sie im Zustandsverzeichnis für ihren Port. `Ctrl+C` stoppt die
Prozesse. Der lokale Gateway samt Entwicklungsidentität ist für Loopback gedacht.

`strata.config.tsx` und `strata.dev.config.tsx` beschreiben aktuell die Web-Sitzungen. Der
Web-Prozess wendet bei `opngw dev` die SQLite-Migration an und kann die Sitzungen in der
SQLite-Datei seiner Instanz speichern. Der Entwicklungslogin nutzt die Testidentität.
Goose verwaltet weiterhin PostgreSQL einschließlich der bestehenden Tabelle `web_auth`.
Die Strata-Migration unter `db/strata/postgres` ist ein Schemaentwurf für die spätere Übernahme.

### Standalone ohne opngw

`scripts/dev.sh` startet PostgreSQL, führt Migrationen aus, lädt die Beispieldaten aus
`api/dev/seed.sql` und startet API, Worker und Web. Das Web spricht direkt mit der lokalen API.
Die Verwaltung ist unter `http://localhost:<Port>` erreichbar, das Beispielportal unter
`http://benouarets.localhost:<Port>`. Das Skript meldet den gewählten Web-Port ab 3000.

Die Verwaltung verwendet die Testidentität `benouarets-admin`. Identität und Mandant lassen
sich in `web/.env.local` über `MANDUO_DEV_SUBJECT` und `MANDUO_DEV_TENANT` ändern.
Für direkte API-Tests gilt beispielsweise:

```bash
curl -fsS http://127.0.0.1:8089/v1/me \
  -H 'X-Dev-Subject: benouarets-admin' \
  -H 'X-Manduo-Tenant: 00000000-0000-7000-8000-000000000001'
```

Dieser Modus ist ausschließlich für lokale Entwicklung und Tests vorgesehen. Die
Entwicklungsidentität setzt den Build-Tag `manduodev`, `MANDUO_ENV=development` und einen
Loopback-Listener der API voraus. OIDC-Anmeldung und Organisationssync stehen im
opngw-Entwicklungsstack zur Verfügung.

Bei Bedarf lässt sich der API-Port über `MANDUO_DEV_API_PORT` ändern. Für eine separate
Testdatenbank können `COMPOSE_PROJECT_NAME` und `MANDUO_DEV_POSTGRES_PORT` gemeinsam
gesetzt werden. Strg+C beendet Web, API und Worker. PostgreSQL läuft für den nächsten Start weiter.

### Lokaler Login mit opngw

Vorausgesetzt sind das lokale opngw-Verzeichnis „Manduo Dev“, Mailpit und der laufende Gateway aus
dem [opngw-Handoff](../opngw/docs/guides/manduo-handoff.md). Der Webserver lädt OIDC-Client und
Sitzungsschlüssel aus `~/.config/opngw/manduo-dev.env` sowie die Gateway-Konfiguration aus
`~/.config/opngw/manduo-gateway/manduo-gateway.env`. Beide Dateien gehören außerhalb des Repositories.

```bash
scripts/dev-opngw.sh
```

Die Verwaltung ist unter `http://localhost:3009` erreichbar, das Beispielportal unter
`http://benouarets.localhost:3009`. Der registrierte Callback ist `http://localhost:3009/auth/callback`.
Der Gateway prüft den Scope `manduo:api` für `/v1`. Zwei eng begrenzte Routen sind ohne OAuth
erreichbar. `GET /v1/portals/{slug}` liefert öffentliche Portalmetadaten. `POST /v1/downloads/redeem`
nimmt einen versiegelten Downloadnachweis entgegen und prüft die aktuelle Freigabe. Der Healthcheck
auf Port 8089 erwartet HTTP 204 von `/healthz`. Das Startskript startet zusätzlich den sevDesk-Worker
mit derselben Manduo-Datenbank und demselben Schlüssel wie die API. Mit verbundener Integration
übernimmt der Worker Artikel und Produkte beim ersten und bei jedem weiteren Abgleich.

Für die erste Anmeldung in der Verwaltung wird das verifizierte OIDC-Subject dem vorhandenen
Entwicklungsnutzer zugeordnet. Benötigt werden der exakte `OIDC_ISSUER` aus der Discovery und die
`MANDUO_OWNER_DATABASE_URL` der lokalen Manduo-Datenbank.

```bash
MANDUO_ENV=development bin/manduo link-dev-identity benouarets-admin '<verifiziertes OIDC-Subject>'
```

Sitzungen liegen verschlüsselt in PostgreSQL. In produktiven Reverse Proxys müssen die Hosts
explizit auf Manduo zeigen. Query-Strings der `/auth/*`-Routen dürfen dort nicht in Zugriffslogs landen.
Beim lokalen Test des Produktionsbuilds `next start` mit Standard-Listener starten. Ein explizites
`--hostname 127.0.0.1` kann in Next.js die interne Umschreibung der Portal-URLs unterbrechen.

#### Mandanten an opngw-Organisationen binden

Manduo kann Mandanten automatisch als **Organization** im opngw-Nutzerverzeichnis anlegen und
aktualisieren. Dazu werden dem Worker und den CLI-Befehlen die Management-API-Daten (Token mit
`people:read` und `people:manage`) mitgegeben:

- `MANDUO_OPNGW_CONTROL_URL` (z. B. `https://localhost:8080` lokal oder die produktive opngw-Konsole)
- `MANDUO_OPNGW_CONTROL_CA_FILE` (optional: eigene CA für die Control-API; Fallback auf `MANDUO_OPNGW_CA_FILE`)
- `MANDUO_OPNGW_TENANT_ID` (UUID des opngw-Mandanten)
- `MANDUO_OPNGW_REALM_ID` (UUID des Nutzerverzeichnisses, z. B. „Manduo Dev“)
- `MANDUO_OPNGW_MANAGEMENT_TOKEN` (`opngw_pat_…`)
- `OIDC_ISSUER` (exakter Aussteller des Nutzerverzeichnisses)

Sobald diese Variablen gesetzt sind, prüft `bin/manduo worker` beim Start und danach minütlich
automatisch auf alle Mandanten ohne `opngw_organization_id` und legt sie über `outbox_jobs` als
Organization in opngw an. Dabei synchronisiert Manduo außerdem die verifizierten Mitglieder
(Mitarbeiter und aktive Portalkontakte), Organisationsrollen (`owner`, `admin`, `accounting`,
`sales`, `support`, `readonly`, `portal-admin`, `portal-employee`, `portal-accounting`,
`portal-readonly`, `portal-approver`), Gruppen (`manduo-staff`, `manduo-portal`, `manduo-approver`,
Rollen-Gruppen; keine Gruppe je Mandant, der Mandant ist die Organisation) und Profilfelder (`manduo-user-id`, `manduo-tenant-slug`,
`manduo-kind`, `manduo-role`, `manduo-customer-id`, `manduo-customer-name`, `manduo-approver`).
Die Definitionen der Rollen, Gruppen und Profilfelder stehen unter `resources.auth` in
`opngw.yaml`; opngw legt sie beim Deployment an. Manduos Token (`people:manage`) setzt nur
Mitgliedschaften, Rollenzuweisungen, Gruppenmitgliedschaften und Profilwerte. Fehlen einzelne
Definitionen (etwa außerhalb von opngw), läuft der Mitglieder-Sync dennoch durch und protokolliert die
fehlenden Einträge. Neue Mandanten lassen sich zusätzlich direkt anlegen, und ein Abgleich bestehender
Organisationen kann jederzeit angestoßen werden (auch über `POST /v1/tenant/opngw-organization/sync`):

```sh
bin/manduo create-tenant hma-bau "HMA Bau"
bin/manduo sync-organizations        # alle noch unverknüpften Mandanten anlegen & verknüpfen
bin/manduo sync-organizations --all  # inklusive Namensabgleich bestehender Organisationen
```

Bei vorübergehender Nichterreichbarkeit von opngw bleiben die Aufträge in `outbox_jobs` und werden
vom Worker (`bin/manduo worker`) mit Backoff wiederholt. Bereits vorhandene Organisationen gleichen
Namens im Verzeichnis werden idempotent übernommen (HTTP `409` → Namenssuche).

Für manuelle Zuordnungen bleibt zusätzlich der direkte Befehl verfügbar:

```sh
bin/manduo link-organization benouarets '<opngw-organizations-uuid>'
```

Bei mehreren Organisationen können Mitarbeiter in opngw auswählen. Manduo bestimmt den aktiven
Mandanten aus der signierten Organisation und prüft weiterhin Manduo-Mitgliedschaft und Rolle.
Eine dedizierte Verwaltung kann mit `MANDUO_TENANT_SLUG` auf einen Mandanten festgelegt werden.
In diesem Fall müssen Slug und `MANDUO_TENANT` denselben Mandanten bezeichnen.
`MANDUO_TENANT` dient ohne Organisationskontext als Einstieg für einen ungebundenen Mandanten.

Bei einem gebundenen Portal nehmen eingeladene Personen zuerst die Einladung zur opngw-Organisation
an. Anschließend verknüpft der Manduo-Einladungslink ihre Identität mit dem vorgesehenen Kundenkontakt.
Der Organisationskontext bleibt über Token-Erneuerung und Portalübergabe erhalten.

### Download-Domain

Die Entwicklungs-Skripte setzen `MANDUO_DOWNLOAD_ORIGIN` standardmäßig auf
`http://cdn.localhost:<Web-Port>`. Dokumente, Brand-Kit-Vorschauen und das Brand-Kit-ZIP nutzen
einen 60 Sekunden gültigen Link auf diesem Host. Einzeldateilinks sind an die ausgewählte
Dokumentfassung gebunden. Beim Abruf prüft die API die aktuelle Berechtigung erneut.

Für den dedizierten Entwicklungs-Gateway in dessen `gateway.toml` diese Route zusätzlich zur
geschützten `/v1`-Route einrichten. Bei einer Neugenerierung der Gateway-Konfiguration muss sie
erhalten bleiben.

```toml
[[route]]
host = "localhost"
prefix = "/v1/downloads/redeem"
pool = "manduo-api"
strip_prefix = false
access = { public = true }
max_body_bytes = 8192
```

Im Betrieb muss `MANDUO_DOWNLOAD_ORIGIN` auf eine separate HTTPS-Domain mit eigener
registrierbarer Domain zeigen. Nur den Dateipfad `/datei/*` an den Webserver weiterleiten und seine
URL-Pfade aus Zugriffslogs ausschließen. Manduo-Sitzungscookies bleiben auf Verwaltung und Portal.

Das Frontend wurde mit `pnpm dlx shadcn@latest init` und `pnpm dlx shadcn@latest add --all` angelegt.

### API und n8n

Die [OpenAPI-Beschreibung](api/openapi.yaml) dokumentiert die API. Die [n8n-Anleitung](docs/n8n/README.md)
enthält importierbare Workflows für die Abfrage von Anfragen und bezahlten Rechnungen sowie den
Empfang signierter Fachereignisse.

### Druck-Gateway

Der Vertrag für das Druck-Gateway liegt in `proto/manduo/printgateway/v1/gateway.proto`. Die Gateways
verbinden sich per WebSocket (`/v1/print-gateway/ws`, immer aktiv) oder per gRPC, wenn
`MANDUO_PRINT_GRPC_LISTEN` gesetzt ist (z. B. `:9443`, TLS über den vorgelagerten Proxy). Nach einer
Änderung am Vertrag den Go-Code neu erzeugen:

```sh
cd api
protoc --proto_path=../proto --go_out=. --go_opt=module=github.com/benouarets-dev/manduo/api \
  --go-grpc_out=. --go-grpc_opt=module=github.com/benouarets-dev/manduo/api \
  ../proto/manduo/printgateway/v1/gateway.proto
```

### Integrationen im internen Netz

Server-Adressen, die ein Mandant selbst einträgt (DocuSeal, Stalwart), erreicht die API nur, wenn sie
öffentlich sind. Private, Loopback-, Link-Local- und Metadaten-Adressen sind gesperrt, auch nach
DNS-Auflösung und Weiterleitungen (Schutz vor SSRF, `internal/netguard`). Läuft zum Beispiel ein
eigener Stalwart im internen Netz, den Hostnamen ausdrücklich freigeben:

```sh
MANDUO_PRIVATE_INTEGRATION_HOSTS=stalwart.internal,docuseal.internal
```

Mit `MANDUO_ENV=development` (lokale Entwicklung) ist die Sperre aus.

### Ort beim Signieren

Ortsfelder schlagen beim Signieren den Ortsnamen vor, wenn die Person ihren Standort freigibt. Das
Web-Frontend fragt dafür serverseitig die Koordinaten (auf etwa 10 m gerundet) bei Nominatim
(OpenStreetMap) ab und übernimmt nur den Ortsnamen. Eigener Dienst mit derselben Schnittstelle:

```sh
MANDUO_GEOCODER_URL=https://geocoder.example/reverse
```

Leer gesetzt (`MANDUO_GEOCODER_URL=`) ist der Vorschlag aus; der Ort wird dann nur eingetippt.

### Betrieb

Die [Monitoring-Anleitung](docs/operations/monitoring.md) beschreibt Healthchecks, private
Prometheus-Endpunkte und die Eingrenzung lokaler Störungen. Die
[Restore-Anleitung](docs/operations/restore-local.md) beschreibt die PostgreSQL-Wiederherstellung
mit Prüfung der Dateiversionen.

### Testmodus

Der Schalter „Testmodus“ im Kontomenü wechselt die Verwaltung in einen parallelen
Testbereich. Das ist ein Schatten-Mandant (`tenants.sandbox_of`), den dieselbe Row-Level Security
von den echten Daten trennt. Er wird beim ersten Wechsel angelegt und übernimmt Branding,
Rechnungspräfix und Mitglieder samt Rollen. Das Web-Frontend merkt sich die Wahl im Cookie
`manduo_sandbox` und sendet `X-Manduo-Sandbox: 1` an die API. API-Schlüssel und das Kundenportal
arbeiten immer mit den echten Daten.

Im Testbereich sind Änderungen gesperrt, die nach außen wirken (`sandbox_unavailable`): Abo,
Mailserver, Domains, Integrationen, Zahlungsanbieter, Einladungen, Mitglieder, Rollen, SSO und
Druck-Gateways. Inhaber und Admins können ihn über „Testdaten leeren“
(`POST /v1/sandbox/reset`) vollständig leeren. Dabei bleiben nur die Mitgliedschaften erhalten.

### Mandanten umziehen (Export und Import)

Ein Mandant lässt sich vollständig in eine andere Manduo-Instanz übertragen, samt Testbereich.
Das Archiv enthält alle Daten: Kunden, Rechnungen, archivierte Belege, Dokumente und Dateien,
Audit-Kette, Einstellungen sowie die beteiligten Nutzer und Anmeldungen.

```sh
# Quelle
MANDUO_OWNER_DATABASE_URL=… manduo export-tenant <slug> mandant.tar.gz
# Ziel: zuerst migrieren, dann einspielen
MANDUO_OWNER_DATABASE_URL=… manduo migrate
MANDUO_OWNER_DATABASE_URL=… manduo import-tenant mandant.tar.gz
```

Ohne Kommandozeile geht das unter **Einstellungen → Deine Daten** (nur Inhaber): „Umzugsarchiv
herunterladen“ in der Quelle, „Aus Umzugsarchiv übernehmen“ in einem neuen Mandanten. Übertragen
wird alles außer den Nutzern; das Ziel muss noch frei von Geschäftsdaten sein und wird samt
Testbereich ersetzt. Slug, opngw-Organisation, Nutzer und Mitglieder des Ziels bleiben; wer dort
angemeldet ist, wird Inhaber. Verweise auf Nutzer des Archivs gehen an das Mitglied mit derselben
E-Mail-Adresse, sonst bleiben sie leer oder gehen, wo eine Person Pflicht ist, an den Inhaber. Das
Audit-Protokoll wird dafür neu verkettet. Beides braucht `MANDUO_OWNER_DATABASE_URL` auch im
API-Prozess.

Das Archiv ist ein tar.gz mit `manifest.json` (Schema-Version, Zeilenzahlen, SHA-256 je Datei) und
je Tabelle einer CSV-Datei im Format von PostgreSQL COPY. Der Import läuft in einer einzigen
Transaktion. Er bricht ab, wenn eine Prüfsumme nicht stimmt, wenn die Zielinstanz ein älteres
Schema hat oder wenn es den Mandanten dort schon gibt. Trigger bleiben beim Einspielen aus, damit
Audit-Hashes, Nummern und Zeitstempel exakt erhalten bleiben. Bereits vorhandene Nutzer werden
nicht überschrieben.

Gespeicherte Zugangsdaten von Integrationen sind mit `MANDUO_SECRET_KEY` verschlüsselt. Mit
demselben Schlüssel in der Zielinstanz funktionieren sie sofort, sonst müssen die Integrationen neu
verbunden werden. Das Archiv enthält personenbezogene Daten und Belege: Es ist vertraulich zu
behandeln und nach dem Umzug zu löschen.

### Dateien im Objektspeicher (S3)

Mit einem Bucket (`files: { kind: bucket }` in `opngw.yaml`, oder jedes S3 mit Path-Style) legt
Manduo Ausgaben-Belege, Dokumente, Geschäftsbriefe, Lieferscheine, Mahnungen und Druckdateien dort
ab. API und Worker lesen dafür `S3_BUCKET`, `S3_ENDPOINT`, `AWS_REGION` (Standard `auto`),
`AWS_ACCESS_KEY_ID` und `AWS_SECRET_ACCESS_KEY`; ohne `S3_BUCKET` bleibt alles in PostgreSQL.

Das GoBD-Archiv der Rechnungen (`invoice_documents`) bleibt immer in PostgreSQL: Dort schützen
Trigger es vor Änderungen, und die Datenbank-Backups erfassen es. Der opngw-Objektspeicher hat
noch keine Versionierung, kein Object Lock und keine Replikation.

- Jede Datei ist ein eigenes Objekt `<Mandant>/<Art>/<UUID>.<SHA-256>`; beim Lesen prüft Manduo die
  Prüfsumme. Neben jeder Inhaltsspalte steht die Schlüsselspalte, genau eine ist gefüllt.
- Antwortet der Bucket beim Speichern nicht, landet die Datei in PostgreSQL. Der Worker zieht
  solche und alle schon vorhandenen Inhalte alle fünf Minuten in den Bucket um.
- Einmal am Tag löscht der Worker Objekte, auf die seit mehr als 24 Stunden keine Zeile mehr zeigt
  (gelöschte Belege, geleerter Testbereich, ersetzter Mandant, abgelaufene Druckdateien).
- Das Umzugsarchiv enthält die Dateien aus dem Bucket (`blobs/…`). Beim Einspielen landen sie im
  Bucket des Ziels oder, ohne Bucket, wieder in PostgreSQL. `export-tenant` und `import-tenant`
  brauchen dafür dieselben Variablen.

### Rechnungsbelege neu erzeugen

Nach einer Korrektur der Rechnungsdarstellung erzeugt dieser Befehl PDF und XRechnung einer
ausgestellten Rechnung neu:

```sh
MANDUO_OWNER_DATABASE_URL=… manduo reissue-invoice <slug> RE-2026-0010
```

Die bisherigen Fassungen bleiben im Belegarchiv, ausgeliefert wird die neueste. Der Vorgang wird im
Audit-Log festgehalten.

### Outlook (Kalender und E-Mail)

Manduo nutzt vier mandantenfähige Apps in Entra ID mit delegierten Berechtigungen, je eine für
das Dienstkonto mit Zugriff auf Shared Mailboxes und für die persönlichen Konten, getrennt nach
Kalender und E-Mail. Alle vier haben dieselbe Umleitungs-URI
`<APP_ORIGIN>/integrations/outlook/callback` (lokal `http://localhost:3003/integrations/outlook/callback`).

| Variablen (`…_CLIENT_ID`/`…_CLIENT_SECRET`) | Berechtigungen |
|---|---|
| `MANDUO_MS_SHARED_` | `Calendars.ReadWrite.Shared`, `User.ReadBasic.All` |
| `MANDUO_MS_PERSONAL_` | `Calendars.ReadWrite` |
| `MANDUO_MS_MAIL_SHARED_` | `Mail.Send.Shared`, `Mail.Read.Shared`, `User.ReadBasic.All` |
| `MANDUO_MS_MAIL_PERSONAL_` | `Mail.Send` |

Alle brauchen außerdem `offline_access`, `openid`, `profile` und `User.Read`. Unter Integrationen → E-Mail weist ein Admin jedem Bereich
(Rechnungswesen, Vertrieb, Support, Dokumente & Signaturen, Termine) eine Shared Mailbox als
Absender zu; ohne eigenes Postfach gilt „Allgemein“. Das Dienstkonto braucht in Exchange für jedes
dieser Postfächer „Senden als“ oder „Senden im Auftrag von“.

### Dokumente absenden

Rechnungen (auch Gutschriften, Storno-, Abschlags- und Schlussrechnungen), Angebote und
Geschäftsbriefe haben „Absenden“ mit drei Wegen: **Per E-Mail** über Outlook (Postfach des
Bereichs Rechnungswesen bzw. Vertrieb oder das eigene, PDF im Anhang), **per Post** über das
Druck-Gateway (Auftrag „Eigene Post“, kostenlos und im Kundenportal unsichtbar) und **manuell**
(PDF herunterladen). Ein Entwurf wird dabei zuerst ausgestellt bzw. abgesendet. Jeder Versand
steht in `document_deliveries` und im Audit-Log.

### E-Mail-Signaturen, Protokoll und Tickets

Jedes Absender-Postfach eines Bereichs und jedes persönliche Postfach hat eine HTML-Signatur
(visueller Editor oder HTML, serverseitig bereinigt), die unter jeder ausgehenden E-Mail steht.
Platzhalter `{{name}}`, `{{email}}`, `{{telefon}}`, `{{position}}` und `{{firma}}` füllt Manduo mit
dem Profil der Person, die sendet; das Profil bearbeitet jeder im Kontomenü.

Manduo versendet als MIME mit eigener Message-ID und protokolliert jede E-Mail in `mail_messages`,
auch fehlgeschlagene (Seite „E-Mail-Protokoll“). Mit „Eingang mitlesen“ liest der Worker den
Posteingang eines Bereichs-Postfachs per Graph-Delta mit, im je Postfach einstellbaren Intervall
(1 Minute bis 24 Stunden, Standard 5 Minuten); dafür braucht das
Dienstkonto `Mail.Read.Shared` (erneut verbinden) und in Exchange Lesezugriff auf das Postfach.
E-Mails landen automatisch beim Ticket, wenn `In-Reply-To`/`References` auf eine zugeordnete E-Mail
verweisen, die Unterhaltung (Conversation-ID) schon einem Ticket gehört oder der Betreff die
Ticketnummer enthält; solche Antworten werden zugleich Kundennachrichten im Ticket und öffnen es
wieder. Liest das Postfach des Bereichs Support mit, wird jede übrige neue E-Mail ein Ticket des
Kunden, den Manduo über die Absenderadresse findet (Ansprechpartner, Kunden-E-Mail oder eindeutig
dieselbe Firmen-Domain, keine Freemailer). Abwesenheitsnotizen, Rückläufer und Massenmails sowie
E-Mails unbekannter Absender bleiben im Protokoll und lassen sich dort oder im Ticket nachträglich
zuordnen.
