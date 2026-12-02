# DSGVO-Löschkonzept & GoBD-Aufbewahrungsregeln (Manduo)

> **Stand:** 2026-11-26 · **Grundlage:** Art. 5 Abs. 1 lit. e, Art. 15, 17, 18, 20 DSGVO · § 147 AO · § 257 HGB · GoBD

---

## 1. Grundsatz: Vorrang gesetzlicher Aufbewahrungspflichten

Nach Art. 17 Abs. 3 lit. b DSGVO besteht kein Anspruch auf sofortige Löschung, soweit die Verarbeitung zur Erfüllung einer rechtlichen Verpflichtung erforderlich ist. Im deutschen Handels- und Steuerrecht gilt:

> **Gesetzliche Aufbewahrungspflichten gehen einer automatischen DSGVO-Löschung vor.**

Manduo erzwingt diese Regel technisch und serverseitig in Datenbank und API (`customers.AssessRetention`, `customers.ExecuteCustomerGDPRErasure`, PostgreSQL-Policies `deletable` und `keep_retention`).

---

## 2. Datenkategorien und Regelaufbewahrungsfristen

| Datenkategorie | Rechtsgrundlage | Regelaufbewahrungsfrist | Fristbeginn | Technische Umsetzung in Manduo |
|---|---|---|---|---|
| **Rechnungen, Gutschriften, Stornorechnungen, ZUGFeRD-PDF/A-3b, XRechnung-XML** | § 147 Abs. 1 Nr. 4, Abs. 3 AO (BEG IV), § 257 HGB | **8 Jahre** | Ablauf des Kalenderjahres der Ausstellung (31.12.) | `invoices.retention_until`, append-only `invoice_documents` |
| **Angenommene Aufträge & Handelsbriefe** | § 147 Abs. 1 Nr. 2, Abs. 3 AO, § 257 HGB | **6 Jahre** | Ablauf des Kalenderjahres der Annahme (31.12.) | `orders.accepted_at`, `project_retained_until()` |
| **Archivierte Dokumente (Verträge, Nachweise, Abnahmen)** | GoBD / § 147 AO (konfigurierbar) | **0, 6, 8 oder 10 Jahre** | Ablauf des Kalenderjahres der Anlage (31.12.) | `documents.retention` (Trigger verhindert Verkürzung), `retained(retention, created_at)` |
| **Kunden- & Kontaktdaten ohne aktive Belege / nach Fristablauf** | Art. 17 Abs. 1 lit. a DSGVO | **Sofort nach Wegfall des Zwecks** | Bei Löschantrag oder Vertragsende | Vollständige Anonymisierung (`gdpr_erased_at`) oder endgültige Löschung (`delete_customer`) |
| **Offene Portal-Einladungen & Sitzungen** | Art. 5 Abs. 1 lit. e DSGVO | **Ablauf nach Frist / sofort bei Sperrung** | Erstellung bzw. Sperrung | Automatische Schließung bei Sperrung/Einschränkung |
| **Audit-Protokoll (`audit_events`)** | GoBD (Nachvollziehbarkeit), Art. 17 Abs. 3 lit. b DSGVO | Entsprechend den zugrunde liegenden Belegen | Erstellung | Nur anfügbar, enthält nur Objekt-IDs und Aktionscodes (keine Freitext-PII) |

---

## 3. Technischer Ablauf der Betroffenenrechte

### 3.1 Auskunft & Datenübertragbarkeit (Art. 15 & Art. 20 DSGVO)
- **Verwaltung:** `GET /v1/customers/{id}/gdpr-export` (Reiter **Datenschutz** am Kunden)
- **Kundenportal:** `GET /v1/portal/privacy/export` (Seite **Datenschutz** für Kunden-Admins bzw. Privatkunden)
- **Ausgabe:** ZIP-Archiv (`dsgvo-export-<mandant>-<datum>.zip`) mit `README.txt`, `data.json` (maschinenlesbar) und `retention-assessment.json` (inkl. SHA-256-Prüfsummen).
- **Datenschutzfilter:** Interne Ticket-Notizen (`internal = true`), rein interne Dokumente (`visibility = 'internal'`) und Daten fremder Kunden/Mandanten sind ausgeschlossen.
- **Nachweis:** Jeder Export wird in `gdpr_requests` und im verketteten Audit-Log (`gdpr.exported`) protokolliert.

### 3.2 Löschung (Art. 17) vs. Einschränkung der Verarbeitung (Art. 18 DSGVO)
1. **Antragstellung:** Über das Kundenportal (`POST /v1/portal/privacy/erasure-request`, benachrichtigt Mandanten-Mitarbeiter) oder direkt durch Mandanten-Admins (`POST /v1/customers/{id}/gdpr-erasure`).
2. **Automatische Fristenprüfung (`AssessRetention`):** Prüft Rechnungen, Aufträge und Dokumente mit aktiver Aufbewahrungsfrist gegen das aktuelle Datum (Zeitzone `Europe/Berlin`).
3. **Fall A – Keine aktive Aufbewahrungspflicht (`canEraseCompletely = true`):**
   - Sofortige Sperrung aller Portalzugänge (`contacts.status = 'disabled'`) und Schließung offener Einladungen.
   - Vollständige Anonymisierung aller personenbezogenen Stammdaten (`customers.display_name`, E-Mail, Telefon, Anschrift, USt-IdNr., Leitweg-ID, `customer_addresses` sowie aller `contacts`-Felder).
   - Protokollierung mit Status `completed`, `anonymized_fields` und Audit-Eintrag `gdpr.erased`.
4. **Fall B – Aktive GoBD-/AO-/HGB-Aufbewahrungspflicht (`canEraseCompletely = false`):**
   - Sofortige Sperrung aller Portalzugänge, Schließung offener Einladungen, Archivierung des Kunden, Entfernung nicht aufbewahrungspflichtiger Telefonnummern und Zusatzadressen.
   - Markierung als eingeschränkt (`customers.gdpr_restricted_at`, Art. 18 DSGVO).
   - Steuerrechtliche Belege (`invoices`, `invoice_documents`, `orders`, aufbewahrungspflichtige `documents`) bleiben vollständig unverändert.
   - Protokollierung mit Status `restricted`, konkretem `retention_until`-Datum (frühestmöglicher Löschtermin), Rechtsgrundlagen und Audit-Eintrag `gdpr.restricted`.
5. **Nach Fristablauf:** Sobald das dokumentierte `retention_until`-Datum verstrichen ist, erkennt `AssessRetention` automatisch `canEraseCompletely = true` und erlaubt die abschließende Anonymisierung.
