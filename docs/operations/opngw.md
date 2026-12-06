# Manduo mit opngw veröffentlichen

> **Stand:** 2026-12-06 · **Manifest:** [opngw.yaml](../../opngw.yaml) · **opngw:** ab v0.1.8
> (`grants: explicit` und `owner: bypass-rls` für PostgreSQL, `kind: oidc` für die Anmeldung,
> Manifest wird bei jedem Deployment aus dem Repository gelesen)

opngw baut Manduo aus diesem Repository (API, Worker und Web als Images), betreibt PostgreSQL 18
mit Backups und stellt die Routen samt Zertifikaten, Anmeldung (OAuth) und signiertem
Identity-Header bereit.

## 1. Voraussetzungen

- opngw-Installation ab v0.1.8 (`install.sh --update` auf dem Server).
- GitHub-App der Installation eingerichtet (Plattform-Konsole → GitHub) und im Mandanten
  verbunden (Konsole → Hosting → GitHub) mit Zugriff auf `benouarets-dev/manduo`.
- DNS: `manduo.app` und `*.manduo.app` zeigen auf den opngw-Server (A/AAAA bzw. CNAME).
- Für `*.manduo.app` (Kundenportale) ein DNS-Anbieter im Mandanten, damit opngw das
  Wildcard-Zertifikat per DNS-01 holen kann; ohne ihn bleiben nur `manduo.app` und
  `api.manduo.app` erreichbar.

## 2. Domain bestätigen

Einmalig in der Konsole unter **Einstellungen → Konto → Domains** `manduo.app` hinzufügen und mit
dem angezeigten TXT-Eintrag bestätigen. Dann gilt auch `id.manduo.app` (Anmeldeseiten) sofort als
bestätigt.

## 3. Anwendung anlegen

Konsole → Hosting → Anwendung importieren → `benouarets-dev/manduo`. Es gibt nichts einzutragen:

- PostgreSQL mit Passwörtern und Verbindungs-URLs (`db-url`, `db-owner-url`), `secret-key` und
  `session-secret` erzeugt opngw.
- Die Ressource `auth` (`kind: oidc`) nimmt das Nutzerverzeichnis **Manduo** oder legt es auf
  `id.manduo.app` an, registriert den OIDC-Client „manduo“ (Redirect
  `https://manduo.app/auth/callback`, Abmelden `https://manduo.app/`, Scope `manduo:api`) und gibt
  Aussteller, Client-ID und Secret an `api`, `worker` und `web` weiter.
- `web` speichert Anmeldeabläufe und Sitzungen über `db-url` (Rolle `manduo_app`, Tabelle
  `web_auth`).
- `manduo_owner` umgeht die Row-Level Security (`owner: bypass-rls`), wie sonst der
  Superuser: Migrationen, `create-tenant`, `link-organization`, `add-owner` und die
  Selbstregistrierung (`signup_tenant`) arbeiten mandantenübergreifend. `manduo_app` bleibt ohne
  `BYPASSRLS` (beim Start geprüft).

Das Manifest liest opngw bei jedem Deployment aus `opngw.yaml` des Branches; Änderungen werden
gepusht, nicht in der Konsole bearbeitet (dort überschreibt sie das nächste Deployment).

Ein anderes Verzeichnis oder einen bestehenden Client wählt man in den Einstellungen der Anwendung
(Abschnitt „Anmeldung (auth)“).

## 4. Bereitstellen

Deployment für `production` starten. Ablauf:

1. Images von `api`, `worker` und `web` werden aus dem Repository gebaut.
2. PostgreSQL startet (`db`), Rollen `manduo_owner` und `manduo_app` werden angelegt; die
   Anwendungsrolle hat außer Verbindung und Schema keine Rechte (`grants: explicit`).
3. Release-Schritt `migrate` läuft als `manduo_owner` und vergibt die Rechte von `manduo_app`.
4. `api`, `worker` und `web` starten; die Routen gehen live, sobald `/readyz` bzw. `/healthz`
   antworten.

Bei jedem Push auf `main` baut und verteilt opngw neu, wenn Auto-Deploy eingeschaltet ist.

## 5. Ersten Mandanten einrichten

Ein Manduo-Mandant gehört zu genau einer Organisation im Nutzerverzeichnis; wer sich anmeldet,
braucht ein Konto in Manduo mit Mitgliedschaft. Für den ersten Mandanten:

1. Konsole → Zugriff → Identität → Benutzerverzeichnisse → **Manduo**:
   - **Personen:** eigenes Konto anlegen bzw. einladen und die Kennung (`sub`) neben dem Namen
     kopieren.
   - **Organisationen:** Organisation anlegen (z. B. „Benouarets Digital“), sich selbst als
     Mitglied hinzufügen und die Kennung (`org_id`) unter dem Namen kopieren.
   - **Anwendungen → manduo:** Organisationen stehen auf **optional**; das setzt
     `organizations: optional` in `opngw.yaml` bei jedem Deployment. Steht dort „nie“, trägt das
     ID-Token kein `org_id`, und die Anmeldung scheitert mit `MANDUO_TENANT is not set`.
   - **Rollen, Gruppen, Profilfelder** legt das Deployment ebenfalls an (`roles`, `groups`,
     `attributes` unter `resources.auth`); in der Konsole sind sie als vom Manifest verwaltet
     gesperrt.
2. Auf dem Server im Container der API (`docker ps --filter name=api`):

   ```sh
   A=$(docker ps -q --filter "name=api" | head -1)
   docker exec $A manduo create-tenant benouarets "Benouarets Digital"
   docker exec $A manduo link-organization benouarets <org_id>
   docker exec $A manduo add-owner benouarets <sub> bjoern@benouarets.digital
   ```

   `create-tenant` reiht zusätzlich einen Abgleich der Organisation ein; ohne Management-API
   (siehe unten) bleibt er liegen, `link-organization` verknüpft stattdessen direkt.
3. `https://manduo.app` öffnen, anmelden und die Organisation wählen. Weitere Personen lädt die
   Inhaberin in Manduo ein.

Scheitert die Anmeldung mit „Anmeldung unterbrochen“, steht der Grund im Log von `web`
(`sign-in callback failed: …`, z. B. `unauthenticated`, wenn das Konto in Manduo fehlt).

## 5a. Testinstallation im Labor (`lab`)

Dieselbe Anwendung läuft auf einer Testinstallation unter `*.manduo.app.lab` als Umgebung `lab`
(`environments.lab` in `opngw.yaml`, opngw ADR-0137, ab opngw 0.2.0): `hosts` verschiebt
`manduo.app`, `api.manduo.app`, `*.manduo.app` und die Anmeldeseiten `id.manduo.app` unter
`manduo.app.lab`; die Adressen in `env` (JWKS, Web-Origin, API-URL, `MANDUO_WEB_URL`) sind dort
ausdrücklich überschrieben. Das Verzeichnis „Manduo“ legt opngw auf `id.manduo.app.lab` an.

```sh
opngw app import https://github.com/benouarets-dev/manduo   # einmalig
opngw link --app manduo
echo - | opngw env add --env lab ms-shared-client-secret   # ebenso die übrigen fünf Zugänge
opngw deploy --env lab --wait
```

Die Zertifikate stellt die PKI der Installation aus; der Runner gibt ihr Wurzelzertifikat an die
Container weiter (`NODE_EXTRA_CA_CERTS`, `SSL_CERT_DIR`), damit `web` die Anmeldung und die API
über HTTPS erreicht.

## 6. Betrieb

- **Backups:** opngw sichert PostgreSQL laufend (WAL alle fünf Minuten, Basis-Backup täglich,
  sieben Tage). Wiederherstellung auf einen Zeitpunkt in den Einstellungen der Anwendung. Die
  eigenen Skripte aus [disaster-recovery.md](disaster-recovery.md) sind dafür nicht nötig.
- **Logs:** Konsole → Anwendung → Logs je Komponente.
- **Ressourcen:** API 1 Kern / 512 MiB, Worker 256 MiB, Web 512 MiB; PostgreSQL ohne Angabe
  1 GiB und 1 Kern (Standard von opngw).

## 7. Noch nicht eingerichtet

- **Organisationen im Nutzerverzeichnis automatisch anlegen:** Die Ressource `mgmt`
  (`kind: management_access`, opngw ADR-0138) liefert Adresse, Mandant und Token der
  Management-API (`${mgmt-url}`, `${mgmt-tenant-id}`, `mgmt-token`), beschränkt auf das
  Nutzerverzeichnis aus `resources.auth`. Beim ersten Deployment wartet opngw auf eine Freigabe:
  `opngw deploy` zeigt Link und Code, in der Konsole (oder mit `opngw grants approve <Code>`)
  freigeben, danach läuft das Deployment weiter. Das Token gehört der Anwendung, nicht einer
  Person, und opngw tauscht es selbst aus.
- **Druck-Gateways per gRPC** (`MANDUO_PRINT_GRPC_LISTEN`): der WebSocket-Weg läuft immer; für
  gRPC fehlt noch eine TCP-Route.
- **Dateien:** Der Bucket `files` (`kind: bucket`) wird beim ersten Deployment angelegt; API und
  Worker bekommen Endpunkt und Schlüssel. Vorhandene Dateien zieht der Worker danach selbst um
  (README, „Dateien im Objektspeicher“). Das GoBD-Rechnungsarchiv bleibt in PostgreSQL.
- **Integrationen:** Microsoft (vier Entra-Apps), Mistral, ClamAV, sevDesk, Geocoder und
  Download-Origin stehen in `opngw.yaml` unter `variables` und `secrets`. Variablen haben einen
  Standard (leer heißt: nicht eingerichtet) und lassen sich in der Konsole je Umgebung ändern.
  Secrets fragt opngw vor dem ersten Deployment ab; für eine Integration, die nicht genutzt wird,
  trägt man `-` ein, Manduo behandelt das wie nicht gesetzt. Metriken (`MANDUO_METRICS_LISTEN`)
  bei Bedarf als Variable ergänzen.
