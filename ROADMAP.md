# Roadmap

> Fortschritt zu [PLAN.md](PLAN.md). Ein Punkt wird in dem Commit abgehakt, der ihn abschließt.
> Ein Meilenstein ist fertig, wenn alle Punkte und das Ergebnis abgehakt sind.
> Termine werden erst nach M0 geschätzt.
>
> Stand: 2026-12-15

| Meilenstein | Status | Abhängigkeit |
|---|---|---|
| [M0 – Klärung und Spikes](#m0--klärung-und-spikes) | 🟡 in Arbeit | – |
| [M1 – Fundament](#m1--fundament) | 🟡 in Arbeit | – |
| [M2 – Kunden und Portal](#m2--kunden-und-portal) | 🟢 fertig | M1 |
| [M3 – Dokumente und Tickets](#m3--dokumente-und-tickets) | 🟢 fertig | M2 |
| [M4 – Angebote und Freigaben](#m4--angebote-und-freigaben) | 🟢 fertig | M2 |
| [M4a – Projekte und Zeiten](#m4a--projekte-und-zeiten) | 🟡 in Arbeit | M4 |
| [M5 – Native Abrechnung](#m5--native-abrechnung) | 🟡 in Arbeit | M4, Steuer-Testkatalog aus M0 |
| [M6 – sevDesk](#m6--sevdesk) | 🟡 in Arbeit | lesend vorgezogen; schreibend: M5, Spike aus M0 |
| [M7 – Online-Zahlung](#m7--online-zahlung) | 🟢 fertig | M5, für Rückmeldung M6 |
| [M8 – API und Automatisierung](#m8--api-und-automatisierung) | 🟢 fertig | M4–M7 |
| [M9 – Authentifizierung und Domains](#m9--authentifizierung-und-domains) | 🟡 in Arbeit | M1, opngw |
| [M10 – Pilot und Härtung](#m10--pilot-und-härtung) | 🟡 in Arbeit | M1–M9 |
| [M11 – SaaS-Betrieb](#m11--saas-betrieb) | 🟢 fertig | M10 |
| [M12 – Unterschrift und Chat](#m12--unterschrift-und-chat) | 🟢 fertig | M3, M4 |
| [M13 – Enterprise](#m13--enterprise) | 🟡 in Arbeit | M9, **opngw M17 und M20** |
| [M14 – Abrechnung Ausbau](#m14--abrechnung-ausbau) | 🟢 fertig | M5–M7 |
| [M15 – Weitere Integrationen](#m15--weitere-integrationen) | ⏸️ zurückgestellt | M8 |
| [M16 – Kalender & Terminbuchung (Cal.eu)](#m16--kalender--terminbuchung-caleu) | 🟢 fertig | M2, M4 |
| [M17 – Formular-Builder & Website-SDK mit Cache](#m17--formular-builder--website-sdk-mit-cache) | 🟢 fertig | M4, M16 |
| [M18 – CMS-Addon (EmDash-Modell)](#m18--cms-addon-emdash-modell) | 🟢 fertig | M17 |
| [M19 – Analytics, Cookie-Banner, Consent & Replays (Umami)](#m19--analytics-cookie-banner-consent--replays-umami) | 🟢 fertig | M10, M17 |
| [M20 – Managed Service: Druckservice](#m20--managed-service-druckservice) | 🟡 in Arbeit | M3, M5, M14, Druck-Gateway (separat) |
| [M21 – Kanal: WhatsApp Business](#m21--kanal-whatsapp-business) | ⚪ offen | M3, M8, M9, M12 |
| [M22 – Automatisierungen (Flows)](#m22--automatisierungen-flows) | 🟡 in Arbeit | M8 |
| [M23 – KI-Assistent (Add-on)](#m23--ki-assistent-add-on) | 🟡 in Arbeit | M11, opngw M30 |
| [M24 – Mac-App (SwiftUI)](#m24--mac-app-swiftui) | ⚪ offen | Web-Oberfläche im Notion-Stil |
| [M25 – Offenes Datenmodell und Apps](#m25--offenes-datenmodell-und-apps) | 🟡 in Arbeit | M8, CRM-Pakete |
| [M26 – EÜR in Manduo](#m26--eür-in-manduo) | 🟡 in Arbeit | M5, M14 |
| [Später](#später) | ⚪ offen | – |

Legende: ⚪ offen · 🟡 in Arbeit · 🟢 fertig · ⏸️ zurückgestellt

**MVP/Pilot = M0 bis M10.** M12 bis M15 sind voneinander unabhängig. Der lokale OIDC-Login ist
umgesetzt. Produktive Domains und Identitätskonfiguration bleiben Voraussetzung für den Pilotbetrieb.

---

## M0 – Klärung und Spikes

- [x] Produktumfang, Plan und README
- [x] D1–D6 entschieden (PLAN §15)
- [x] Spike sevDesk, lesender Teil (PLAN §4.5)
- [ ] Spike sevDesk, schreibender Teil im Testkonto
- [x] Spike opngw: OIDC, Identity-Header, API-Keys, Echtzeit-Transport (SSE statt WebSocket lokal geprüft)
- [x] [Spike eigene Domains: Automatisierung, Zertifikate, Skalierung](docs/architecture/custom-domains-spike.md)
- [x] Spike Stripe/Mollie Connect (in M7 umgesetzt und getestet)
- [ ] Steuerberater: [Testkatalog](docs/compliance/steuer-testkatalog.md) abgestimmt (automatisierte Prüfsuite `TestM5SteuerTestkatalog` für TK-01 bis TK-10 umgesetzt; externe Abnahme durch Steuerberatung offen)
- [ ] Rechtsprüfung: B2C, DSGVO, Zahlungen, Signatur
- [x] [Threat Model v0](docs/security/threat-model-v0.md)
- [ ] **Ergebnis:** Stack, Identitätsweg und sevDesk-Funktionsumfang sind belegt entschieden

## M1 – Fundament

- [x] Projektstruktur, lokale Umgebung, Checks und Tests
- [x] Go-API: Projektstruktur, Build, `go vet` und Tests
- [x] Next.js-Portal mit `pnpm dlx shadcn@latest init` anlegen
- [x] Alle Komponenten mit `pnpm dlx shadcn@latest add --all` hinzufügen
- [x] PostgreSQL, Migrationen, RLS
- [x] Datenmodell für Mandanten, Nutzer, Mitgliedschaften und Rollen (Verwaltung folgt)
- [x] Entwicklungsidentität, nur lokal startbar (Ersatz in M9)
- [x] Mandantenkontext in Web und API
- [x] Mandantenkontext im Worker
- [x] Audit-Log, nur anfügbar
- [x] Hash-Kette im Audit-Log
- [x] Outbox, Job-Queue
- [x] OpenAPI-Grundgerüst, Fehlerformat, Idempotenz, erzeugte TypeScript-Typen
- [x] Vertragstest Go-API gegen OpenAPI
- [x] Strukturierte Logs ohne personenbezogene Daten
- [x] [Lokaler PostgreSQL-Backup und Restore-Test inklusive Dateiprüfung](docs/operations/restore-local.md)
- [x] [Private API- und Worker-Metriken](docs/operations/monitoring.md)
- [ ] Produktiver Backup- und Restore-Prozess ([Skripte & Runbook](docs/operations/disaster-recovery.md) erstellt; produktiver Zeitplan und erster Restore-Drill in der Zielumgebung offen)
- [x] **Ergebnis:** Automatisierte Tests beweisen die Trennung zweier Mandanten

## M2 – Kunden und Portal

- [x] Organisationen und Privatkunden (API und Verwaltung)
- [x] Kontakte anlegen, Adresse, USt-IdNr. und Leitweg-ID
- [x] Kontakte bearbeiten
- [x] Mehrere Adressen, USt-IdNr. prüfen
- [x] Kunden archivieren und wiederherstellen
- [x] Einladungen per Link (Versand per E-Mail folgt mit den Benachrichtigungen)
- [x] Mitarbeiterverwaltung durch Kunden-Admin, Zugänge sperren
- [x] Rollen für Endkunden, Objektprüfung und RLS je Endkunde
- [x] Portalansicht je Subdomain (lokal `<slug>.localhost`), reservierte Slugs
- [x] White-Label-Grundlagen
- [x] Verknüpfung eines Endkunden mit eigenem Mandanten
- [x] CSV-Import, Dublettenprüfung
- [x] Übersicht mit Kennzahlen
- [x] Onboarding-Assistent
- [x] Benachrichtigungen In-App (E-Mail-Versand folgt)
- [x] **Ergebnis:** Herr Muster lädt Herrn Otto ein; beide sehen nur erlaubte Daten

## M3 – Dokumente und Tickets

- [x] Upload, Versionen, konfigurierbarer Virenscan und Freigaben für den ganzen Kunden oder ausgewählte Kontakte
- [x] Sichere Downloads über separate Domain mit kurzlebigen, versionsgebundenen Links
- [x] Nachrichten zwischen Mandant und Endkunde
- [x] Gesprächsansicht für Tickets und Projekte mit shadcn/ui Bubble, gruppierten Antworten und internen Notizen
- [x] Tickets für Support und Fehler, Anhänge, interne Notizen
- [x] Suche mit Rechteprüfung in den Ticket- und Dokumentlisten
- [x] **Ergebnis:** Beide Seiten bearbeiten ein Ticket mit Datei, interne Notizen bleiben intern

## M4 – Angebote und Freigaben

- [x] Anfragen, Angebote, Versionen
- [x] Mandanteneigener Artikelstamm mit Suche, Archiv und Übernahme in native Angebotspositionen
- [x] Optionale Positionen, Gültigkeit
- [x] Angebot als PDF in Verwaltung und Portal, einschließlich Fassung und ausgewählter Optionspositionen
- [x] Freigaberegel mit Betragsgrenze (netto/brutto), Freigabeberechtigung separat pro Kontakt
- [x] Vertretung mit Zeitraum, mehrstufige Freigaben, Budgets
- [x] Vier-Augen-Prinzip, Schutz vor Stückelung
- [x] Verbindliche Annahme, Auftrag mit Nummernkreis
- [x] Positionen in Listen einsehbar
- [x] Benachrichtigung bei Angebot und Freigabe
- [x] **Ergebnis:** Tests mit 249,99 €, 250,00 € und geändertem Angebot; ohne gültige Freigabe keine Annahme, auch nicht per API

## M4a – Projekte und Zeiten

- [x] Projekt aus jedem angenommenen Angebot, Festpreis oder Stundenabrechnung
- [x] Aufgaben, auf Wunsch für den Kunden sichtbar
- [x] Timer und Nachtrag mit sekundengenauen Zeiten
- [x] Leistungsnachweis im Portal nur bei Stundenabrechnung, je Eintrag auf 15 Minuten aufgerundet
- [x] Projekt mit einem Angebot verknüpfen, ändern und lösen
- [x] Board mit Drag and Drop und Tastatur: Priorität, Zuständigkeit, Fälligkeit, Nummer
- [x] Board über alle Projekte und Filter
- [x] Eigene Spalten je Projektboard mit Zuordnung zum Aufgabenstatus
- [x] Meilensteine, Budgets
- [x] Stundensatz zentral, je Kunde und je Projekt
- [x] Bestehende Rechnungen mit Projekten verknüpfen und Zusatzleistungen als interne Entwürfe erfassen
- [x] Rechnungsentwurf aus Festpreis oder Zeiten in sevDesk (gegen simulierten Server getestet)
- [ ] Rechnungsentwurf im echten sevDesk geprüft
- [x] Interne Entwürfe für Abschläge und Teilleistungen im Projekt
- [x] Abschlags- und Teilrechnungen aus Projektentwürfen in Manduo ausstellen
- [x] Ausgestellte, synchronisierte sevDesk-Rechnungen passenden Projektentwürfen zuordnen
- [x] **Ergebnis:** Der Kunde sieht nie genaue Zeiten, bei Festpreis gar keine; geprüft bis in die Datenbank

## M5 – Native Abrechnung

- [x] `BillingProvider` und serverseitiger Führungsschalter
- [x] Versionierte Steuer-Engine
- [x] Nummernkreise, Rechnung, Storno, Gutschriften, offene Posten
- [x] § 13b, Kleinunternehmer, EU- und Privatkundenfälle
- [x] XML-Export in UBL 2.1
- [x] Ausstellerprofil, gespeicherte Rechnungsanschriften und Umsatzsteueraufschlüsselung im UBL-Export
- [x] XRechnung 3.0 mit KoSIT geprüft für Standard-, Teil-, Abschlagsrechnung, Gutschrift, Storno, § 19 und § 13b mit vollständigen Stammdaten
- [x] ZUGFeRD-PDF-Einbettung (PDF/A-3b mit eingebetteter `factur-x.xml` nach EN 16931 CII, KoSIT-geprüft)
- [x] [GoBD-Archiv, Prüferexport, Verfahrensdokumentation](docs/compliance/verfahrensdokumentation.md)
- [x] B2C-Widerrufsfunktion, soweit erforderlich (zweistufig nach § 356a BGB mit Eingangsbestätigung als PDF)
- [ ] **Ergebnis:** Steuerberater nimmt den Testkatalog ab; alle E-Rechnungen sind valide

## M6 – sevDesk

- [x] Verbindung mit verschlüsseltem Token, Kunden-Mapping, Erstabgleich
- [x] Automatischer Abgleich von Artikeln und Produkten aus sevDesk beim Erstabgleich und in jedem Folgelauf
- [x] Rechnung und Storno über sevDesk (Outbox mit Marker-Suche vor Anlage/Storno und Steuervorschau-Konfliktprüfung gegen simulierten Server getestet)
- [x] Import direkt erstellter Rechnungen mit PDF, Anzeige in Verwaltung und Portal
- [x] XML der E-Rechnungen, Gutschriften (`getXml`-Archivierung und `GS` → `credit_note`, gegen simulierten Server getestet)
- [x] Zahlungsstatus in beide Richtungen nach Regelwerk (Online-Zahlungen über Verrechnungskonto via `bookAmount` nach sevDesk, gegen simulierten Server getestet)
- [x] Abgleich alle 15 Minuten, Fehleransicht und Verlauf
- [x] sevDesk führt die Stammdaten; Kundennummern und Änderungen werden übernommen
- [x] Einrichtung mit bestätigtem Löschen aller bisherigen Daten
- [x] Neue Firmen und Ansprechpartner aus Manduo nach sevDesk (gegen simulierten Server getestet)
- [ ] Anlage im echten sevDesk-Testkonto geprüft
- [x] Rechnungspositionen einsehbar
- [x] Angebote aus sevDesk mit Positionen und PDF, schreibgeschützt
- [x] Auftragsbestätigungen und Lieferscheine (`AB`/`LI` mit Positionen und PDF in Verwaltung und Portal, gegen simulierten Server getestet)
- [x] Annahme, Ablehnung und Freigabe von sevDesk-Angeboten im Portal, Status geht zurück (gegen simulierten Server getestet)
- [ ] Rückschreiben im echten sevDesk geprüft
- [x] Stichtagswechsel & Migration in beide Richtungen (Blockerprüfung, eigener Nummernkreis-Präfix, Belegerhalt im Ursprungssystem, Migration sevDesk → Manduo direkt unter Integrationen → sevDesk)
- [x] **Ergebnis:** Timeout, Wiederholung und Ausfall erzeugen keine Doppelrechnung; native Ausstellung ist gesperrt (gegen simulierten Server getestet; Abnahme im echten sevDesk-Testkonto offen)

## M7 – Online-Zahlung

- [x] Erster Anbieter mit Connect (Stripe als eigene Integration unter „Integrationen → Online-Zahlungen“)
- [x] Zahlung, Teilzahlung, Erstattung, Rückbuchung (Dispute)
- [x] Webhooks (signiert & strikt idempotent), Abgleich, Gebühren
- [x] Verrechnungskonto-Konfiguration & Markierung für sevDesk-Rückmeldung
- [x] Zweiter Anbieter (Mollie als eigene Integration unter „Integrationen → Online-Zahlungen“, getrennt von Stripe)
- [x] **Ergebnis:** Rechnung wird per signiertem Webhook auch bei Wiederholung genau einmal ausgeglichen (getestet)

## M8 – API und Automatisierung

- [x] Rate Limits (delegiert an opngw)
- [x] Vollständige `/v1`-API für MVP-Funktionen
- [x] Webhook-Konfiguration, signierter Testversand und Zustellprotokoll
- [x] Fachereignisse transaktional für Webhooks vormerken und fehlgeschlagene Zustellungen erneut versuchen
- [x] [API-Dokumentation und importierbares n8n-Beispiel](docs/n8n/README.md)
- [x] **Ergebnis:** Ein lokaler n8n-Workflow empfängt die signierten Ereignisse von der Anfrage bis zur Zahlungsmeldung

## M9 – Authentifizierung und Domains

> Lokal mit dem opngw-Verzeichnis „Manduo Dev“ und Mailpit geprüft.

- [x] OIDC-Login, Sitzungen, Abmelden
- [x] Go-Verifier für den opngw-Identity-Header mit Negativtests
- [x] Mandantenbindung an signierte opngw-Organisationen für Verwaltung und Kundenportal
- [x] Direkte geschützte API-Zugriffe ohne gültigen Gateway-Header werden abgelehnt
- [x] API-Keys je Mandant, Scopes
- [x] Einladungen annehmen und einer verifizierten OIDC-Identität zuordnen
- [x] Entwicklungsidentität aus Produktions-Builds entfernen
- [ ] Verwaltung unter `manduo.app`
- [ ] Eigene Domains mit Verifikation und TLS (Manduo-seitig `tenant_domains`, TXT-/CNAME-Prüfung und Host-Auflösung umgesetzt; produktive DNS-Delegation und TLS-Terminierung über opngw offen)
- [ ] Login-Übergabe auf eigene Domains (Übergabecode für lokale Portalhosts geprüft)
- [ ] **Ergebnis:** Login und Portal laufen auf Subdomain und eigener Domain ohne geteilte Sitzung

## M10 – Pilot und Härtung

- [ ] Pilot: Benouarets DigITal mit HMA Bau
- [x] [Lokale Lastprobe mit Prüfung der Mandanten- und Kundentrennung](docs/operations/pilot-load.md)
- [ ] Sicherheits- und Lastabnahme über opngw in der Pilotumgebung
- [x] [WCAG 2.2 AA](docs/compliance/barrierefreiheit-wcag.md) (Skip-Link, Landmarks, Fokus- & Reduced-Motion-Regeln, `aria-current`, `aria-invalid`/`aria-describedby` auf allen Formularfeldern, Screenreader-Tabellenköpfe & deutsche Bedienlabels)
- [x] [AVV](docs/compliance/avv.md), [TOM](docs/compliance/tom.md), [Löschkonzept](docs/compliance/loeschkonzept.md), DSGVO-Datenexport (Art. 15/20 ZIP) und Löschung/Einschränkung (Art. 17/18 mit GoBD-Vorrang) in API, Verwaltung & Portal
- [x] [Lokale Wiederherstellung mit Dateiprüfung](docs/operations/restore-local.md)
- [x] [Lokale Betriebsprüfung und Anleitung zur Störungseingrenzung](docs/operations/monitoring.md)
- [x] [Alarmregeln und lokale Zustellprobe mit Entwarnung](docs/operations/monitoring.md#alarmregeln)
- [ ] Produktive Alarmierung, Notfallplan und Wiederherstellung ([Notfallplan & Alertmanager-Vorlage](docs/operations/disaster-recovery.md) erstellt; Abnahme in der Zielumgebung offen)
- [ ] **Ergebnis:** Kernprozess läuft produktiv; keine offenen kritischen Befunde

## M11 – SaaS-Betrieb

- [x] Registrierung, Testphase, Tarife, Limits (`POST /v1/signup` Self-Service mit 14-tägiger Testphase, Tarifkatalog `starter`/`pro`/`enterprise` unter `/v1/plans`, Limit- und Nutzungsübersicht unter `GET /v1/subscription` und `/registrieren`)
- [x] Abrechnung der Mandanten, Kündigung, Datenexport (`PUT /v1/subscription/plan` mit getrennten `saas_invoices`, `POST /v1/subscription/cancel` & `/reactivate`, vollständiger Mandanten-Export-ZIP `GET /v1/tenant/export`, UI unter Einstellungen → Tarif & Abo)
- [x] Betreiberkonsole, protokollierter Supportzugriff (`/betreiber` & `/v1/operator/tenants` ohne Kunden-PII; zeitlich begrenzte Mandanten-Freigaben unter `/v1/support-access` und protokollierte Diagnoseabrufe `POST /v1/operator/support-access/{id}/inspect` mit Eintrag in `support_access_logs` & Audit-Hashkette)
- [x] Statusseite, Hilfe, Rechtstexte (`/status` inkl. Live-`GET /v1/status`, `/hilfe`, `/rechtliches` für Impressum, Datenschutz, AGB & Barrierefreiheit)
- [x] **Ergebnis:** Ein neuer Mandant startet ohne manuelle Hilfe (mit `-race`-PostgreSQL-Test `TestM11SaaSSignupPlansExportAndOperatorSupportAccess` geprüft)

## M12 – Unterschrift und Chat

> **Grundsatz:** Alle DocuSeal-Signaturfunktionen (Mehrparteien-Unterschrift aus fester PDF-Version, signierte Dokumentversion & Audit-Protokoll-PDF) sind auch vollständig **nativ in Manduo ohne DocuSeal-Verbindung** nutzbar. Bestehende Inhalte aus **DocuSeal** (und analog aus **sevDesk**) lassen sich direkt nach Manduo migrieren.

- [x] Einfache Signatur mit Protokoll (SHA-256-Siegel) sowie native Manduo-Mehrparteien-PDF-Signatur inklusive signierter Dokumentversion und Audit-Protokoll-PDF ohne externe Verbindung
- [x] DocuSeal für Vertrags- und Abnahme-PDFs unter „Integrationen → Dokumentenverwaltung“ verbinden, testen und bestehende DocuSeal-Inhalte nach Manduo migrieren
- [x] Unterschriftsanfragen aus einer festen Dokumentversion starten (nativ in Manduo oder über DocuSeal), Unterzeichnende zuordnen und Status im Portal anzeigen
- [x] DocuSeal-Abschluss serverseitig bestätigen und signiertes PDF samt Audit-Protokoll versioniert ablegen
- [x] Adapter für fortgeschrittene/qualifizierte Signaturen (`SignatureProvider`-Schnittstelle mit eIDAS-Stufen `ses`/`aes`/`qes`)
- [x] Echtzeit-Chat (SSE), Präsenz, Lesestatus
- [x] Aufgaben, Meilensteine, Abnahmeprotokolle
- [x] **Ergebnis:** Vertrag/Abnahme wird nachweisbar unterschrieben (nativ in Manduo oder über DocuSeal); Chat überlebt Verbindungsabbrüche ohne Verlust (inkl. Mehrparteien-Abschluss, Replay, Abbruch und DocuSeal→Manduo-Migration mit `-race` getestet)

DocuSeal beginnt mit einem Pilot auf EU Cloud oder einer freigegebenen selbst gehosteten Instanz.
Pro Mandant werden Verbindung und API-Schlüssel serverseitig verwaltet. Ein bestätigter
`submission.completed`-Webhook löst den Abruf des endgültigen Status und der PDFs aus. Die
Zuordnung zur Manduo-Anfrage und wiederholte Zustellungen werden beim Import geprüft. Zum Pilot
gehören ein Mehrparteien-Abschluss, ein wiederholter Webhook und ein abgebrochener Vorgang.
Die Signaturstufe und die benötigten Funktionen werden für die gewählte Betriebsvariante geprüft.
[DocuSeal API](https://www.docuseal.com/docs/api) · [Webhook-Verifikation](https://www.docuseal.com/resources/use-webhooks)

## M13 – Enterprise

- [ ] SAML und OIDC je Mandant über opngw (Manduo-seitige verschlüsselte Mandantenkonfiguration `/v1/enterprise/sso` inkl. `secrets.Box` & UI unter Einstellungen → Enterprise umgesetzt; Laufzeit-Abnahme mit opngw M17/M20 offen)
- [ ] SCIM, Gruppen-Mapping, SSO-Pflicht (Manduo-seitige SCIM-Token-Rotation `/v1/enterprise/sso/scim-token`, `sso_group_mappings` & `enforced`-Schalter umgesetzt; opngw-M20-Sync & Sitzungsbeendigung offen)
- [ ] Wechsel vom Übergangs-IdP auf opngw, falls verwendet
- [x] Individuelle Rollen, Audit-Export (`custom_roles` mit granularen Berechtigungen unter `/v1/roles`, revisionssicherer Audit-Export als CSV & JSON inkl. SHA-256-Hashketten-Nachweis unter `/v1/audit/export` & Einstellungen → Enterprise)
- [ ] **Ergebnis:** Mandant meldet Mitarbeiter über eigenen IdP an; Deaktivierung beendet Sitzungen

## M14 – Abrechnung Ausbau

- [x] Mahnungen, SEPA, wiederkehrende Rechnungen (3-stufiges Mahnwesen mit Gebühren, § 288 BGB Verzugszinsen & Mahnungs-PDF; SEPA-Basislastschrift `pain.008.001.08` XML-Export & Kundenmandate; wiederkehrende Rechnungsvorlagen mit Worker-Ausführung)
- [x] Abschlags- und Schlussrechnungen, Bauabzugsteuer (`POST /v1/invoices/final`, Abschlagsverrechnung mit Doppelverrechnungsschutz, § 48 EStG 15 % & § 48b Freistellungsbescheinigung, UBL & ZUGFeRD-CII KoSIT-geprüft)
- [x] Lieferscheine, DATEV-Export (native Lieferscheine `LS-...` mit archiviertem PDF in Verwaltung & Portal; DATEV EXTF v700 Buchungsstapel CSV für SKR03/SKR04)
- [ ] Optional: Eingangsbelege, E-Rechnungsempfang, OCR, Banking (D8)
- [x] **Ergebnis:** Ein Bauprojekt wird mit Abschlägen und Schlussrechnung korrekt abgerechnet

## M15 – Weitere Integrationen *(zurückgestellt)*

- [ ] Twenty CRM
- [ ] clockin
- [x] n8n-Community-Node ([`packages/n8n-nodes-manduo`](packages/n8n-nodes-manduo/README.md): Kunden, Tickets, Projekte, Rechnungen, Flows; Trigger mit eigener Webhook-Registrierung und Signaturprüfung; noch nicht auf npm veröffentlicht)
- [ ] **Ergebnis:** Integrationen lassen sich selbst verbinden, überwachen und trennen

## M16 – Kalender & Terminbuchung (Cal.eu)

- [x] Terminarten (Dauer, Pufferzeiten, Ort/Video, Bestätigungsmodus, Buchungsfragen, automatische Anfrage)
- [x] Wochenverfügbarkeit, Zeitzone & Datums-Ausnahmen / Sperrtage
- [x] Echtzeit-Slot-Berechnung & transaktionaler Doppelbuchungsschutz (`pg_advisory_xact_lock` + Pufferprüfung)
- [x] Öffentliche Buchungsseiten (`/buchen/<slug>/<terminart>`), Gäste-Verwaltung (`/buchen/termin/<token>`) & RFC-5545 `.ics`-Export
- [x] **Ergebnis:** Website-Besucher buchen freie Slots ohne Doppelbuchung; Termin und Anfrage landen automatisch in Manduo (mit `-race`-PostgreSQL-Test `TestM16BookingCalendarSlotsDoubleBookingAutoRequestAndICS` geprüft)

## M17 – Formular-Builder & Website-SDK mit Cache

- [x] Dynamischer Formular-Builder in Manduo (Feldtypen, Pflichtfelder, Validierung, Einwilligungs-Checkbox, Spam-Schutz via Honeypot, UI unter `/formulare`)
- [x] Automatische Übergabe von Einsendungen in Manduo-Anfragen & Team-Benachrichtigung (`public_submit_form`)
- [x] Gecachte Schema-API (`ETag`, HTTP `304 Not Modified`, `Cache-Control: public, max-age=60, stale-while-revalidate=300`)
- [x] Leichtgewichtiges Website-SDK (`packages/manduo-sdk`) mit In-Memory-/LocalStorage-SWR-Cache für Formulare, Buchungen, CMS & Analytics
- [x] **Ergebnis:** Website rendert Manduo-Formulare dynamisch über das SDK aus dem Cache; Absendungen erscheinen sofort als Anfrage (mit `-race`-Test `TestM17FormsBuilderETagCacheValidationSpamAndAutoRequest` geprüft)

## M18 – CMS-Addon (EmDash-Modell)

- [x] Typisierte Collections & Content-Modelle (`blog`, `pages`, `portfolio` als Starter-Collections + eigene Collections unter `/cms`)
- [x] Entwurf-/Veröffentlicht-/Geplant-Workflow, Revisionen (`cms_entry_revisions`), Taxonomien (Kategorien/Tags) & Website-Menüs (`cms_menus`)
- [x] Öffentliche, gecachte Headless-Delivery-API (`ETag`/`304`, `stale-while-revalidate`), Volltextsuche, SEO-/OG-Metadaten & RSS-2.0-Feed (`/rss.xml`)
- [x] **Ergebnis:** Blog-Beiträge und Website-Inhalte werden vollständig in Manduo gepflegt und über API/`@manduo/sdk` ausgeliefert (mit `-race`-Test `TestM18CMSEmDashCollectionsEntriesRevisionsMenusRSSAndETag` geprüft)

## M19 – Analytics, Cookie-Banner, Consent & Replays (Umami)

- [x] Anonymes, DSGVO-konformes Web-Analytics (Seitenaufrufe, Referrer, UTM, Geräte/Browser/OS, Custom Events, 5-Minuten-Echtzeit, Absprungrate & Tagesverlauf ohne Roh-IP-Speicherung unter `/analytics`)
- [x] Konfigurierbarer Cookie-Banner (`banner_config` mit automatischer Versionierung & ETag-Cache) & revisionssicheres DSGVO-Consent-Protokoll in Manduo (`analytics_consents`)
- [x] Datenschutz-maskierte Session Replays (`analytics_replays`) inkl. integriertem Replay-Player (`ReplayPlayer`) in Manduo & `@manduo/sdk` (`initAnalytics`)
- [x] **Ergebnis:** Vollständiges Umami-ähnliches Analytics, Consent-Nachweis und Session Replay ohne Drittanbieter (mit `-race`-PostgreSQL-Test `TestM19AnalyticsCookieConsentAndSessionReplays` geprüft)

## M20 – Managed Service: Druckservice

> Konzept: [PLAN.md §12a](PLAN.md#12a-managed-service-druckservice-v). Manduo liefert den Serverteil;
> das Druck-Gateway (gRPC/WebSocket, IPP zum Netzwerkdrucker) entsteht getrennt gegen den
> Vertrag `proto/manduo/printgateway/v1/gateway.proto`.

- [x] Gateway-Vertrag als Protobuf festlegen und versionieren (`proto/manduo/printgateway/v1/gateway.proto`: `Hello`, `Heartbeat`, `AssignJob`, `JobUpdate`, `CancelJob`); Transport zunächst WebSocket mit Protobuf-JSON
- [x] Gateways koppeln (einmaliger Kopplungscode, Zugangsdaten als Hash, Sperren, Audit-Log), Drucker und Füllstände übernehmen, Heartbeat und Offline-Erkennung, Standarddrucker (Verwaltung → Druckservice → Gateways)
- [x] Gateway-Endpunkt in der API: WebSocket `/v1/print-gateway/ws`, Zuweisung eines Auftrags je Gateway mit Druckdatei (Trennseite und Brief) und SHA-256, Abruf nur durch das zugewiesene Gateway, Druckfehler → zurück in die Warteschlange (nach 3 Versuchen angehalten), Abgleich nach Verbindungsabbruch, Weckruf bei neuen Aufträgen (Test `TestPrintGatewayPairAssignAndReport`, auch mit `-race`)
- [x] gRPC-Transport mit demselben Vertrag und derselben Sitzung wie der WebSocket (`service Gateway/Connect`, eigener Port über `MANDUO_PRINT_GRPC_LISTEN`, Test `TestPrintGatewayGRPC`)
- [x] Administration → Managed Service → Druckservice (`/print`: Preise & Umschläge, Porto, Preisrechner): Artikel je Kostenart verknüpfen
- [x] Druckguthaben als Pakettyp unter Administration → Pakete (Dienst „Druckservice“ im gemeinsamen Paketdialog), Kauf auf dem Marktplatz im Portal über den gemeinsamen Warenkorb (eine Transaktion mit Mail-Paketen, eigene Filterkategorie), Guthaben und Kontoauszug unter Abrechnung → Guthaben, Portalseite „Druckservice“ mit Preisrechner (Druck s/w und Farbe je Seite, Papier je Blatt, Umschläge, Porto je Postformat, Zusatzleistungen, Rechnungsartikel „Druckservice (S/K/G/M)“)
- [ ] Datierte Portotabelle Deutschland (umgesetzt: `postage_rates`, `PUT /v1/print/postage-rates`, Vorgaben ab 01.01.2025; offen: Werte ab 01.01.2027) mit Startwerten 2026 (Standardbrief 0,95 €, Kompaktbrief 1,10 €, Großbrief 1,80 €, Maxibrief 2,90 €; Einschreiben Einwurf 2,35 €, Einschreiben 2,65 €, Rückschein 4,85 €) und Preisen ab 01.01.2027 nach Genehmigung
- [x] Paketbildung: Blätter aus Seiten und Duplex, Gewicht aus Papier und Umschlag, Umschlag und günstigstes Postformat automatisch; Preisvorschau ohne Auftrag (`internal/printing`, `POST /v1/print/quote` und `/v1/portal/print/quote`, Tests `TestQuotePackages`, `TestPrintServiceSettingsAndQuote`)
- [x] Portal → Managed Service → Druckservice: PDF hochladen, Empfänger, Optionen, Live-Preis, Status, Stornierung bis zum Druck
- [x] Portal: DIN-5008-Fensterprüfung beim Hochladen (Text im Anschriftfeld Form B, Rücksendeangabe ausgenommen, Empfänger wird übernommen, Vorschau mit eingezeichnetem Fenster, Bestätigung bei Scans ohne Textebene)
- [x] Portal: Freigabe von Druckaufträgen nach der Freigaberegel des Kunden (Grenze, Selbstfreigabe), Preis bis zur Entscheidung reserviert, Ablehnung und Storno erstatten (Test `TestPrintJobsApproval`)
- [x] Druckaufträge: PDF (DIN A4, Virenscan, Seitenzahl serverseitig) im Portal aufgeben, Preis sofort vom Guthaben, Status `queued → printing → printed → posted`, Storno nur vor Druckbeginn mit Erstattung, Fehlschlag mit Grund und Erstattung, Dateien nur über die Download-Domain (`print_jobs`, Test `TestPrintJobsChargeCancelAndQueue`)
- [x] Trennseite mit Packliste vor jedem Brief (Druckdatei `print-file`, leere Rückseite bei Duplex)
- [x] Verwaltung: „Warteschlange drucken“ (bis 50 Aufträge, je Auftrag Trennseite und Brief in einer Datei) und „Alle gedruckten aufgegeben“ als Sammelaktion (alles oder nichts)
- [x] Löschfrist: PDFs abgeschlossener Aufträge werden nach 30 Tagen gelöscht, Metadaten, Hash und Verlauf bleiben (`printing.Worker`)
- [x] Benachrichtigung der Verwaltung: neuer Auftrag ohne verbundenes Gateway, Gateway offline (einmal je Ausfall), Auftrag nach 3 Druckfehlern angehalten, Verbrauchsmaterial ≤ 10 % (einmal bis zum Nachfüllen) (Test `TestPrintNotifications`)
- [x] Guthaben (Pay-as-you-go): Guthabenpakete mit Artikel, Kauf auf dem Marktplatz mit Rechnung (Karte/SEPA), Gutschrift nach Zahlung, Kontoauszug, Korrektur, nie negativer Kontostand (`print_credit_*`, Tests `TestPrintCreditPurchasePaymentAndCharge`)
- [x] Abrechnung je Auftrag als eine Belastung des Guthabens „Druckservice (S)“ mit Beschreibung, Einzelkosten intern; Erstattung bei Storno oder Fehldruck
- [x] RLS- und Mandantentests für Verwaltung, Portal und Gateway-Endpunkt
- [ ] **Ergebnis:** Ein Endkunde gibt im Portal einen Brief auf, das Gateway hinter der Firewall druckt ihn, der Mitarbeiter meldet ihn als aufgegeben, und das auf dem Marktplatz gekaufte Guthaben sinkt um den korrekten Gesamtpreis inklusive Porto („Druckservice (S)“)

## M21 – Kanal: WhatsApp Business

> Konzept: [PLAN.md §10a](PLAN.md#10a-kanal-whatsapp-business-v). Offizielle Cloud API direkt bei
> Meta, Manduo als Tech Provider, Local Storage DE, Meta-Gebühren zahlt der Mandant direkt.

- [ ] Meta: Unternehmensverifizierung für Manduo, Meta-App, Registrierung als Tech Provider, App-Prüfung (`whatsapp_business_management`, `whatsapp_business_messaging`)
- [ ] Rechtsprüfung: Meta als Unterauftragsverarbeiter in AVV, TOM und Subunternehmerliste; Opt-in-Text
- [ ] Datenmodell `whatsapp_accounts`, `whatsapp_contacts`, `whatsapp_messages`, `whatsapp_templates` mit RLS
- [ ] Verwaltung → Integrationen → WhatsApp: Embedded Signup v4, Code-Tausch, Token verschlüsselt, Nummer mit `data_localization_region = DE` registrieren, Trennen
- [ ] Öffentliche opngw-Route für Meta-Webhooks: Verifizierungs-Handshake, Signaturprüfung `X-Hub-Signature-256`, Deduplizierung über Meta-Message-ID, reihenfolgeunabhängige Statusupdates
- [ ] Eingehende Nachrichten: Zuordnung über E.164 und BSUID, Nachricht im offenen Vorgang oder neues Ticket (wie E-Mail-zu-Ticket), unbekannte Absender als Anfrage in der Verwaltung
- [ ] Medien: Download von Meta, Virenscan, Ablage als Anhang, Auslieferung nur über die Download-Domain
- [ ] Ausgehend: Antwort aus Ticket/Chat über die Outbox, 24-Stunden-Fenster je Kontakt, außerhalb nur mit Vorlage; Status (gesendet, zugestellt, gelesen, fehlgeschlagen) in der Gesprächsansicht
- [ ] Deutsche Utility-Vorlagen für Angebot zur Freigabe, Freigabe erteilt/abgelehnt, Rechnung gestellt, Zahlung fällig, Ticket-Antwort; Einreichung bei Meta und Prüfstatus per Webhook
- [ ] Opt-in je Kontakt (Zeit, Quelle, Text), Widerruf per „STOP“ und im Portal, ohne Opt-in keine Vorlagen
- [ ] Benachrichtigungseinstellungen: WhatsApp je Ereignis abwählbar, Standard E-Mail/In-App, tägliche Bündelung außer Freigaben
- [ ] Qualitätsbewertung und Sendelimits der Nummer anzeigen, Verwaltung bei Herabstufung benachrichtigen
- [ ] RLS- und Mandantentests für Verwaltung, Portal und Webhook-Endpunkt; Webhook-Wiederholung mit `-race`
- [ ] **Ergebnis:** Ein Endkunde schreibt per WhatsApp, die Nachricht erscheint als Ticket, der Mitarbeiter antwortet aus Manduo, und eine Freigabe-Benachrichtigung geht nach Opt-in als Vorlage raus; die Nachrichten liegen bei Meta in DE (Local Storage)

## Sicherheitsaudit Dezember 2026

- [x] SSRF über selbst eingetragene Integrations-URLs (DocuSeal, Stalwart) gesperrt: `internal/netguard`, Freigabe interner Hosts über `MANDUO_PRIVATE_INTEGRATION_HOSTS` (Test `TestIntegrationSSRFGuard`)
- [x] Gespeicherte XSS über SVG-Logos (Sandbox-CSP) und über Rich-Text (Allowlist mit bluemonday bzw. DOMPurify, auch für Angebotstexte)
- [x] Gesperrte Druck-Gateways werden in offener Verbindung sofort getrennt
- [x] API-Keys an die aktuelle Rolle der anlegenden Person gebunden, erlöschen beim Ausscheiden
- [x] Finanzdaten nur für Rollen, die auch Rechnungen sehen
- [x] Mitarbeiter können keine Kundeneinladung annehmen; mit OIDC muss die bestätigte E-Mail zur Einladung passen
- [x] Tarif-Upgrades erst nach Zahlung (Betreiber bestätigt den Zahlungseingang)
- [x] Portal-Signatur nur für den eigenen Platz; Vor-Ort-Erfassung durch Mitarbeiter wird im Nachweis vermerkt
- [x] Sicherheits-Header (kein Einbetten, nosniff, HSTS), CSV-Formel-Injection, ICS-Zeilenumbrüche, Allowlist für Pfadteile in Server Actions
- [ ] Rate-Limit für die Gateway-Kopplung (`/v1/print-gateway/pair`)
- [ ] Payment-Webhooks mit Zeitstempel in der Signatur (Schutz vor Wiedereinspielen)
- [ ] Signer-IP nur aus vertrauenswürdigem Proxy-Header übernehmen (`X-Forwarded-For` ist fälschbar)
- [ ] Nur-Lese-Rollen: Zugriff auf Druckeinstellungen und Briefinhalte (`/v1/print/jobs/{id}/file`) einschränken
- [ ] Öffentliche Formulare/Buchungen: Zuordnung zu bestehenden Kontakten nur nach E-Mail-Bestätigung

## M22 – Automatisierungen (Flows)

> Betrieb und Format: [docs/operations/automations.md](docs/operations/automations.md). Engine als
> eigenständiges Go-Modul ohne Abhängigkeiten: [`api/pkg/flows`](api/pkg/flows/README.md).

- [x] Einbettbare Engine `api/pkg/flows`: Ausdrücke, Bedingungen, Zweige, Warten, Wiederholungen mit Backoff, HTTP mit HMAC-Signatur, Cron-Zeitpläne, `Store`/`Runner`, In-Memory-Speicher
- [x] Manduo-Adapter: Flows und Läufe mit RLS, Ereignisse aus `audit_events` und `invoice.paid`, Schleifenschutz (drei Stufen, kein Selbstauslösen), Ausführung mit den Rechten der speichernden Person, Savepoint je Aktion
- [x] Auslöser: Manduo-Ereignis, eingehender Webhook (`/v1/automation-hooks/{token}`, optional signiert), Zeitplan, manuell/API
- [x] Aktionen: Datensatz laden, Ticket anlegen/kommentieren, Projektaufgabe, Kontakthistorie, CRM-Datensatz, HTTP
- [x] Verwaltung → System → Automatisierungen: Editor mit Vorlagen, JSON-Ansicht, Testlauf, Laufprotokoll, Wiederholen/Abbrechen
- [x] **Ergebnis:** Ein Ereignis in Manduo löst einen Flow aus, der Manduo-Aktionen und einen signierten externen Aufruf ausführt (`TestAutomationEventFlowRunsActionsAndSignsHTTP`, `TestAutomationLoopProtectionAndValidation`, `TestAutomationWebhookScheduleDelayAndCancel`)
- [ ] Flows als Teil von CRM-Paketen importieren
- [x] Auswahllisten für Kunden, Projekte, Tickets und CRM-Tabellen im Editor (`GET /v1/automation-lookups/{kind}`), Umschalter auf Ausdruck
- [ ] Schleifen („für jedes Element“) und E-Mail-Versand als Aktion
- [ ] Live-Test des eingehenden Webhooks über den produktiven Gateway nach dem Deployment (Migration `00151`)

## M23 – KI-Assistent (Add-on)

> Betrieb, Werkzeuge und Sicherheit: [docs/operations/assistant.md](docs/operations/assistant.md).

- [x] Add-on `assistant` mit Monatspreis (19,00 € netto) und Nutzungslimit je Kalendermonat (3 Mio. Tokens) in `saas_addons`; Buchung über eine offene SaaS-Rechnung, freigeschaltet nach Zahlungsbestätigung durch den Betreiber, Kündigung zum Periodenende (Einstellungen → Tarif & Abo)
- [x] Aufträge im Worker: Mistral-kompatibles Chat-API mit Werkzeugen, Ausführung über die normale API im Namen der Person (Rechte, Validierung, Audit wie bei ihr), Idempotenz je Werkzeugaufruf, Leases, Abbrechen jederzeit
- [x] Drei Stufen: Lesen und Entwürfe (Rechnung, Angebot, Rechnung aus Projektzeiten) selbstständig; Notizen, Aufgaben und Kunden erst nach Freigabe; Festsetzen, Versenden, Zustellen, Stornieren und Löschen nie (zentrale Sperre `assistant.Permitted` im Werkzeug, im Runner und in der API)
- [x] Rückfragen (`ask_user`) und Freigaben halten den Auftrag an und melden sich per Benachrichtigung
- [x] Live zuschauen: Seitenpanel auf jeder Verwaltungsseite und `/assistant/{id}`, Protokoll per SSE (`/v1/assistant/sessions/{id}/events`, Postgres `LISTEN manduo_assistant`)
- [x] **Ergebnis:** Der Assistent legt einen Rechnungsentwurf an, fragt nach, wartet auf die Freigabe und kann nichts festsetzen (`TestAssistantDraftsAsksAndWaitsForApproval`, `TestAssistantCannotFinalize`, `TestAssistantAddonBooking`)
- [ ] Anbindung über das opngw-Binding `ai` (opngw M30, v0.2.3): `resources.ai` im Manifest, `MANDUO_AI_URL`/`MANDUO_AI_TOKEN` daraus
- [ ] BYOK: eigener Anbieter-Schlüssel je Mandant über das AI-Gateway von opngw
- [ ] Monatliche Verlängerungsrechnung für Tarife und Add-ons (bisher entstehen SaaS-Rechnungen nur beim Wechsel oder bei der Buchung)
- [ ] Weitere Entwürfe: Briefe, Mahnungen, Ticketantworten als Entwurf; Werkzeuge für Zeiten und Termine
- [ ] Live-Test mit Mistral (Modell `mistral-medium-latest`) nach dem Deployment (Migration `00152`)

## M24 – Mac-App (SwiftUI)

> Plan: [docs/architecture/macos-app.md](docs/architecture/macos-app.md). SwiftUI-Hülle mit WKWebView, damit Web und App gleich aussehen.

- [ ] D1 Hülle: Fenster, eigene Titelleiste, WebView, Anmeldung, Desktop-Modus im Web
- [ ] D2 Tabs, Zurück/Vor, mehrere Fenster, Menüleiste mit Tastenkürzeln
- [ ] D3 Brücke: Titel, Dock-Badge, Mitteilungen, Downloads, Drucken, externe Links
- [ ] D4 Drag & Drop von Belegen, Deep Links, Spotlight, Offline-Seite
- [ ] D5 Notion-Bausteine im Web: Seitenkopf, Ansichten (Board, Tabelle, Kalender, Zeitleiste), Werkzeugleiste, Seitenleiste anpassen
- [ ] D6 Verteilung: Signierung, Notarisierung, Sparkle
- [ ] D7 iPad und iPhone mit derselben Hülle
- [ ] **Ergebnis:** Manduo läuft als Mac-App mit Tabs und Mitteilungen und unterscheidet sich optisch nicht von der Web-App

## M25 – Offenes Datenmodell und Apps

> Plan: [docs/architecture/open-data-model.md](docs/architecture/open-data-model.md). Anpassbar wie Twenty, modular wie Salesforce, bedienbar wie Notion.

- [x] Eigene Felder auf Standardobjekten (Kunden, Angebote, Aufträge, Projekte, Rechnungen, Artikel, Tickets): zwölf Feldtypen, Werte getrennt von den Fachtabellen, Rechte wie beim Objekt (Migration `00153`, `/v1/objects`)
- [x] Einstellungen → Datenmodell: Felder anlegen, ändern, löschen; Eigenschaften-Panel wie in Notion auf den Detailseiten von Kunden, Angeboten, Rechnungen, Projekten und Tickets
- [x] Apps je Mandant ein- und ausschalten (`/v1/apps`, Einstellungen → Apps); ausgeschaltete Apps verschwinden aus Navigation und Suche, ihre Seiten erklären den Weg zurück
- [x] **Ergebnis:** Felder, Werte, Mandantentrennung und Apps (`TestObjectFieldsValuesAndApps`)
- [ ] API lehnt Aufrufe ausgeschalteter Apps ab; Volltextsuche respektiert ausgeschaltete Apps
- [ ] Eigene Felder in Listen (Spalten), Filtern, Suche, Exporten, Automatisierungen und im KI-Assistenten
- [ ] Eigene Objekte vereinheitlichen: CRM-Tabellen im selben Katalog und mit derselben Feldverwaltung; Relationen in beide Richtungen
- [ ] Apps als installierbare Pakete (ein Manifest für Objekte, Felder, Ansichten, Automatisierungen)
- [x] Ansichten wie Notion: Tabelle, Board und Kalender mit Filtern, Sortierung, Suche, Gruppierung und sichtbaren Eigenschaften; gespeicherte Ansichten je Mandant (Migration `00154`, `/v1/objects/{object}/views`), Karten per Ziehen oder Auswahl verschieben bei eigenen Auswahlfeldern; umgesetzt für Projekte, Angebote und Tickets
- [x] Serverseitige Abfrage für Ansichten (`POST /v1/objects/{object}/records/query`): Suche, Filter und Sortierung in SQL über Systemeigenschaften und eigene Felder, mit Seiten und „Mehr laden“; Systemeigenschaften kommen aus dem Objektkatalog
- [x] Ansichten auch für Rechnungen („Überfällig“, „Nach Status“, „Fälligkeiten“) und Kontakte („Nach Beziehung“, „Neueste“)
- [x] Ansichten für Aufträge („Nach Status“, „Nach Annahme“) und Artikel („Nach Kategorie“, „Nach Preis“)
- [ ] Zeitleiste; Neu-Anlage direkt in einer Board-Spalte
- [x] Feste Detailseiten im Jira-Stil: Ticket mit Detail-Panel (Status, Priorität, Zuständig direkt änderbar) und eigenen Feldern darunter; Projekt mit Reiter „Übersicht“ (Zeiten, Aufgabenfortschritt, festes Detail-Panel mit eigenen Feldern) vor Board, Meilensteinen, Zeiten und Abrechnung
- [x] Reihenfolge eigener Felder festlegen (`PUT /v1/objects/{object}/fields/order`, Einstellungen → Datenmodell); gilt auf allen Detailseiten
- [ ] Bereinigung von Werten gelöschter Datensätze

## M26 – EÜR in Manduo

Einnahmen-Überschuss-Rechnung direkt in Manduo (Zuflussprinzip, § 11 EStG), beschlossen am
2026-12-18. Bisher stand die EÜR unter „Nicht im Umfang“.

- [x] Zahlungsbuch: jeder Zahlungseingang einer Rechnung mit Datum und Herkunft (manuell, Bankabgleich, Online-, Kartenzahlung, Erstattung); Datenbank-Trigger gleicht Wege ohne Buchung (etwa sevDesk) geschätzt aus; Ausgaben mit Bezahldatum; Altbestand geschätzt und gekennzeichnet, Datum korrigierbar
- [x] Offene Eingangsrechnungen: Zahlungsziel in Tagen und Skonto aus Mistral Document AI, Texterkennung und XRechnung (`#SKONTO#`); eingegangene Mahnungen erkennen, der ursprünglichen Ausgabe zuordnen (neue Frist, Gebühr als eigene Ausgabe, Datei, rücknehmbar); Spalte und Filter „Fällig“, Hinweise unter „Zu erledigen“; Benachrichtigungen drei Tage vor Fälligkeit, bei Überfälligkeit und zwei Tage vor Skonto-Ablauf (Kategorie Rechnungen & Zahlungen)
- [ ] EÜR-Auswertung je Jahr: Betriebseinnahmen und -ausgaben nach Zahlungsdatum, USt und Vorsteuer getrennt, Gewinn; Regel „10 Tage“ für regelmäßig wiederkehrende Zahlungen; Umbuchungen, Privatentnahmen und -einlagen außen vor; Kleinunternehmer ohne USt
- [ ] Startseite rechnet Gewinn nach Zufluss statt nach Rechnungsdatum
- [ ] Anlage EÜR: SKR03/04-Konten den Zeilen zuordnen, Übersicht je Zeile mit Belegen, Ausgabe als PDF und CSV
- [ ] DATEV-Export um Ausgaben ergänzen
- [ ] Anlagenverzeichnis: Anlagen ab 800 € netto mit linearer AfA, GWG-Sofortabschreibung, Sammelposten optional
- [ ] Steuer-Testkatalog um EÜR-Fälle erweitern, Abnahme durch Steuerberatung
- [ ] **Ergebnis:** Anlage EÜR eines Jahres vollständig aus Manduo, abgestimmt mit der Steuerberatung
- Später: direkte Übermittlung an ELSTER (ERiC)

## Später

- Servicekatalog, Formular-Builder, Custom Fields, Automationen
- SLA und E-Mail-zu-Ticket
- Wissensdatenbank, KI-Funktionen, MCP-Server
- Verträge und Abos, Anlagen und Wartung
- PWA, Mehrsprachigkeit, CSAT/NPS, Auswertungen
- Integrations-Marktplatz, Partnermodell, Lexware Office
