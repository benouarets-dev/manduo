# Technische und organisatorische Maßnahmen (TOM) nach Art. 32 DSGVO (Manduo)

> **Stand:** 2026-11-26 · **System:** Manduo (Go-API, Worker, Next.js-Webanwendung, PostgreSQL 18, opngw)

---

## 1. Vertraulichkeit (Art. 32 Abs. 1 lit. b DSGVO)

### 1.1 Zutritts- und Zugangskontrolle
- Betrieb ausschließlich in zertifizierten EU-Rechenzentren (ISO/IEC 27001).
- Zentrale Authentifizierung über **opngw** mittels OIDC (Authorization Code Flow, PKCE S256, `state`, `nonce`) mit Unterstützung für MFA und Passkeys.
- Keine Passwortspeicherung in Manduo; Zuordnung erfolgt ausschließlich über verifizierte `(issuer, subject)`-Identitäten.
- Entwicklungsidentität (`MANDUO_AUTH=dev`) ist aus Produktions-Builds mittels Go Build-Tags (`manduodev`) vollständig entfernt.
- Sitzungsdaten werden verschlüsselt in PostgreSQL gehalten, an den jeweiligen Host gebunden (`__Host-`-Cookie ohne `Domain`-Attribut) und gegen CSRF durch exakte Origin-Prüfung abgesichert.

### 1.2 Zugriffskontrolle & Mandantentrennung (Trennungskontrolle)
- **Erzwungene Row-Level Security (RLS)** in PostgreSQL (`ENABLE` und `FORCE ROW LEVEL SECURITY`) auf jeder Fachtabelle (`customers`, `contacts`, `quotes`, `orders`, `invoices`, `invoice_documents`, `documents`, `document_versions`, `tickets`, `ticket_messages`, `projects`, `business_letters`, `gdpr_requests`, `audit_events` u. a.).
- Die Anwendungsrolle `manduo_app` besitzt weder Superuser- noch `BYPASSRLS`-Rechte.
- Zusammengesetzte Fremdschlüssel enthalten stets `tenant_id` (und bei Kundenobjekten `customer_id`).
- Strikte zweistufige Trennung:
  1. **Mandantentrennung:** Mandanten sehen niemals Daten anderer Mandanten (durch automatisierte `-race`-Integrationstests für jeden Endpunkt verifiziert).
  2. **Endkundentrennung & interne Sichtbarkeit:** Portal-Kontakte sehen ausschließlich Daten ihres eigenen Endkunden. Interne Ticket-Notizen (`internal = true`), interne Dokumente (`visibility = 'internal'`) sowie signierbare Dokumente ohne Freigabeberechtigung (`app_contact_approver()`) werden bereits auf PostgreSQL-Ebene ausgeblendet.
- Rollenbasierte Zugriffskontrolle (RBAC): Mandantenrollen (`owner`, `admin`, `accounting`, `sales`, `support`, `readonly`) und Portalrollen (`admin`, `employee`, `approver`, `accounting`, `readonly`) inklusive getrennter Freigabeberechtigung (`approver`).
- API-Schlüssel sind mandantengebunden, werden ausschließlich als Hash gespeichert und auf explizite Scopes (`read`, `billing:read`, `write`, `admin`) begrenzt.

### 1.3 Verschlüsselung und Geheimnisverwaltung
- **Transportverschlüsselung:** Durchgängig TLS 1.3 über `opngw`; API-Zielverbindungen akzeptieren ausschließlich kryptografisch signierte Ed25519-`X-Opngw-Identity`-Header (JWKS-Verifikation mit Zeit-, Pool-, Aussteller- und Scope-Prüfung pro Anfrage).
- **Verschlüsselung sensibler Zugangsdaten:** Integrations-Tokens und Webhook-Secrets (sevDesk, Stripe, Mollie, DocuSeal) werden mit AEAD (`secrets.Box`, AES-GCM/NaCl) und mandanten- sowie kontextgebundenem AAD verschlüsselt gespeichert. Der Schlüssel (`MANDUO_SECRET_KEY`) liegt getrennt von der Datenbank.
- **Sichere Dateidownloads:** Nutzerdateien, Brand-Kit-Dateien und ZIP-Archive werden über eine getrennte Download-Origin (`cdn.manduo.app`) ohne Manduo-Sitzung und mit kurzlebigen, versionsgebundenen, signierten Links (maximal 60 Sekunden gültig) ausgeliefert.

---

## 2. Integrität (Art. 32 Abs. 1 lit. b DSGVO)

- **Eingabe- und Änderungskontrolle:** Nur anfügbares Audit-Protokoll (`audit_events`) mit lückenloser mandantenbezogener Sequenz und kryptografischer SHA-256-Hashkette (`GET /v1/audit/verify`). Die Anwendungsrolle hat ausschließlich `SELECT` und `INSERT` auf `audit_events` und `invoice_documents`.
- **Belegintegrität:** Rechnungen, Gutschriften, Stornos, Mahnungen, Lieferscheine, ZUGFeRD-PDF/A-3b und XRechnung-XML speichern unveränderliche SHA-256-Prüfsummen und gefrorene Aussteller-/Kundensnapshots (`electronic_data`).
- **Webhook- und Import-Sicherheit:** Ausgehende Webhooks nutzen HMAC-SHA256 (`X-Manduo-Signature`) und SSRF-Schutz (öffentliche HTTPS-Ziele im Betriebsmodus); eingehende Payment- und DocuSeal-Webhooks prüfen Anbieter-Signaturen zeitkonstant und sind strikt idempotent.
- **Upload-Prüfung:** Konfigurierbarer Virenscan über ClamAV (`MANDUO_CLAMAV`), Dateigrößenlimits (25 MiB) und strikte Dateitypprüfung.
- **Datensparsame Logs:** Strukturierte Anwendungslogs enthalten keine personenbezogenen Daten, keine Tokens und keine Request-Bodies.

---

## 3. Verfügbarkeit und Belastbarkeit (Art. 32 Abs. 1 lit. b & c DSGVO)

- Transaktionale Outbox-/Job-Queues (`outbox_jobs`, `webhooks`, `sevdesk_commands`) mit `FOR UPDATE SKIP LOCKED`, Leases, exponentiellem Backoff und Dead-Letter-Behandlung verhindern Datenverlust bei Störungen.
- Private Prometheus-Metriken für API und Worker (separate Loopback-Listener) sowie geprüfte Alerting-Regeln ([docs/operations/monitoring.md](../operations/monitoring.md)).
- Regelmäßige verschlüsselte PostgreSQL-Backups und getestete Wiederherstellungsverfahren inklusive Integritäts-, Datei-SHA-256- und RLS-Prüfung ([docs/operations/disaster-recovery.md](../operations/disaster-recovery.md)).

---

## 4. Verfahren zur regelmäßigen Überprüfung, Bewertung und Evaluierung (Art. 32 Abs. 1 lit. d DSGVO)

- Automatisierte CI-/Prüfpipeline (`scripts/check.sh`): `gofmt`, `go vet`, vollständige PostgreSQL-Integrationstests mit `-race`, OpenAPI-Vertragstest, TypeScript-Typprüfung, ESLint und Produktionsbuild.
- Gepflegtes [Threat Model v0](../security/threat-model-v0.md) und dokumentierte Lastproben ([docs/operations/pilot-load.md](../operations/pilot-load.md)).
- Regelmäßige Wiederherstellungstests und Überprüfung der Berechtigungs- und Löschprozesse (siehe [Löschkonzept](loeschkonzept.md)).
