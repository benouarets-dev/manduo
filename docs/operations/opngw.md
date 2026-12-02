# Manduo mit opngw veröffentlichen

> **Stand:** 2026-12-02 · **Manifest:** [opngw.yaml](../../opngw.yaml) · **opngw:** ab v0.1.3
> (`grants: explicit` für PostgreSQL, `kind: oidc` für die Anmeldung)

opngw baut Manduo aus diesem Repository (API, Worker und Web als Images), betreibt PostgreSQL 18
mit Backups und stellt die Routen samt Zertifikaten, Anmeldung (OAuth) und signiertem
Identity-Header bereit.

## 1. Voraussetzungen

- opngw-Installation ab v0.1.3 (`install.sh --update` auf dem Server).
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

Danach: `https://manduo.app` öffnen, anmelden, ersten Mandanten anlegen. Bei jedem Push auf
`main` baut und verteilt opngw neu, wenn Auto-Deploy eingeschaltet ist.

## 5. Betrieb

- **Backups:** opngw sichert PostgreSQL laufend (WAL alle fünf Minuten, Basis-Backup täglich,
  sieben Tage). Wiederherstellung auf einen Zeitpunkt in den Einstellungen der Anwendung. Die
  eigenen Skripte aus [disaster-recovery.md](disaster-recovery.md) sind dafür nicht nötig.
- **Logs:** Konsole → Anwendung → Logs je Komponente.
- **Ressourcen:** API 1 Kern / 512 MiB, Worker 256 MiB, Web 512 MiB; PostgreSQL ohne Angabe
  1 GiB und 1 Kern (Standard von opngw).

## 6. Noch nicht eingerichtet

- **Organisationen im Nutzerverzeichnis automatisch anlegen** (`MANDUO_OPNGW_CONTROL_URL`,
  `…_TENANT_ID`, `…_REALM_ID`, `…_MANAGEMENT_TOKEN`): braucht die Management-API von opngw unter
  einer öffentlichen Adresse, die die Installation noch nicht anbietet. Bis dahin legt man
  Organisationen in der Konsole an.
- **Druck-Gateways per gRPC** (`MANDUO_PRINT_GRPC_LISTEN`): der WebSocket-Weg läuft immer; für
  gRPC fehlt noch eine TCP-Route.
- **Optionale Dienste:** Mistral (`MANDUO_MISTRAL_API_KEY`), ClamAV (`MANDUO_CLAMAV`),
  Metriken (`MANDUO_METRICS_LISTEN`); bei Bedarf als Variable bzw. Secret im Manifest ergänzen.
