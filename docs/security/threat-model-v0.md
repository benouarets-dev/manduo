# Threat Model v0 – Manduo

> Stand: 2026-11-25 · Bezug: [PLAN.md](../../PLAN.md), [ROADMAP.md](../../ROADMAP.md) (M0)

## 1. Systemgrenzen und Vertrauenszonen

| Zone | Komponenten | Vertrauensannahme |
|---|---|---|
| **Z0 · Internet (unvertraut)** | Browser (Verwaltung & Portal), Drittanbieter-Webhooks (Stripe, Mollie, später DocuSeal), API-Clients (n8n) | Vollständig unvertraut; manipulierte Header, Cookies, Payloads und Replay-Angriffe erwartet |
| **Z1 · Edge / Gateway (`opngw`)** | TLS-Terminierung, WAF, Rate Limits, OIDC-Identity-Provider, API-Key- und Token-Prüfung | Signiert `X-Opngw-Identity` (Ed25519); leitet nur autorisierte Routen an interne Targets weiter; Ausnahme sind explizit freigegebene öffentliche Routen (`/v1/downloads/redeem`, `/v1/webhooks/payments/...`) |
| **Z2 · Web-App (`Next.js`)** | Verwaltung (`manduo.app`), Mandantenportale (`<slug>.manduo.app`, eigene Domains), Download-Origin (`cdn.manduo.app`) | Kein direkter Fach-DB-Zugriff; Web-Sitzungen verschlüsselt in PostgreSQL, hostgebunden (`__Host-`-Cookie); keine Kunden-Skripte |
| **Z3 · Go-API & Worker (`manduo`)** | REST-API (`/v1`), `syncer`, `webhooks.Worker`, `jobs.Worker` | Prüft bei jeder geschützten Anfrage Ed25519-Signatur, Pool, Issuer, Zeitgrenzen, Scope und `opngw`-Organisation; erzwingt Fach- und Objektberechtigungen |
| **Z4 · Datenhaltung & Geheimnisse** | PostgreSQL (`manduo_app` ohne `BYPASSRLS`), Dateispeicher, `secrets.Box` (AEAD), ClamAV | Jede Fachtabelle erzwingt Row-Level Security (`FORCE ROW LEVEL SECURITY`); Geheimnisse liegen verschlüsselt mit mandantengebundener AAD vor |

## 2. Schutzgüter

1. **Mandantentrennung & Endkundentrennung**: Daten eines Mandanten oder Endkunden dürfen niemals für einen anderen Mandanten oder einen fremden Endkunden les- oder schreibbar sein (einschließlich interner Notizen, Festpreis-Zeiten, Dokumente, Entwürfe).
2. **Integrität von Freigaben, Angeboten & Abrechnung**: Verbindliche Angebotsannahmen, Freigaben, Rechnungen, Stornos, Gutschriften und digitale Signaturen müssen fälschungssicher, atomar geprüft und GoBD-nachvollziehbar sein.
3. **Geheimnisse & Integrationstokens**: sevDesk-Tokens, Stripe/Mollie-Schlüssel, Webhook-Signing-Secrets und OIDC-Sitzungsdaten.
4. **Verfügbarkeit & Zustellsicherheit**: Keine Doppelrechnungen oder Doppelzahlungen bei Retries, Timeouts oder Worker-Abstürzen.

## 3. Bedrohungsanalyse (STRIDE) und Gegenmaßnahmen

| ID | Kategorie | Bedrohung / Angriffsszenario | Umgesetzte Gegenmaßnahme | Restrisiko / Nächster Schritt |
|---|---|---|---|---|
| **T1** | Spoofing | Direktzugriff auf die Go-API unter Umgehung von `opngw` oder gefälschter `X-Opngw-Identity`-Header | API prüft pro Anfrage Ed25519-Signatur gegen JWKS, `aud`/Pool, `iss`, `exp` und Scope; Produktionsbuilds enthalten keine Dev-Authentifizierung (`-tags manduodev` nur lokal). | Produktivnetz: API-Port nur aus privatem `opngw`-Netz erreichbar machen (M9/M10). |
| **T2** | Spoofing / Session Hijacking | Sitzungsübernahme zwischen Subdomains (`a.manduo.app` ↔ `b.manduo.app`) oder über eigene Domains | Host-only-Cookies (`__Host-`, kein `Domain`-Attribut), strikte Origin-Prüfung, einmalige 60-Sekunden-Übergabecodes gebunden an Host und Browser-Kontext. | Produktive Abnahme auf echter eigener HTTPS-Domain (M9). |
| **T3** | Elevation of Privilege | Cross-Tenant- oder Cross-Customer-Datenzugriff über manipulierte IDs, API-Keys oder Hintergrundjobs | `FORCE ROW LEVEL SECURITY` auf allen Fachtabellen; `manduo_app` darf kein `BYPASSRLS` besitzen (beim Start geprüft); `WithTenant`, `WithPortal` und `WithWorkerTenant` kapseln jeden DB-Zugriff; API-Keys sind fest an genau einen Mandanten gebunden. | Sicherheitstest / Pentest vor Pilotabschluss (M10). |
| **T4** | Information Disclosure | Einsicht in interne Notizen, Angebotsentwürfe, Festpreis-Zeiten oder nicht freigegebene Dokumente über das Portal | Restriktive RLS-Policies (`no_drafts`, `app_customer_id() IS NULL`, kontaktgebundene Dokumentfreigabe); Festpreis-Zeiten werden datenbankseitig blockiert; strukturierte Logs ohne personenbezogene Daten; Metriken nur auf separatem Loopback-Listener. | Regelmäßige Review neuer Migrationen auf `FORCE ROW LEVEL SECURITY`. |
| **T5** | Information Disclosure / XSS | Schadhafte Nutzerdateien (SVG, HTML, PDF) führen Skripte im Portal-Origin aus | Auslieferung über separate Download-Origin (`cdn.manduo.app`) ohne Manduo-Sitzung, kurzlebige versionsgebundene Links (≤ 60 s), `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox; default-src 'none'`, optionaler ClamAV-Scan beim Upload. | Produktive ClamAV-Anbindung im Zielbetrieb aktivieren (M10). |
| **T6** | Tampering | Umgehung der Freigabegrenze durch Stückelung, geänderte Angebotspositionen oder Selbstfreigabe | Atomare Sperre auf Kunde + Angebot (`FOR UPDATE`), Bindung der Freigabe an `(revision, selection)`, Stückelungsprüfung über konfigurierbares Zeitfenster (`window_days`), serverseitiges Vier-Augen-Prinzip; getroffene Entscheidungen sind per RLS unveränderlich. | Mehrstufige Freigaben & Vertretung im M4-Ausbau nach demselben Muster absichern. |
| **T7** | Tampering / Repudiation | Nachträgliche Manipulation des Audit-Logs oder doppelte Ausführung von Rechnungen/Zahlungen | Append-only `audit_events` mit kryptografischer Hash-Kette (`/v1/audit/verify`), `Idempotency-Key` für schreibende Endpunkte, `409 billing_managed_externally` bei sevDesk-Führung, strikte Webhook-Signaturprüfung und Idempotenz bei Stripe/Mollie. | Externer GoBD-Prüferexport und Verfahrensdokumentation (M5). |
| **T8** | SSRF | Ausgehende Webhooks greifen interne Dienste (Metriken, `opngw`, Cloud-Metadaten) an | Im Betriebsmodus nur öffentliche HTTPS-Ziele erlaubt; DNS-/IP-Prüfung gegen Loopback, private Netze und Link-Local (`webhooks.Sender`); HTTP nur bei `MANDUO_ENV=development`. | Re-Binding-Schutz regelmäßig im Sicherheitstest prüfen (M10). |
| **T9** | Denial of Service | Überlastung durch große Uploads, fehlgeschlagene Webhooks oder parallele Worker-Läufe | Request-Limit am Gateway (26 MiB) und Upload-Limit in der API (25 MiB, max. 10 Dateien/Chat-Upload), Rate Limits über `opngw`, `FOR UPDATE SKIP LOCKED` + Leases + exponentieller Backoff + Dead-Letter in `webhooks.Worker`, `syncer` und `jobs.Worker`, Prometheus-Alarme. | Produktive Alarmierung & Lasttest-Abnahme (M10). |
| **T10** | Domain Takeover | Übernahme einer verwaisten Kunden-Subdomain oder eigenen Portal-Domain | Reservierte Slugs in DB-Check-Constraint; eigene Domains nur nach TXT-Verifikation und regelmäßiger Nachprüfung aktiv; entfernte Domains sofort deaktiviert (siehe [Custom-Domains-Spike](../architecture/custom-domains-spike.md)). | Automatisierte Re-Verifikation bei M9-Umsetzung implementieren. |

## 4. Prüfpunkte vor Produktivgang (M10)

- [ ] Netzwerkisolierung Go-API / Metrik-Ports / PostgreSQL in Zielumgebung verifiziert
- [ ] Produktive `opngw`-Konfiguration (`manduo.app`, `id.manduo.app`, `cdn.manduo.app`) mit negativen Auth-Tests abgenommen
- [ ] ClamAV-Virenscan im Zielbetrieb aktiv und getestet
- [ ] Produktiver Backup- & Restore-Test inkl. Hash-Prüfung und Notfallplan dokumentiert
- [ ] Externe Rechts- und Steuerprüfung (B2C, DSGVO, GoBD, Signatur) abgeschlossen
