# Verfahrensdokumentation nach GoBD (Manduo)

> **Stand:** 2026-11-25 · **System:** Manduo (Go-API + Next.js-Webanwendung + PostgreSQL 18)
>
> **Hinweis:** Diese Verfahrensdokumentation beschreibt die technische und organisatorische Umsetzung in Manduo nach den Grundsätzen zur ordnungsmäßigen Führung und Aufbewahrung von Büchern, Aufzeichnungen und Unterlagen in elektronischer Form sowie zum Datenzugriff (GoBD). Sie bildet die Grundlage für die mandantenspezifische Ergänzung und fachliche Abnahme durch Steuerberatung und Rechtsberatung vor dem produktiven Einsatz.

---

## 1. Allgemeine Beschreibung und Geltungsbereich

Manduo ist eine mandantenfähige SaaS-Anwendung für Kundenportale und Abrechnungsprozesse im B2B- und B2C-Bereich. Sie bildet den Kernprozess von der Anfrage über Angebot, Freigabe, Auftrag und Projektabrechnung bis zur Rechnung, Gutschrift, Stornierung und Zahlungsverbuchung ab.

### Betriebsmodi der Abrechnung (`tenants.master`)

Manduo unterscheidet je Mandant strikt und serverseitig genau ein führendes Abrechnungssystem:

1. **Native Manduo-Abrechnung (`master = 'manduo'`):** Rechnungen (`RE-YYYY-NNNN`), Teil- und Abschlagsrechnungen, Stornorechnungen (`ST-YYYY-NNNN`), Gutschriften (`GS-YYYY-NNNN`), Zahlungen sowie E-Rechnungen (XRechnung 3.0 UBL 2.1 und ZUGFeRD 2.3 / Factur-X EN 16931 PDF/A-3b) werden unmittelbar in Manduo erzeugt, festgeschrieben und revisionssicher archiviert.
2. **Externe Führung über sevDesk (`master = 'sevdesk'`):** Rechnungen, Stornos und Nummernkreise werden in sevDesk geführt. Native Schreiboperationen sind serverseitig gesperrt (`HTTP 409 billing_managed_externally`). Manduo importiert Belege samt Original-PDF und legt diese unveränderlich mit SHA-256-Prüfsumme ab.

Ein einzelner Beleg speichert sein ausstellendes System (`invoices.issuer`) unveränderlich.

---

## 2. Anwenderdokumentation und Geschäftsprozesse

### 2.1 Nummernkreise und Unveränderbarkeit (Festschreibung)

- Fortlaufende, mandantenspezifische Nummernkreise werden atomar innerhalb derselben Datenbanktransaktion über `database.Number` (`counters`-Tabelle) vergeben:
  - `AN-YYYY-NNNN` (Angebote)
  - `AU-YYYY-NNNN` (Aufträge)
  - `RE-YYYY-NNNN` (Rechnungen, Teilrechnungen, Abschlagsrechnungen)
  - `ST-YYYY-NNNN` (Stornorechnungen)
  - `GS-YYYY-NNNN` (Gutschriften / Rechnungskorrekturen)
- Ausgestellte Rechnungen werden nicht überschrieben oder gelöscht. Korrekturen erfolgen ausschließlich über eine eigenständige Stornorechnung (`POST /v1/invoices/{id}/cancel`, Verweis über `cancelled_invoice_id`) oder eine Gutschrift (`POST /v1/credit-notes`).
- Bei der Ausstellung einer nativen Rechnung, Teil-/Abschlagsrechnung, Stornorechnung oder Gutschrift werden:
  1. Aussteller- und Kundenstammdaten (Anschrift, Steuernummer/USt-IdNr., E-Mail, Leitweg-ID, IBAN) als unveränderlicher JSON-Snapshot (`invoices.electronic_data`) eingefroren, sodass spätere Stammdatenänderungen bestehende Belege nicht verändern.
  2. Alle Beträge als exakte Ganzzahlen in Cent (Mengen in Tausendsteln, Steuersätze in Hundertstelprozent) berechnet; die Umsatzsteuer wird je Steuersatz gerundet.
  3. Eine kryptografische Inhaltsprüfsumme (`invoices.content_hash`, SHA-256) gebildet.
  4. Die vollständigen E-Rechnungsformate **ZUGFeRD 2.3 PDF/A-3b** (inklusive eingebetteter `factur-x.xml` nach EN 16931 CII) und **XRechnung 3.0 UBL 2.1** (`Invoice` bzw. `CreditNote` für Typcode `381`) in derselben Transaktion erzeugt und in der nur anfügbaren Tabelle `invoice_documents` samt SHA-256-Prüfsumme archiviert.

### 2.2 Steuerfälle und E-Rechnung

- Unterstützte Steuerregime: Regelbesteuerung (`standard` mit 19 %, 7 %, 0 %), Kleinunternehmer nach § 19 UStG (`small_business`, Kategorie `E`), Reverse Charge nach § 13b UStG (`reverse_charge`, Kategorie `AE`) und innergemeinschaftliche B2B-Leistungen (`eu_b2b`, Kategorie `AE`).
- E-Rechnungsformate:
  - **XRechnung 3.0 (UBL 2.1):** `GET /v1/invoices/{id}/xrechnung` (bzw. `/v1/portal/invoices/{id}/xrechnung`) liefert `<ubl:Invoice>` (`380`, `326`, `386`) und `<cn:CreditNote>` (`381` mit `cac:BillingReference` auf die Bezugsrechnung).
  - **ZUGFeRD 2.3 / Factur-X EN 16931 (PDF/A-3b):** `GET /v1/invoices/{id}/zugferd` und `GET /v1/invoices/{id}/pdf` liefern das archivierte PDF/A-3b-Dokument mit `/OutputIntents` (sRGB), PDF/A-3b- und Factur-X-XMP-Metadaten (`fx:ConformanceLevel = EN 16931`) sowie eingebetteter `factur-x.xml` (`/AFRelationship /Alternative`, `/Subtype /text#2Fxml`).

### 2.3 Aufbewahrungsfristen

- Jede Rechnung erhält bei Erstellung das gesetzliche Aufbewahrungsende (`invoices.retention_until`), berechnet auf den 31. Dezember acht Jahre nach Ablauf des Ausstellungsjahres (§ 147 Abs. 3 und 4 AO in der Fassung des BEG IV).
- Für hochgeladene Dokumente im Dokumentenbereich stehen feste Aufbewahrungsstufen (keine Pflicht, 6, 8, 10 Jahre) zur Verfügung; gesetzliche Aufbewahrungspflichten verhindern serverseitig vorzeitige Löschungen (`HTTP 409 retained`) und gehen automatischen DSGVO-Löschungen vor.

---

## 3. Technische Systemdokumentation

| Komponente | Beschreibung |
|---|---|
| **API & Worker (`api/`)** | Go-Anwendung, strikt transaktionale Verarbeitung über `pgx/v5`, strukturierte Logs ohne personenbezogene Daten. |
| **Datenbank** | PostgreSQL 18 mit deklarativen Migrationen (`goose`), zusammengesetzten Fremdschlüsseln `(tenant_id, ...)` und erzwungener Row-Level Security (`ENABLE` + `FORCE ROW LEVEL SECURITY`) auf allen Fach- und Archivtabellen. |
| **Anwendungsrolle (`manduo_app`)** | Hat keinen Datenbank-Superuser- oder Bypass-RLS-Status. Auf `audit_events` und `invoice_documents` besitzt `manduo_app` ausschließlich `SELECT`- und `INSERT`-Rechte (kein `UPDATE`, kein `DELETE`). |
| **Audit-Protokoll (`audit_events`)** | Nur anfügbar, lückenlose mandantenbezogene Sequenz (`seq`), kryptografisch per SHA-256 verkettet (`event_hash = SHA256(prev_hash || seq|tenant|actor|action|object_type|object_id|created_at)`). Über `GET /v1/audit/verify` jederzeit prüfbar. |
| **Belegarchiv (`invoice_documents`)** | Nur anfügbar, speichert Original-PDFs, ZUGFeRD-PDF/A-3b-Dateien (`zugferd_pdf`) und XRechnung-XML-Dateien (`xrechnung_xml`) mit eindeutiger SHA-256-Prüfsumme je Beleg. |
| **Authentifizierung & Zugriff** | OIDC und signierte Ed25519-Gateway-Header über `opngw` (in Produktions-Builds ohne lokale Entwicklungsidentität). Strenge Trennung von Mandanten- und Endkundenrollen (`owner`, `admin`, `accounting`, `sales`, `support`, `readonly` bzw. Portalrollen). |
| **Geheimnisse** | API-Tokens und Zahlungsanbieter-Schlüssel werden mandanten- und kontextgebunden mittels AEAD (`secrets.Box`) verschlüsselt gespeichert. |

---

## 4. Betriebsdokumentation und Internes Kontrollsystem (IKS)

- **Berechtigungssteuerung:** Rechnungen ausstellen, stornieren, gutschreiben, Zahlungen verbuchen und GoBD-Prüferexporte abrufen dürfen ausschließlich die Rollen `owner`, `admin` und `accounting` (`CanBill`). Rechnungsprofile pflegen ausschließlich `owner` und `admin` (`CanManage`). Endkunden im Portal erhalten keinen Zugriff auf Prüferexporte oder fremde Kundenbelege.
- **Idempotenz:** Schreibende Endpunkte unterstützen den Header `Idempotency-Key` in derselben Transaktion (`idempotency_keys`), sodass Netzwerkfehler oder Wiederholungen keine Doppelbelege erzeugen.
- **Datensicherung & Wiederherstellung:** Backup- und Restore-Verfahren inklusive Integritäts- und Dateiprüfsummenkontrolle sind in [docs/operations/restore-local.md](../operations/restore-local.md) dokumentiert. Produktive Backup-Zeitpläne und Wiederherstellungsübungen sind vor dem Produktivbetrieb im Betriebs-Runbook festzulegen.
- **Überwachung:** Private Prometheus-Metriken für API und Worker sowie Alarmregeln sind in [docs/operations/monitoring.md](../operations/monitoring.md) beschrieben.

---

## 5. Datenzugriff der Finanzverwaltung (Z1 / Z2 / Z3)

Für eine steuerliche Außenprüfung stellt Manduo den maschinell auswertbaren **GoBD-Prüferexport** unter:

- **API:** `GET /v1/gobd/export` (optionale Parameter `from=YYYY-MM-DD`, `to=YYYY-MM-DD`)
- **Verwaltung:** **Einstellungen → API & Sicherheit → GoBD-Prüferexport**

bereit. Jeder Abruf wird im Audit-Protokoll als Ereignis `gobd.exported` festgehalten.

### Aufbau des Export-Archivs (`manduo-gobd-export-<slug>-<datum>.zip`)

| Datei | Inhalt |
|---|---|
| `index.xml` | Beschreibungsdatei nach GDPdU-/GoBD-Standard (Zeichensatz UTF-8, Feldtrennzeichen `;`, Dezimaltrennzeichen `.`, Datumsformat `YYYY-MM-DD`) für alle enthaltenen CSV-Tabellen. |
| `invoices.csv` | Alle festgeschriebenen Rechnungen, Teil-/Abschlagsrechnungen, Stornos und Gutschriften des Zeitraums inkl. Steuerregime, Beträgen, Aufbewahrungsfrist, `content_hash_sha256` und `document_hash_sha256`. |
| `invoice_items.csv` | Vollständige Einzelpositionen aller exportierten Belege. |
| `payments.csv` | Erfasste Online-Zahlungen, Gebühren und Erstattungen. |
| `customers.csv` | Kundenstammdaten des Mandanten (Anschriften, USt-IdNr., Leitweg-ID). |
| `audit_events.csv` | Vollständige SHA-256-verkettete Audit-Historie des Mandanten ab Sequenz 1 zur unabhängigen Kettenprüfung. |
| `document_hashes.csv` | Verzeichnis aller enthaltenen Originalbelege mit Dateipfad, Format, Größe und SHA-256-Hash. |
| `belege/*` | Archivierte Originaldateien (ZUGFeRD-PDF/A-3b, XRechnung-XML, sevDesk-PDF). |
| `manifest.json` | Export-Metadaten, Ausstellerprofil, Ergebnis der Audit-Kettenprüfung (`valid`, `count`, `headHash`), Datensatzzahlen und SHA-256-Prüfsummen sämtlicher Dateien im Archiv. |

---

## 6. Änderungshistorie und Abgrenzung

| Version | Datum | Änderung |
|---|---|---|
| 0.1 | 2026-11-25 | Erstfassung für M5 (Native Abrechnung, XRechnung 3.0 UBL 2.1 inkl. CreditNote 381, ZUGFeRD 2.3 PDF/A-3b, GoBD-Archiv & Prüferexport). |

**Offene externe Prüfungen vor Produktivbetrieb:**
- Abnahme des steuerlichen Testkatalogs durch die Steuerberatung (insbesondere Schlussrechnungen mit Abschlagsverrechnung, Bauabzugsteuer, Sonderfälle).
- Formale rechtliche Prüfung (B2C-Widerruf, DSGVO-AVV/TOM, Signaturstufen).
- Produktive Backup-, Alarmierungs- und Restore-Nachweise in der Zielumgebung.
