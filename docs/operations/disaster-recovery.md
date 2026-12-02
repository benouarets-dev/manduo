# Produktiver Backup-, Restore- & Notfallplan (M1 / M10)

> **Stand:** 2026-11-26 · **Skripte:** [scripts/backup-prod.sh](../../scripts/backup-prod.sh), [scripts/restore-prod.sh](../../scripts/restore-prod.sh) · **Monitoring:** [docs/operations/monitoring.md](monitoring.md)

---

## 1. Schutzziele (RPO / RTO)

| Kennzahl | Zielwert (Pilot / Produktion) | Mechanismus |
|---|---|---|
| **RPO (Max. Datenverlust)** | ≤ 15 Minuten (mit WAL-Archivierung / PITR) bzw. ≤ 24 h (nächtlicher Voll-Dump) | Tägliches verschlüsseltes `pg_dump -Fc` + stündliche/kontinuierliche WAL-Sicherung auf getrenntes EU-S3-Ziel |
| **RTO (Wiederanlaufzeit)** | ≤ 60 Minuten | Automatisiertes `scripts/restore-prod.sh` + Infrastruktur-Container-Neustart |
| **Aufbewahrung Backups** | 30 Tage täglich, 12 Monate monatlich (verschlüsselt mit `age`) | Rotation im Backup-Skript + S3 Object Lock |

---

## 2. Was gesichert werden muss

1. **PostgreSQL-Datenbank (`manduo`):** Enthält sämtliche Mandanten-, Kunden-, Dokumentversions-, ZUGFeRD-/XRechnung-Archiv-, Signatur- und Audit-Daten (`document_versions`, `invoice_documents`, `audit_events`).
2. **Getrennt verwaltete Geheimnisse (NIEMALS im selben Speicher wie die DB-Backups!):**
   - `MANDUO_SECRET_KEY` (AEAD-Schlüssel für Integrations-Tokens & Webhook-Secrets)
   - Web-Sitzungsschlüssel & OIDC-Client-Secrets (`opngw`)
   - `AGE_IDENTITY` (privater Entschlüsselungsschlüssel für Backups, im Passwortmanager/Tresor hinterlegt)
3. **opngw-Konfiguration:** Gateway-Routen, JWKS/Signaturschlüssel, OIDC-Clients und TLS-Zertifikatskonfiguration.

---

## 3. Produktiver Backup-Betrieb

1. **Täglicher Cron / Systemd-Timer (02:00 UTC):**
   ```bash
   DATABASE_URL="postgres://manduo_backup:...@127.0.0.1:5432/manduo" \
   BACKUP_DIR="/var/backups/manduo" \
   AGE_RECIPIENT="age1..." \
   ./scripts/backup-prod.sh
   ```
2. **Offsite-Synchronisation:** Nach erfolgreichem `backup-prod.sh` werden `*.dump.age` und `*.sha256` per S3-Client (`rclone` / `aws s3 cp`) in ein verschlüsseltes EU-Bucket mit Versionierung und Object-Lock übertragen.
3. **Monatlicher Restore-Drill:** Einmal monatlich wird das jüngste Offsite-Backup in eine isolierte Prüfdatenbank eingespielt (`scripts/restore-prod.sh`). Das Skript prüft automatisch:
   - SHA-256-Dateiintegrität des Backups
   - Aktuelle `goose`-Migrationsversion
   - `doc_checksums_invalid = 0` (`document_versions`) und `invoice_doc_checksums_invalid = 0` (`invoice_documents`)
   - `RLS_without_tenant = 0` als Anwendungsrolle `manduo_app`
   - Anschließend `GET /v1/audit/verify` gegen die wiederhergestellte Instanz.

---

## 4. Alarmierung & Incident-Response-Plan

### 4.1 Alarmierungskette
- Prometheus wertet die geprüften Regeln in [docs/operations/prometheus/rules.yml](prometheus/rules.yml) aus.
- Alertmanager nutzt [docs/operations/prometheus/alertmanager.prod.yml](prometheus/alertmanager.prod.yml) mit Trennung von `warning` (`ops-default`) und `critical` (`ops-critical`) sowie Inhibit-Regeln.

### 4.2 Störungsklassen & Sofortmaßnahmen

| Schweregrad | Beispiele | Reaktionszeit | Erstmaßnahmen |
|---|---|---|---|
| **SEV-1 (Kritisch)** | API/DB komplett ausgefallen, vermuteter Mandanten-/Datenschutzvorfall, kompromittierte Zugangsdaten | ≤ 15 Min | 1. Dienststatus via `scripts/check-health.sh` prüfen. 2. Bei Sicherheitsvorfall sofort betroffene API-Keys/Tokens widerrufen & `opngw`-Routen sperren. 3. Datenschutzvorfall dokumentieren (Art. 33 DSGVO: 72-Stunden-Meldefrist beachten!). |
| **SEV-2 (Hoch)** | Erhöhte API-5xx, Worker-/Webhook-Rückstau, sevDesk-/Zahlungs-Webhook-Fehler | ≤ 60 Min | 1. Prometheus-Metriken (`9091`/`9092`) und strukturierte JSON-Logs prüfen. 2. Betroffenen Worker neu starten (`outbox_jobs` & `webhooks` sind idempotent). 3. Fehlgeschlagene Aufträge nach Behebung erneut anstoßen. |
| **SEV-3 (Mittel)** | Einzelne Integrations-Timeouts, nicht-kritische Warnungen | Nächster Werktag | Ursache analysieren, Fix testen und in den regulären Release-Zyklus aufnehmen. |

### 4.3 Notfall-Wiederherstellung (Totalausfall)
1. Neue PostgreSQL-18-Instanz bereitstellen und Rolle `manduo_app` (ohne `SUPERUSER` / `BYPASSRLS`) anlegen.
2. Jüngstes Offsite-Backup samt `.sha256` herunterladen und mit `scripts/restore-prod.sh` einspielen.
3. Getrennt hinterlegte Secrets (`MANDUO_SECRET_KEY`, OIDC-Secrets) in die Laufzeitumgebung einspielen.
4. API, Worker und Web starten, `scripts/check-health.sh` ausführen und `GET /v1/audit/verify` bestätigen.
5. Vorfall, Ursache, Ausfallzeit und Folgemaßnahmen im Post-Mortem festhalten.
