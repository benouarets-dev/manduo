# Plan

> Stand: 2026-12-15 · Fortschritt: [ROADMAP.md](ROADMAP.md)
>
> Markierungen: **[F]** festgelegt · **[V]** Vorschlag · **[O]** offen (§15)
>
> Rechtliche und steuerliche Aussagen sind Produktanforderungen, keine Beratung. Sie müssen vor dem
> Produktivbetrieb von Steuerberatung und Rechtsberatung geprüft werden.

## 1. Ziel

**[F]** Manduo stellt Unternehmen ein umfangreiches Kundenportal als SaaS bereit. Der durchgängige
Kernprozess ist:

```
Anfrage → Angebot → Freigabe → Annahme/Unterschrift → Auftrag → Rechnung → Zahlung
```

### Begriffe

| Begriff | Bedeutung | Beispiel |
|---|---|---|
| Betreiber | Betreibt die SaaS-Plattform | Benouarets |
| Mandant | SaaS-Kunde mit eigenem Portal | Benouarets DigITal, HMA Bau |
| Endkunde | Kunde eines Mandanten | HMA Bau bei Benouarets DigITal |
| Organisation | Endkunde mit B2B-Kontext | HMA Bau |
| Privatkunde | Endkunde ohne Organisation | Eine Privatperson |
| Kontakt | Person bei einem Endkunden | Herr Muster, Herr Otto |
| Nutzer | Globale Login-Identität | Kann Mitglied und Kontakt zugleich sein |

### Nicht im Umfang (vorerst)

- UStVA, ELSTER-Übermittlung und Kassenbuch (die EÜR samt Anlagenverzeichnis ist seit 2026-12-18 im Umfang, siehe ROADMAP M26)
- Lohnabrechnung
- Eigener Vertrauensdienst für qualifizierte Signaturen
- Eigene Zahlungsabwicklung (kein Halten von Kundengeldern)

## 2. Features

### Vom Auftraggeber vorgegeben [F]

| Bereich | Inhalt |
|---|---|
| Portal | Subdomain, eigene Domain, Verwaltung unter `manduo.app` |
| Abrechnung | Auftrags- und Rechnungsmanagement, nativ oder per sevDesk |
| Kunden | Stammdaten, Organisationen und Privatkunden |
| Dokumente | Dokumentenverwaltung und Shared Files |
| Unterschrift | Verträge und andere Dokumente |
| Kommunikation | Zentrale Nachrichten in beide Richtungen, Echtzeit-Chat |
| Support | Tickets für Supportanfragen und Fehler |
| Mitarbeiter | Kunden-Admins verwalten Zugänge ihrer Mitarbeiter |
| Freigaben | Freigabeberechtigte und Betragsgrenzen |
| Zahlung | Stripe oder Mollie |
| Identität | SAML/OIDC für Mandanten, nicht für Endkunden; über opngw |
| RBAC | Über opngw, siehe Aufteilung in §6 |
| API | Automatisierung mit n8n, anderen Tools und Custom-Lösungen |
| Integrationen | sevDesk, clockin, Twenty CRM und weitere |

### Ergänzungen [V]

**MVP:** Angebote, Audit-Log, Benachrichtigungen, Einladungen, White-Label, Onboarding und Import,
DSGVO-Funktionen, E-Rechnung und GoBD-konformes Archiv.

**Danach:** SaaS-Tarife und Limits, Aufgaben an Endkunden, Projektstatus, Abnahmeprotokolle, Mahnwesen,
SEPA, Verträge und Abos, Servicekatalog, Formular-Builder, SLA, E-Mail-zu-Ticket, Terminbuchung,
Custom Fields, interne Notizen, globale Suche, DATEV-Export, Automationen.

**Später:** KI-Funktionen (abschaltbar), Wissensdatenbank, Statusseite, Anlagen und Wartung, PWA,
Mehrsprachigkeit, CSAT/NPS, Integrations-Marktplatz, n8n-Community-Node, MCP-Server, Partnermodell.

## 3. Kundenmodell

**[F]** Ein Endkunde mit Firma ist B2B, ohne Firma Privatkunde.

**[V]** „Firma" wird technisch als **Organisation** modelliert. So fallen auch Freiberufler,
Einzelunternehmen, Vereine und Behörden darunter, die keinen klassischen Firmennamen haben.

```mermaid
erDiagram
    NUTZER ||--o{ MITGLIEDSCHAFT : hat
    MANDANT ||--o{ MITGLIEDSCHAFT : hat
    MANDANT ||--o{ ENDKUNDE : betreut
    ENDKUNDE ||--o{ KONTAKT : hat
    NUTZER |o--o{ KONTAKT : "meldet sich an als"
    ENDKUNDE }o--o| MANDANT : "optional verknuepft mit"
    ENDKUNDE ||--o{ FREIGABEREGEL : definiert
    ENDKUNDE ||--o{ ANGEBOT : erhaelt
    ANGEBOT ||--o{ FREIGABE : benoetigt
    ANGEBOT ||--o| AUFTRAG : "wird zu"
    AUFTRAG ||--o{ RECHNUNG : erzeugt
    RECHNUNG ||--o{ ZAHLUNG : erhaelt
```

- Ein Nutzer kann Mitglied mehrerer Mandanten und Kontakt mehrerer Endkunden sein.
- Dieselbe Person kann bei HMA arbeiten und unabhängig davon Privatkunde sein.
- Die optionale Verknüpfung Endkunde → Mandant gewährt **keinen** Datenzugriff und muss von beiden
  Seiten bestätigt werden.
- Der Kundentyp wird **je Beleg eingefroren**. Er ist pro Vorgang übersteuerbar, da rechtlich der Zweck
  des Geschäfts zählt.

| | Organisation | Privatkunde |
|---|---|---|
| Preisanzeige | Standardmäßig netto | Brutto |
| Rechnung | XRechnung/ZUGFeRD; Behörden mit Leitweg-ID, soweit erforderlich | PDF, ZUGFeRD optional |
| Mitarbeiter und Freigaben | Ja | Nein |
| USt-IdNr. und Reverse Charge | Ja | Nein |
| Widerrufsfunktion | Nein | Wenn ein Widerrufsrecht besteht |
| Mahnpauschale (§ 288 Abs. 5 BGB) | Möglich | Nein |

## 4. Abrechnung: Manduo oder sevDesk

**[F]** Rechnungen können per Sync in sevDesk entstehen und sind danach in Manduo verfügbar.
Alternativ funktioniert Manduo vollständig ohne sevDesk. Bei Führung durch sevDesk ist die jeweilige
Funktion in Manduo deaktiviert.

### 4.1 Führung je Funktionsblock [V]

| Block | Führung | Im sevDesk-Modus |
|---|---|---|
| Rechnungen, Storno, Gutschriften, Nummern, Mahnungen, Zahlungsstatus | Manduo **oder** sevDesk | Manduo beauftragt, zeigt an, archiviert Kopie |
| Eingangsbelege, Banking, Auswertungen | Manduo (später) **oder** sevDesk | In Manduo ausgeblendet |
| Artikel und Preise | Manduo **oder** sevDesk | Schreibgeschützt |
| Kundenstamm | Manduo **oder** sevDesk | Schreibgeschützt, Anlage neuer Firmen und Ansprechpartner bleibt möglich |
| Angebote und Aufträge | Manduo | Bleiben wegen Freigabe und Unterschrift |
| Portal, Tickets, Dokumente, Online-Zahlung | Manduo | Zahlungen werden an sevDesk gemeldet |

Ein Block ist unteilbar: Rechnung und Storno können nie in verschiedenen Systemen laufen.

### 4.2 Regeln

1. Die Sperre gilt **serverseitig** für Oberfläche, API und Automationen (`409 billing_managed_externally`).
2. Jede Rechnung speichert unveränderlich ihr ausstellendes System.
3. Ein Wechsel erfolgt zum Stichtag: Entwürfe klären, neuer Nummernkreis. Altrechnungen inklusive
   Storno und Mahnung werden im Ursprungssystem abgeschlossen.
4. Aufträge gehen über Outbox und externe Referenz an sevDesk. Nach einem Timeout wird **zuerst gesucht**,
   dann gegebenenfalls neu angelegt.
5. Fällt sevDesk aus, bleibt der Status „Übertragung ausstehend". Manduo stellt nie ersatzweise aus.
6. Abgleich per Polling, zusätzlich Webhooks, falls verfügbar. Direkt in sevDesk erstellte Rechnungen
   werden importiert.
7. PDF und XML werden in Manduo kopiert und per Hash abgelegt.
8. Online-Zahlungen laufen in sevDesk über ein Verrechnungskonto inklusive Gebühren. Die spätere
   Sammelauszahlung darf nicht erneut als Zahlung gelten.
9. Manduo berechnet die Steuer als Vorschau. Weicht sevDesk ab, stoppt der Vorgang.

10. Beim Einrichten werden **alle** Geschäftsdaten des Mandanten gelöscht, nur sevDesk-Daten bleiben **[F]**. Das wird
    durch Eingabe des Mandantennamens bestätigt und geschieht in derselben Transaktion wie der erste Import.

11. Solange sevDesk führt, sind nur dessen Inhalte sichtbar, auch im Portal und über die API. Übriges bleibt
    gespeichert und erscheint nach dem Trennen wieder. Die Oberfläche unterscheidet nicht nach Herkunft **[F]**.

### 4.3 Sync-Zustände

```mermaid
stateDiagram-v2
    [*] --> Entwurf
    Entwurf --> Ausstehend: ausstellen
    Ausstehend --> Synchron: bestätigt
    Ausstehend --> Fehler: abgelehnt
    Fehler --> Ausstehend: erneut
    Synchron --> Konflikt: Abweichung
    Konflikt --> Synchron: geklärt
```

### 4.4 Übernommene sevDesk-Funktionen [V]

| Stufe | Funktionen |
|---|---|
| 1 | Angebote, Aufträge, Rechnungen, Storno, Gutschriften, Artikel, Nummernkreise, Vorlagen, E-Rechnung, offene Posten |
| 2 | Mahnungen, wiederkehrende, Abschlags- und Schlussrechnungen, Lieferscheine, SEPA, DATEV-Export |
| 3 | Eingangsbelege mit OCR, E-Rechnungsempfang, Banking und Zahlungsabgleich, Auswertungen |
| Nein | UStVA/ELSTER, Kassenbuch (EÜR und Anlagen baut Manduo selbst, M26) |

### 4.5 sevDesk-Spike

Geprüft am 2026-11-24 gegen die [offizielle OpenAPI](https://api.sevdesk.de/openapi.yaml) und lesend gegen ein Konto:

- Kontakte erfordern `depth=1`, sonst fehlen Personen. Listen sind seitenweise lesbar (`countAll`).
- `getPdf` nur mit `preventSendBy=true`; ohne den Parameter kann die Rechnung als versendet gelten.
- Einen dokumentierten Änderungsfilter oder Webhooks enthält die OpenAPI nicht. Deshalb vollständiger Abgleich alle 15 Minuten.
- Stornorechnungen verweisen über `origin` auf das Original. Steuerregel 11 ist § 19 UStG.
- Rechnungen werden nur gelesen. Bei Angeboten (AN) setzt Manduo ausschließlich den Status auf angenommen oder
  abgelehnt. Freigabe und Annahme gelten für genau einen Inhalt; vor dem Schreiben wird er in sevDesk erneut geprüft,
  danach der Status. Ist das Angebot dort nicht mehr offen oder geändert, schreibt Manduo nichts.
- Auftragsbestätigungen und Lieferscheine werden noch nicht übernommen. Stammdaten führt sevDesk; in Manduo entstehen nur neue Firmen und
  Ansprechpartner, die über eine Outbox sofort nach sevDesk gehen. Eine Markierung in der Beschreibung
  verhindert Dubletten nach einem Abbruch. Portalrolle und Zugang bleiben in Manduo.

Vor dem schreibenden Teil noch zu prüfen:

- [ ] Steuerregeln und Abbildung aller Fälle aus §5
- [ ] E-Rechnung: Erzeugung, Pflichtfelder, XML-Abruf
- [ ] Rechnung anlegen, festschreiben, stornieren; Zahlung buchen
- [ ] Mögliche Idempotenz über externe Referenz
- [ ] Webhooks oder Änderungsfilter (Quellenlage unklar)
- [ ] Rate Limits, Tarifvoraussetzungen, Token-Rechte, Testzugang

Hinweise: [E-Rechnung per API, sevDesk 2024](https://tech.sevdesk.com/api_news/posts/2024_11_15-einvoice_changes/),
[Methodenliste eines Community-SDK](https://github.com/j-mastr/sevdesk-php-sdk/blob/HEAD/docs/Api/InvoiceApi.md)

## 5. Deutsches Steuerrecht

**[F]** Manduo berücksichtigt deutsches Steuerrecht. **[V]** Dafür gibt es eine versionierte
Steuer-Engine mit Gültigkeitszeiträumen. Beträge werden als Ganzzahl in Cent oder exakte Dezimalzahl
geführt, nie als Gleitkommazahl.

- Pflichtangaben (§§ 14, 14a UStG), Kleinbetragsrechnung (§ 33 UStDV), Leistungsdatum/-zeitraum
- 19 %, 7 %, 0 %, Steuerbefreiungen, Kleinunternehmer (§ 19 UStG)
- Reverse Charge (§ 13b UStG) inklusive Bauleistungen und Nachweisen
- Bauabzugsteuer und Freistellungsbescheinigung (§§ 48 ff. EStG)
- Innergemeinschaftliche Umsätze, OSS, Drittland, USt-IdNr.-Prüfung mit Protokoll
- Anzahlungs-, Teil- und Schlussrechnungen mit Abzug bereits berechneter Steuer
- Storno, Korrektur, Skonto, Soll- und Ist-Versteuerung

### E-Rechnung

- Empfang im inländischen B2B ist seit 2025 verpflichtend.
- Ausstellung: ab 01.01.2027 bei Vorjahresumsatz über 800.000 €, ab 01.01.2028 grundsätzlich für alle
  inländischen B2B-Umsätze. Ausnahmen, etwa für Kleinunternehmer und Kleinbeträge, sind abzubilden.
- Jede Datei wird vor Versand gegen EN 16931 und die jeweiligen Profilregeln validiert.

Quellen: [DATEV](https://www.datev.de/web/de/unternehmen/loesungen/themen-im-fokus/aktuelle-themen-fuer-unternehmen/e-rechnung-ab-2027),
[Sage](https://www.sage.com/de-de/blog/e-rechnung-pflicht-2027/),
[Haufe](https://www.haufe.de/wissen/finance/e-rechnung)

### GoBD und Archiv

- Festschreibung, Storno statt Löschung, lückenlos nachvollziehbare Nummern
- Aufbewahrung des Originalformats; Fristen konfigurierbar (Rechnungen: 8 Jahre, zu bestätigen)
- Prüferexport, Änderungsprotokoll, Verfahrensdokumentation
- Aufbewahrungspflicht geht automatischer DSGVO-Löschung vor

### B2C

Bei online geschlossenen widerrufbaren Verträgen ist seit 19.06.2026 eine elektronische
Widerrufsfunktion vorgeschrieben. Geplant: zweistufiger Ablauf mit Eingangsbestätigung.
Barrierefreiheit wird mit WCAG 2.2 AA angestrebt; die Anwendbarkeit des BFSG ist zu prüfen.
Bestell- und Kündigungsfunktionen sind ebenfalls zu prüfen.

Quellen: [IHK Braunschweig](https://www.ihk.de/braunschweig/beratung-und-service/rechtsthemen/wirtschaftsrecht-von-a-bis-z/internet-und-recht2/widerrufs-button-verpflichtend-seit-juni-2026-7103310),
[IHK Bayreuth](https://www.ihk.de/bayreuth/hauptnavigation/service/recht/allgemeine-rechtsthemen/widerrufsbutton-wird-pflicht-fuer-online-vertraege-7080416)

**Qualitätstor:** Ein vom Steuerberater abgenommener Katalog aus Eingaben und erwarteten Belegen läuft
als automatisierter Test.

## 6. Identität und Rechte mit opngw

**[F]** Login, SSO und RBAC laufen über opngw. Es authentifiziert als API-Gateway auch alle geschützten API-Anfragen. **[V]** Aufteilung:

| opngw | Manduo |
|---|---|
| Anmeldung, MFA, Passkeys, Sitzungen | Mandant, Kontakt und Endkundenbeziehung |
| SAML/OIDC, SCIM | Einladungen und fachliche Zuordnung |
| Rollen und Berechtigungen im Token, Prüfung an Routen | Prüfung am konkreten Objekt |
| API-Keys, Scopes, Rate Limits | Betragsgrenzen und Freigaben |

### Rollen (Startpunkt)

- **Mandant:** Inhaber, Admin, Buchhaltung, Vertrieb, Support, Nur Lesen
- **Endkunde:** Admin, Mitarbeiter, Freigeber, Buchhaltung, Nur Lesen
- **Betreiber:** Support und Admin; Zugriff auf Mandantendaten nur zeitlich begrenzt, freigegeben und protokolliert

### Abhängigkeiten von opngw

Stand laut `opngw/ROADMAP.md` vom 2026-11-24:

| Bedarf | opngw | Stand | Folge für Manduo |
|---|---|---|---|
| JWT/OIDC, API-Keys, signierter Header | M3 | 🟢 fertig | Sofort nutzbar |
| WebSockets, Rate Limits, WAF | M5/M7 | 🟢 laut Doku vorhanden | Für Chat und API prüfen |
| Wildcard-Zertifikate (DNS-01) | M4 | 🟢 fertig | Für `*.manduo.app` |
| Eigene Domains automatisiert per API | – | ❓ prüfen | Spike; eventuell Erweiterung |
| Nutzerverzeichnis, Organisationen, App-RBAC | M17 | ⚪ offen | **Blockiert den Endkunden-Login** |
| SAML/OIDC/SCIM für Anwendungen | M20 | ⚪ offen | **Blockiert Mandanten-SSO** |
| Hosting | M18 | ⚪ offen | Zunächst Docker als Target hinter opngw |

M9 von opngw ist SSO für die **opngw-Konsole** und ersetzt M20 nicht.

**[V] Vorgehen:** Manduo spricht ausschließlich OIDC. Bis M17 nutzt es übergangsweise einen
selbst gehosteten Standard-IdP, dessen Tokens opngw bereits prüfen kann. Alternativ wird M17 in opngw
vorgezogen **[O]**. Für die Migration wird die Identität als `(issuer, subject)` mit interner Nutzer-ID
gespeichert, nie über die E-Mail allein zusammengeführt.

### Lokale Entwicklung [F]

Verwaltung und Kundenportal nutzen opngw per OIDC. Für isolierte Tests steht weiterhin die
Entwicklungsidentität zur Verfügung. Die API akzeptiert sie nur bei ausdrücklicher Konfiguration mit
`MANDUO_ENV=development`, `MANDUO_AUTH=dev` und einer Loopback-Adresse.

### Regeln für den Identity-Header

- Signatur, `aud`, `exp` und Schlüssel bei **jeder** Anfrage prüfen; nur opngw darf Targets erreichen.
- `tenant` im Header ist der **opngw-Mandant**, nicht der Manduo-Mandant.
- Der Header enthält keine E-Mail-Adresse. Der OAuth-Aussteller steht in `issuer`. Manduo ordnet
  `(issuer, sub)` einem internen Nutzer zu und prüft Rollen, Mandantenzugehörigkeit und Objektzugriff.
- Ein Manduo-Mandant kann an `(issuer, organization)` aus dem verifizierten Gateway-Header gebunden
  werden. Mehrere Organisationen stehen in der Verwaltung zur Wahl. Ein Portal fordert die
  Organisation seines Mandanten an. Kunden und Kontakte bleiben fachliche Zuordnungen in Manduo.
- Ein API-Key wird serverseitig genau einem Manduo-Mandanten zugeordnet (`key_id`).
  Erforderlich ist eine Key-Verwaltung per opngw-API.

### Login auf eigenen Domains [V]

Anmeldung zentral unter `id.manduo.app`. Die Rückkehr zum Portal erfolgt mit einmaligem, kurzlebigem,
an Host und Browser gebundenem Code. Es werden nur verifizierte Domains akzeptiert, danach gilt eine
Host-only-Sitzung.

## 7. Domains

| Host | Zweck |
|---|---|
| `manduo.app` | Verwaltung **[F]** |
| `<slug>.manduo.app` | Portal **[F]** |
| Eigene Domain | Portal per CNAME **[F]**; für Apex-Domains Lösung prüfen |
| `api.manduo.app`, `id.manduo.app` | API und Login **[V]** |
| Separate Domain | Nutzerdateien **[O]** |

- Reservierte Slugs: `api`, `id`, `www`, `admin`, `mail`, `status`, `docs`, `cdn` usw.
- Eigene Domain: TXT-Prüfung → DNS-Prüfung → Zertifikat → aktiv; regelmäßige Nachprüfung
- Host → Mandant nur über verifizierte Einträge; unbekannte Hosts werden abgelehnt
- Freigewordene Slugs bleiben gesperrt, entfernte Domains werden sofort deaktiviert
- Cookies mit `__Host-` und ohne `Domain`; CSRF-Schutz mit exakter Origin-Prüfung, da Portale
  untereinander same-site sind
- Kein Kunden-JavaScript; White-Label nur über geprüfte Einstellungen

## 8. Freigaben

**[F]** Kunden ernennen Freigabeberechtigte. Beispiel: HMA verlangt ab 250 € die Freigabe durch Herrn Muster.

**[V]** Generische Engine, zuerst für Angebote, später für Bestellungen, Dokumente und Rechnungen:

- Bedingungen: Betrag (netto/brutto), Kostenstelle, Kategorie, Anforderer
- „Ab 250 €" schließt 250,00 € ein; für Organisationen wird standardmäßig netto geprüft, je Kunde einstellbar
- Auswahl optionaler Positionen gehört zur Freigabe
- Ein- und mehrstufig, einer/alle, Vertretung, Frist, Eskalation, Budgets
- Niemand gibt die eigene Anfrage frei; Ausnahmen müssen explizit erlaubt sein
- Schutz vor Stückelung durch Summen je Zeitraum oder Auftrag
- Jede Freigabe gilt für genau eine Version (Hash); Änderungen machen sie ungültig
- Annahme, Unterschrift und API prüfen die Freigabe atomar
- Entscheidungen sind unveränderlich und im Audit-Log

## 8a. Projekte und Zeiten

- **[F]** Aus einem angenommenen Angebot entsteht ein Projekt. Zeiten werden genau erfasst.
- **[F]** Kunden sehen Zeiten nur bei Stundenabrechnung und nur auf 15 Minuten gerundet, bei Festpreis nie.
- **[F]** Gerundet wird je Eintrag auf die angefangene Viertelstunde, also immer auf: 4 Minuten werden 15.
- **[F]** Stundensatz: Projekt vor Kunde (Sonderstundensatz) vor zentraler Einstellung. Er gilt für noch nicht abgerechnete Zeiten.
- Rechnungsentwürfe entstehen nur auf Klick, in sevDesk und nie versendet. Zeiten werden zu einer Position mit
  Leistungsnachweis und danach gesperrt; wird der Entwurf abgelehnt oder in sevDesk gelöscht, werden sie frei.
  Die Steuerregel kommt aus der letzten Rechnung; unbekannte Regeln verhindern den Entwurf.
- Beginn und Ende verlassen die Verwaltung nicht; Festpreiszeiten sperrt zusätzlich die Datenbank.

## 9. Dokumente und Unterschrift

- Versionen, Ordner, Freigaben, Aufbewahrung, Virenscan, signierte kurzlebige Links
- Sichtbarkeit: intern, gesamter Endkunde, einzelne Kontakte
- **Einfache Signatur** in Manduo: Dokument-Hash, Identität, Zeit, Zustimmung, Protokoll
- **Fortgeschritten/qualifiziert** über eIDAS-Anbieter. Gesetzliche Schriftform kann elektronisch
  grundsätzlich nur die qualifizierte Signatur ersetzen.
- Adapter-Schnittstelle, damit ein eigener Dienst wie opnsig angebunden werden kann **[O]**

## 10. Kommunikation

- Ein gemeinsames Modell aus Vorgang, Teilnehmern und Nachrichten für Direktnachricht, Ticket und Chat
- Vorgänge können an Auftrag, Rechnung oder Dokument hängen
- Tickets: Support/Fehler, Status, Priorität, Zuständigkeit, SLA
- Echtzeit per WebSocket; die Datenbank ist maßgeblich, verpasste Nachrichten werden nachgeladen
- Interne Notizen technisch getrennt von öffentlichen Nachrichten
- E-Mail, In-App, WhatsApp (§10a), später Push; Einstellungen pro Nutzer

## 10a. Kanal: WhatsApp Business [V]

> Stand: nur beschrieben, noch nicht umgesetzt (ROADMAP M21). Preise und Regeln von Meta mit Stand
> 2026-12-15; vor der Umsetzung gegen die aktuelle Preisliste prüfen.

Endkunden schreiben dem Mandanten per WhatsApp, Mitarbeiter antworten aus dem Ticket oder Chat in
Manduo. Benachrichtigungen (Freigabe, Rechnung, Ticket-Antwort) können zusätzlich per WhatsApp gehen.

### Entscheidung: offizielle Cloud API direkt bei Meta [V]

| Option | Bewertung |
|---|---|
| **Meta Cloud API direkt, Manduo als Tech Provider** | **gewählt:** kein Aufschlag, kein zusätzlicher Auftragsverarbeiter, Local Storage in DE |
| BSP mit Sitz in der EU (z. B. 360dialog) | Fallback, falls Tech-Provider-Prüfung scheitert; Monatsgebühr je Plattform und Nummer |
| Open-Source-Gateways (Evolution API, WAHA, Baileys, whatsmeow) | **ausgeschlossen:** emulieren WhatsApp Web, verstoßen gegen die WhatsApp-Bedingungen, Sperrrisiko für die Nummer des Mandanten, kein AVV mit Meta |

Der Adapter kapselt die Cloud API so, dass ein Wechsel zu einem BSP (gleiche Graph-API-Struktur)
ohne Umbau der Fachlogik möglich bleibt.

### Mandantenmodell

- Manduo ist bei Meta als **Tech Provider** registriert (Unternehmensverifizierung, App-Prüfung für
  `whatsapp_business_management` und `whatsapp_business_messaging`).
- Jeder Mandant verbindet sein **eigenes** WhatsApp-Business-Konto (WABA) und seine Nummer per
  **Embedded Signup v4** (v2 entfällt am 15.10.2026). Manduo tauscht den Code gegen ein
  Business-Token je Mandant; das Token wird wie andere Integrationszugänge verschlüsselt gespeichert.
- Bei der Registrierung jeder Nummer wird **Local Storage** mit `data_localization_region = DE`
  gesetzt. Die Region ist danach nicht mehr änderbar. Local Storage betrifft ruhende Daten;
  während der Verarbeitung (bis 60 Minuten) kann Meta Inhalte außerhalb der EU halten.
- Der Mandant hinterlegt seine **eigene Zahlungsmethode bei Meta**. Manduo trägt kein
  Nachrichtenkostenrisiko und rechnet keine Meta-Gebühren weiter.

### Kosten (Meta-Preisliste ab 01.10.2026, Empfänger in DE, netto)

| Nachricht | Preis |
|---|---|
| Service (freie Antwort im 24-Stunden-Fenster) | erste 1.000 je Nummer und Monat frei, danach kostenpflichtig |
| Utility-Vorlage | ca. 0,0456 € |
| Authentifizierungs-Vorlage | ca. 0,0456 € |
| Marketing-Vorlage | ca. 0,1131 € (wird in Manduo nicht angeboten) |

Die Euro-Beträge stammen aus übereinstimmenden Drittquellen; maßgeblich ist die EUR-Preisliste
(CSV) auf Metas Preisseite. Ob Utility-Vorlagen innerhalb des offenen Fensters frei sind, ist
nicht bestätigt; Manduo kalkuliert Vorlagen deshalb immer als kostenpflichtig.

### Ablauf

```
Eingehend:  Meta-Webhook → opngw (öffentliche Route) → Signatur (X-Hub-Signature-256) → Deduplizierung
            → Kontakt über Telefonnummer/BSUID zuordnen → Nachricht im offenen Vorgang oder neues Ticket
Ausgehend:  Antwort im Ticket/Chat → Fenster offen? → freie Nachricht : Vorlage nötig
            → Outbox-Job → Cloud API → Statusupdates (sent/delivered/read/failed) per Webhook
```

- Wie E-Mail-zu-Ticket (`collab.CreateTicketFromMail`): unbekannte Absender landen als Anfrage in
  der Verwaltung und werden erst nach Zuordnung zu einem Kontakt im Portal sichtbar.
- Das 24-Stunden-Fenster wird je Kontakt und Nummer aus der letzten eingehenden Nachricht berechnet.
- Medien (Bilder, PDF, Sprachnachrichten) werden von Meta geladen, auf Viren geprüft und als Anhang
  im Vorgang gespeichert; Medien-URLs von Meta werden nie an den Browser weitergegeben.
- Kontaktschlüssel: Telefonnummer (E.164) **und** BSUID (geschäftsbezogene Nutzer-ID, kommt mit den
  WhatsApp-Benutzernamen 2026).

### Vorlagen und Benachrichtigungen

- Manduo liefert deutsche Utility-Vorlagen für die bestehenden Ereignisse (Angebot zur Freigabe,
  Freigabe erteilt/abgelehnt, Rechnung gestellt, Zahlung fällig, Ticket-Antwort) und reicht sie
  beim Verbinden im Namen des Mandanten zur Prüfung bei Meta ein; Status über Webhook.
- Kein Marketing über WhatsApp.
- WhatsApp ist pro Ereignis abwählbar; Standard bleibt E-Mail/In-App. Benachrichtigungen werden
  gebündelt (höchstens eine Sammelnachricht je Kontakt und Tag, außer Freigaben).

### Datenschutz

- **Opt-in je Kontakt** mit Zeitpunkt, Quelle und Text der Einwilligung; Widerruf per „STOP“ oder
  im Portal. Ohne Opt-in keine Vorlagen.
- Meta als Unterauftragsverarbeiter in AVV, TOM und Subunternehmerliste; Hinweis auf
  US-Konzern trotz Local Storage.
- Löschkonzept: Nachrichten folgen den Fristen des Vorgangs; Meta-seitige Daten nach Metas Fristen.

### Datenmodell (Entwurf)

| Tabelle | Inhalt |
|---|---|
| `whatsapp_accounts` | Mandant, WABA-ID, Phone-Number-ID, Anzeigename, Token (verschlüsselt), Region, Status, Qualitätsbewertung |
| `whatsapp_contacts` | Kontakt, E.164-Nummer, BSUID, Opt-in (Zeit, Quelle, Text), Opt-out, letzte eingehende Nachricht |
| `whatsapp_messages` | Meta-Message-ID (eindeutig), Richtung, Vorgang/Nachricht in Manduo, Art (Service/Vorlage), Status, Fehler |
| `whatsapp_templates` | Name, Sprache, Kategorie, Ereignis, Prüfstatus bei Meta |

## 11. Zahlungen und Abrechnung der SaaS

- Stripe Connect und Mollie Connect; Geld fließt direkt an den Mandanten
- Keine Kartendaten in Manduo
- Webhooks: Signatur beziehungsweise Rückfrage beim Anbieter, Deduplizierung, Reihenfolge-Unabhängigkeit
- Teilzahlung, Erstattung, Rückbuchung, Gebühren und Auszahlungen
- Keine Mahnung während einer laufenden Zahlung
- Manduos eigene Tarife sind ein **getrennter** Zahlungsfluss mit Limits und Feature-Flags

## 12. API und Integrationen

- REST unter `/v1`, OpenAPI als Vertrag; die Oberfläche nutzt dieselbe Fachlogik
- API-Keys mit Scopes je Mandant, OAuth später; Cursor-Pagination, Fehler nach RFC 9457
- `Idempotency-Key` für schreibende Vorgänge, ETags gegen verlorene Änderungen
- Signierte Webhooks mit Retry, Dead Letter, Wiederholung und Protokoll; Schutz vor SSRF
- Adaptervertrag: Verbinden, Mapping, Sync, Konflikte, Health, Trennen
- Reihenfolge: sevDesk → n8n → Twenty CRM → clockin; API-Möglichkeiten jeweils vorher prüfen

## 12a. Managed Service: Druckservice [V]

> Stand: nur beschrieben, noch nicht umgesetzt (ROADMAP M20). Manduo liefert den **Serverteil**.
> Das Druck-Gateway entsteht getrennt (eigenes Repository bzw. eigener Agent) gegen den unten
> beschriebenen Vertrag.

Der Mandant bietet seinen Endkunden einen Brief- und Druckservice an: Der Endkunde lädt im Portal
ein PDF hoch, Manduo berechnet Preis und Porto, ein Gateway beim Mandanten druckt auf einem
Netzwerkdrucker, Mitarbeiter kuvertieren und frankieren, Manduo rechnet ab.

```
Portal: PDF + Empfänger + Optionen → Preis → Auftrag → (Freigabe) → Warteschlange
  → Gateway holt Auftrag → Druck → Kuvertieren/Frankieren (Mitarbeiter) → „Aufgegeben“ → Rechnung
```

### Komponenten

| Teil | Aufgabe |
|---|---|
| Manduo API (`printing`) | Gateways, Drucker, Preise, Porto, Aufträge, Abrechnung, Gateway-Endpunkt |
| Druck-Gateway (separat) | Steht hinter Firewall/NAT beim Mandanten, baut **nur ausgehend** eine Verbindung zu Manduo auf, druckt per IPP/IPP Everywhere (Fallback Raw 9100), meldet Status |
| Verwaltung | Administration → Managed Services → **Druckservice**: Gateways koppeln, Drucker, Artikel/Preise, Porto, Druckaufträge |
| Portal | Managed Services → **Druckservice**: Auftrag anlegen, Preis sehen, Status verfolgen, stornieren |

### Gateway-Anbindung

- **Verbindung:** Das Gateway verbindet sich ausgehend per **gRPC (bidirektionaler Stream, HTTP/2,
  TLS)**; Fallback **WebSocket** (`wss://…/v1/print-gateway/ws`) mit denselben Nachrichten als JSON
  (Protobuf-JSON-Mapping). Keine eingehenden Ports beim Mandanten nötig.
- **Kopplung:** In der Verwaltung wird ein Gateway angelegt; Manduo zeigt einen einmaligen,
  kurzlebigen Kopplungscode (15 min). Das Gateway tauscht ihn gegen eigene Zugangsdaten
  (Gateway-ID + Geheimnis, nur als Hash gespeichert; später optional mTLS-Zertifikat).
  Widerruf und Rotation in der Verwaltung, jeder Vorgang im Audit-Log.
- **Vertrag:** `proto/manduo/printgateway/v1/gateway.proto` (im Repo, Änderungen nur
  abwärtskompatibel). **Umgesetzt** ist der WebSocket `wss://…/v1/print-gateway/ws`; die Druckdatei
  holt das Gateway per `GET /v1/print-gateway/jobs/{id}/file`, beides mit
  `Authorization: Bearer mpg_<gatewayId>_<secret>`. **gRPC** (`manduo.printgateway.v1.Gateway/Connect`)
  läuft mit derselben Sitzung auf einem eigenen Port (`MANDUO_PRINT_GRPC_LISTEN`, z. B. `:9443`),
  Anmeldung per Metadatum `authorization: Bearer mpg_…`; TLS übernimmt der vorgelagerte Proxy
  (HTTP/2 bis zur API). Je Gateway ist höchstens ein Auftrag zugleich
  in Arbeit; bei `JOB_STATE_FAILED`/`REJECTED` geht er zurück in die Warteschlange, nach drei
  Fehlversuchen bleibt er für die Verwaltung angehalten („erneut versuchen“ setzt zurück).

| Richtung | Nachricht | Inhalt |
|---|---|---|
| Gateway → Server | `Hello` | Gateway-Version, Hostname, unterstützte Protokolle, Drucker (`printer_id`, Name, URI, Farbe, Duplex, Papierformate, Fächer) |
| Gateway → Server | `Heartbeat` | alle 30 s; Druckerzustand, Toner-/Tintenstände, Papier, Fehler |
| Server → Gateway | `AssignJob` | `job_id`, `printer_id`, Download-URL der **Druckdatei mit Trennseite** (signiert, ≤ 60 s, Download-Origin), SHA-256, Seitenzahl, Optionen (Farbe, Duplex, Fach, Kopien) |
| Gateway → Server | `JobUpdate` | `accepted` → `printing` (Seitenfortschritt) → `printed` oder `failed` (Grund) |
| Server → Gateway | `CancelJob`, `Ping`, `Config` | Abbruch vor Druck, Lebenszeichen, Einstellungen |

- **Zustellung:** mindestens einmal; `job_id` ist der Idempotenzschlüssel. Das Gateway prüft den
  SHA-256 vor dem Druck und löscht die Datei danach. Nach einem Verbindungsabbruch gleicht der
  Server offene Aufträge mit dem Gateway ab (`Hello` enthält laufende `job_id`s).
- **Sicherheit:** Mandantentrennung per RLS; ein Gateway sieht nur Aufträge seines Mandanten und
  nur zugewiesene Dateien; Virenscan beim Hochladen; Druckdateien werden nach Abschluss und Frist
  (Standard 30 Tage) gelöscht.

### Ablauf eines Auftrags

1. **Portal:** PDF (A4) hochladen, Empfängeranschrift (DIN 5008, Prüfung der Fensterposition oder
   Anschrift aus dem Kundenstamm), Optionen: s/w oder Farbe, einseitig/beidseitig, Versandart
   (Brief, Einschreiben Einwurf, Einschreiben, Rückschein), gefaltet (DIN lang) oder ungefaltet (C4).
2. **Preis** wird live berechnet und angezeigt (siehe Paketbildung). Ab der Betragsgrenze aus der
   Freigaberegel des Kunden (§8) wartet der Brief im Status `approval`, bis ein Kunden-Admin oder
   eine freigabeberechtigte Person ihn freigibt (eigene nur mit Selbstfreigabe). Der Preis ist bis
   dahin reserviert; Ablehnung oder Storno erstatten ihn.
3. **Warteschlange:** Auftrag geht an das Standard-Gateway/-Drucker des Mandanten; Status im Portal.
   Status: `queued` (Warteschlange) → `printing` (wird gedruckt) → `printed` → `posted` (aufgegeben).
   **Stornieren** (Kunde oder Verwaltung) nur im Status `queued`, also bevor der Druck beginnt; das
   Guthaben wird erstattet. Ab `printing` ist der Auftrag gesperrt (409 `print_job_locked`).
   `failed` (mit Grund für den Kunden) ist bis vor dem Versand möglich und erstattet ebenfalls.
4. **Trennseite:** Vor jedem Brief druckt Manduo eine Trennseite mit Packliste (Auftragskennung,
   Kunde, Empfänger zum Abgleich mit dem Fenster, Umfang, Umschlag, Postformat, Porto,
   Zusatzleistung, Abhakfelder; schwarzer Randbalken für den Stapel). Bei beidseitigem Druck folgt
   eine leere Rückseite. Die Druckdatei (`GET /v1/print/jobs/{id}/print-file`) enthält Trennseite
   und Brief; das Gateway druckt genau diese Datei.
5. **Druck:** Gateway meldet `printed`.
6. **Kuvertieren und Frankieren** durch Mitarbeiter, in der Verwaltung als **„Aufgegeben“**
   markiert (Sammelaktion). Später optional Internetmarke/Frankiermaschine.
7. **Abrechnung über Guthaben:** Der Auftrag belastet beim Absenden das Druckguthaben des Kunden
   (siehe „Guthaben“). Stornierung bis zum Druck und Fehldrucke werden erstattet.

### Preise und Artikel („wie bei E-Mail“)

Unter Administration → Managed Services → Druckservice verknüpft der Mandant für jede Kostenart
einen **Artikel** (Preis, Steuersatz und Konto kommen aus dem Artikel, wie bei den Stalwart-Paketen):

| Kostenart | Bezug | Beispiel |
|---|---|---|
| Druck s/w | je bedruckte Seite | Tinte/Toner s/w |
| Druck Farbe | je bedruckte Seite | Tinte/Toner Farbe |
| Papier | je Blatt (mit g/m²) | Papier A4 80 g/m² |
| Umschlag | je Umschlag (mit Format, Gewicht) | DIN lang mit Fenster, C4 mit Fenster |
| Porto | je Postformat (aus Portotabelle) | Standardbrief, Kompaktbrief, Großbrief, Maxibrief |
| Zusatzleistung | je Sendung | Einschreiben Einwurf, Einschreiben, Rückschein |
| Rechnungsartikel | je Paketgröße | **Druckservice (S/K/G/M)** |

### Startpreise des Mandanten (Benouarets)

Die Preise stehen in den verknüpften Artikeln und sind je Mandant frei wählbar. Netto, ohne Umsatzsteuer:

| Kostenart | Einkauf | Verkauf | Bezug |
|---|---|---|---|
| Papier A4 | 24 € / 2.500 Blatt ≈ 0,01 € | **0,15 €** | je Blatt |
| Umschlag DIN lang | 30 € / 1.000 Stück = 0,03 € | **0,25–0,30 €** | je Umschlag |
| Tinte s/w | – | **0,05 €** | je bedruckte Seite |
| Tinte Farbe | – | **0,10 €** | je bedruckte Seite |
| Porto | laut Portotabelle | Portotabelle (ohne Aufschlag) | je Sendung |
| Umschlag C4 (ab Großbrief) | offen | offen | je Umschlag |

Tinte zählt **je Seite**, Papier **je Blatt**: Beidseitiger Druck halbiert das Papier, nicht die Tinte.

Beispiele mit Umschlag 0,25 €:

| Auftrag | Berechnung (netto) | Rechnungsposition |
|---|---|---|
| 3 Seiten s/w, einseitig (3 Blätter ≈ 20 g) | 3 × 0,05 + 3 × 0,15 + 0,25 + 0,95 Standardbrief | **Druckservice (S) 1,80 €** |
| 3 Seiten Farbe, einseitig | 3 × 0,10 + 3 × 0,15 + 0,25 + 0,95 | **Druckservice (S) 1,95 €** |
| 8 Seiten s/w, beidseitig (4 Blätter ≈ 25 g) | 8 × 0,05 + 4 × 0,15 + 0,25 + 1,10 Kompaktbrief | **Druckservice (K) 2,35 €** |
| 3 Seiten s/w als Einschreiben Einwurf | 1,80 + 2,35 | **Druckservice (S) 4,15 €** |

Mehr als ca. 9 Blätter passen nicht mehr in einen Kompaktbrief (50 g) und gehen ungefaltet im C4-Umschlag als Großbrief.
Dafür fehlt noch der Preis des C4-Umschlags.

### Guthaben (Pay-as-you-go) [F]

Der Druckservice wird **nicht je Auftrag abgerechnet**, sondern über ein Guthaben:

1. Der Mandant legt in der Administration **Guthabenpakete** an (z. B. „Druckguthaben 20 €“), jeweils
   mit verknüpftem Artikel (Preis, Steuersatz) und dem gutgeschriebenen Betrag (netto, erlaubt Bonus).
2. Kunden-Admins kaufen ein Paket auf dem **Marktplatz** im Portal. Manduo erstellt sofort die
   Rechnung über das Paket; bezahlt wird per hinterlegter Karte oder SEPA (7 Tage), wie bei den
   Mail-Paketen. Vor dem Kauf wird der genaue Betrag samt Steuer bestätigt; ändert er sich, schlägt
   der Kauf mit 409 fehl.
3. **Gutgeschrieben** wird, sobald die Rechnung bezahlt ist (bzw. sofort bei 0 €).
4. Jeder Druckauftrag **belastet** das Guthaben mit seinem Paketpreis (netto, wie die Artikelpreise).
   Reicht das Guthaben nicht, wird der Auftrag abgelehnt. Die Datenbank verhindert einen negativen
   Kontostand auch bei gleichzeitigen Aufträgen.
5. Jede Bewegung steht im **Kontoauszug** (Kauf, Auftrag, Erstattung, Korrektur) mit Stand danach;
   die Verwaltung kann mit Begründung korrigieren.

Die Rechnung zeigt damit das Guthabenpaket; die Positionen „Druckservice (S) – 3 Seiten …“ erscheinen
als Buchungstext im Kontoauszug.

**Umsatzsteuer [O]:** Guthaben, das nur für den Druckservice des Mandanten einlösbar ist, ist
voraussichtlich ein **Einzweck-Gutschein** (§ 3 Abs. 14 UStG): versteuert wird beim Verkauf, die
Einlösung ist nicht erneut steuerbar. Das Guthaben wird deshalb netto geführt. Vor dem Start mit der
Steuerberatung bestätigen (auch Verfall/Erstattung von Restguthaben).

### Paketbildung

Der Server stellt jedes Paket selbst zusammen:

1. **Seiten** = Seiten des PDFs; **Blätter** = Seiten (einseitig) bzw. ⌈Seiten / 2⌉ (beidseitig).
2. **Gewicht** = Blätter × Papiergewicht (A4 = 0,06237 m² × g/m², bei 80 g/m² ≈ 5 g) + Umschlag.
3. **Umschlag:** DIN lang (gefaltet), solange Höhe und Gewicht in Kompaktbrief passen; sonst C4
   ungefaltet. Höhe = Blätter × Papierdicke (≈ 0,1 mm) × Faltlagen (DIN lang: 3).
4. **Postformat:** günstigstes Format, dessen Gewicht, Abmessungen und Höhe passen.
5. **Preis** = Druck (je Seite, s/w oder Farbe) + Papier (je Blatt) + Umschlag + Porto + Zusatzleistungen.
6. **Buchung:** genau **eine** Belastung des Guthabens mit dem Text der Paketgröße, z. B.
   **„Druckservice (S)“** mit Beschreibung „3 Seiten, Standardumschlag (DIN lang), inkl. Porto“ und dem
   Gesamtpreis. Die Einzelkosten bleiben intern im Auftrag gespeichert (Nachvollziehbarkeit, Marge).
   Paketgröße = Postformat: **S** Standardbrief, **K** Kompaktbrief, **G** Großbrief, **M** Maxibrief.

Beispiel (80 g/m², DIN-lang-Umschlag ≈ 5 g): 3 Blätter ≈ 20 g → Standardbrief; bis ca. 9 Blätter →
Kompaktbrief; mehr → C4-Umschlag und Großbrief (bis 500 g) bzw. Maxibrief (bis 1.000 g). Die
genauen Grenzen ergeben sich aus den gepflegten Gewichten.

### Porto Deutschland (Inland, Stand 2026)

Gepflegt als **datierte Portotabelle** (`gültig ab`), damit Preisänderungen ohne Codeänderung greifen.
Startwerte laut Deutscher Post:

| Format | Preis | Länge | Breite | Höhe | Gewicht |
|---|---|---|---|---|---|
| Standardbrief | 0,95 € | 14–23,5 cm | 9–12,5 cm | bis 0,5 cm | bis 20 g |
| Kompaktbrief | 1,10 € | 10–23,5 cm | 7–12,5 cm | bis 1 cm | bis 50 g |
| Großbrief | 1,80 € | 10–35,3 cm | 7–25 cm | bis 2 cm | bis 500 g |
| Maxibrief | 2,90 € | 10–35,3 cm | 7–25 cm | bis 5 cm | bis 1.000 g |

Zusatzleistungen (Aufpreis je Sendung): Einschreiben Einwurf 2,35 €, Einschreiben 2,65 €,
Einschreiben Rückschein 4,85 €. Prio, Nachnahme und Eigenhändig werden nicht mehr angeboten.

- Die Preise gelten seit 01.01.2025; die Price-Cap-Genehmigung der Bundesnetzagentur läuft bis
  31.12.2026. **Zum 01.01.2027 hat die Deutsche Post eine Erhöhung angekündigt** (vorbehaltlich
  Genehmigung) – vor dem Start von M20 die neuen Werte aus der offiziellen Preisliste übernehmen.
- Auslandsporto, Warensendung und Pakete sind vorerst nicht im Umfang.
- Quellen: [Deutsche Post – Briefe in Deutschland](https://www.deutschepost.de/de/b/briefe-in-deutschland.html),
  [Pressemitteilung Briefporto ab 01.01.2027](https://group.dhl.com/de/presse/pressemitteilungen/2026/deutsche-post-ag-passt-briefporto-und-produkte-zum-ersten-januar-2027-an.html)

**Umsatzsteuer [O]:** Porto der Deutschen Post ist als Universaldienst umsatzsteuerfrei. Frankiert
der Mandant selbst und verkauft Druck, Kuvertierung und Versand als einheitliche Leistung, teilt
das Porto als Nebenleistung voraussichtlich das Schicksal der Hauptleistung (19 %). Ein
durchlaufender Posten (§ 10 Abs. 1 S. 6 UStG) liegt nur vor, wenn im Namen und für Rechnung des
Kunden frankiert wird. Vor dem Start mit der Steuerberatung klären.

### Datenmodell (Entwurf)

| Tabelle | Inhalt |
|---|---|
| `print_gateways` | Name, Status, Geheimnis-Hash, Version, zuletzt gesehen, Kopplungscode (Hash, Ablauf) |
| `print_printers` | Gateway, Drucker-ID, Name, Fähigkeiten (Farbe, Duplex, Formate), Zustand, Standard |
| `print_settings` | Artikelzuordnung je Kostenart, Papiergewicht, Faltregeln, Abrechnungsrhythmus |
| `print_envelopes` | Format, Abmessungen, Gewicht, max. Blätter, Artikel |
| `postage_rates` | Format, Grenzen (Länge, Breite, Höhe, Gewicht), Preis, gültig ab |
| `print_jobs` | Kunde, Kontakt, Datei (Version, SHA-256), Seiten, Blätter, Optionen, Gewicht, Postformat, Kostenaufstellung (`jsonb`), Gesamtpreis, Status, Gateway/Drucker, Rechnungsposition |
| `print_job_events` | Statusverlauf mit Zeit, Quelle (Portal, Verwaltung, Gateway) und Fehlertext |
| `print_credit_packs` | Guthabenpakete: Name, Artikel, Guthaben (netto), aktiv |
| `print_credit_orders` | Käufe mit Rechnung und Status (`payment` → `credited`) |
| `print_credit_balances` | Kontostand je Kunde (nie negativ) |
| `print_credit_ledger` | Kontobewegungen (nur anfügen) mit Stand danach |

Alle Tabellen mit `tenant_id` und RLS; Endkunden sehen nur eigene Aufträge.

### API (Entwurf)

- Verwaltung: `GET|POST /v1/print/gateways`, `POST /v1/print/gateways/{id}/pairing-code`,
  `DELETE /v1/print/gateways/{id}`, `GET /v1/print/printers`, `GET|PUT /v1/print/settings`,
  `GET|PUT /v1/print/postage-rates`, `GET /v1/print/jobs`, `POST /v1/print/jobs/{id}/posted`,
  `POST /v1/print/jobs/{id}/retry`, `POST /v1/print/jobs/{id}/cancel`
- Guthaben (Verwaltung): `GET|POST /v1/print/credit-packs`, `PUT /v1/print/credit-packs/{id}`,
  `GET /v1/customers/{id}/print-credit`, `POST /v1/customers/{id}/print-credit/adjustments`
- Guthaben (Portal): `GET /v1/portal/print/credit`, `GET /v1/portal/print/credit/offers`,
  `POST /v1/portal/print/credit/preview`, `POST /v1/portal/print/credit/purchase`
- Portal: `POST /v1/portal/print/quote` (Preis ohne Auftrag), `POST /v1/portal/print/jobs`,
  `GET /v1/portal/print/jobs`, `POST /v1/portal/print/jobs/{id}/cancel`
- Gateway: `POST /v1/print-gateway/pair` (Kopplungscode → Zugangsdaten), gRPC-Dienst
  `manduo.printgateway.v1.Gateway/Connect` bzw. `wss://…/v1/print-gateway/ws`

## 13. Architektur [V]

Modularer Monolith mit getrenntem Worker, keine Microservices zum Start.

| Teil | Vorschlag |
|---|---|
| Web (Portal und Verwaltung) | **[F]** primär Next.js mit shadcn/ui; **[V]** TypeScript, Tailwind (wie opngw-Konsole) |
| API | **[F]** primär Go |
| Worker | **[V]** Go, gemeinsame Fachmodule mit der API |
| Daten | PostgreSQL mit Row-Level Security |
| Dateien | S3-kompatibel, EU |
| Jobs | PostgreSQL-basierte Queue mit Outbox |
| Betrieb | Docker hinter opngw |

### API [F]

- Die API wird primär in **Go** geschrieben und ist nur über **opngw** erreichbar.
- opngw authentifiziert alle geschützten Anfragen (OIDC-Token oder API-Key). Die Go-API verarbeitet keine Passwörter
  oder Zugangstokens der Nutzer, sondern prüft den signierten `X-Opngw-Identity`-Header (§6).
- opngw dokumentiert die Prüfung bisher für Rust, Node.js und Python. Manduo braucht einen eigenen
  **Go-Verifier** (Ed25519, JWKS-Cache, `aud`, `exp`, `typ`) mit Negativtests.
- Ausnahme sind ausdrücklich öffentliche opngw-Routen, etwa für Stripe- und Mollie-Webhooks. Dort prüft die
  Go-API die Echtheit nach den Regeln des Anbieters (§11).
- Die Autorisierung am Objekt bleibt in der Go-API.
- **[V]** Fachlogik liegt ausschließlich in der API. Next.js greift nicht direkt auf die Datenbank zu.
  Seine serverseitigen Aufrufe laufen ebenfalls über opngw. Der TypeScript-Client wird aus OpenAPI erzeugt.

### Frontend-Einrichtung [F]

Das Portal wird primär mit **Next.js** erstellt. Das Projekt wird mit der shadcn-CLI angelegt, danach
werden alle weiteren Komponenten hinzugefügt:

```bash
pnpm dlx shadcn@latest init
pnpm dlx shadcn@latest add --all
```

Der zweite Befehl läuft im Verzeichnis des angelegten Projekts. Komponenten werden über die CLI bezogen
und nicht von Hand nachgebaut.

Der Stil entspricht der **opngw-Konsole** [F]: Kumo-Tokens und -Komponenten (`@cloudflare/kumo`) unter shadcn/ui,
gleiche Seitenleiste mit Schnellsuche, Breadcrumb, Seitenkopf, Tabellen und Vollbild-Dialoge. Die angepassten
Dateien in `components/ui` stammen aus opngw und dürfen von der shadcn-CLI nicht überschrieben werden.

### Module und Abrechnungsschnittstelle

Module: `identity`, `tenants`, `customers`, `sales`, `approvals`, `billing`, `tax`, `payments`,
`documents`, `signatures`, `messaging`, `integrations`, `audit`, `notifications`, geplant `printing` (§12a)
und `whatsapp` (§10a).

```go
type BillingProvider interface {
	Capabilities() BillingCapabilities
	IssueInvoice(ctx context.Context, cmd IssueInvoice) (BillingResult, error)
	CancelInvoice(ctx context.Context, cmd CancelInvoice) (BillingResult, error)
	RecordPayment(ctx context.Context, cmd RecordPayment) (BillingResult, error)
	FetchInvoice(ctx context.Context, ref InvoiceRef) (InvoiceSnapshot, error)
	ListChanges(ctx context.Context, cursor string) (ChangePage, error)
}
```

Implementierungen: `ManduoBilling`, `SevDeskBilling`; später zum Beispiel Lexware Office.

### Sicherheit und Datenschutz

- Jede Fachtabelle mit `tenant_id`, RLS erzwungen, Anwendungsrolle ohne `BYPASSRLS`
- Tests gegen mandanten- **und** endkundenübergreifenden Zugriff für jeden Endpunkt
- Zugangsdaten von Integrationen verschlüsselt, Schlüssel getrennt gespeichert
- Append-only-Audit-Log mit Hash-Kette
- AVV, TOM, Subunternehmerliste, Export, Löschkonzept, EU-Hosting
- Backups mit regelmäßigem Wiederherstellungstest

## 14. Risiken

| Risiko | Maßnahme |
|---|---|
| opngw M17/M20 fehlen | OIDC-Abstraktion, Übergangs-IdP oder M17 vorziehen |
| Umfang zu groß | Vertikale Durchstiche, Pilot vor Ausbau |
| Steuerfehler | Testkatalog, Abnahme, versionierte Regeln |
| sevDesk-API reicht nicht | Früher Spike, Funktionen je Provider ausweisen |
| Doppelte Rechnungen/Zahlungen | Ein führendes System, Idempotenz, Abgleich |
| Datenleck zwischen Mandanten | RLS, Objektprüfung, automatisierte Tests |
| Domain-Takeover | Verifikation, Nachprüfung, Sperrfristen |
| E-Mail-Zustellbarkeit | Eigene Absenderdomain mit SPF, DKIM, DMARC |
| Druck-Gateway offline oder Fehldruck | Heartbeat, Wiederholung mit Idempotenz, Abrechnung erst nach „Aufgegeben“ |
| Portoänderung | Datierte Portotabelle statt fester Werte |
| WhatsApp-Nummer gesperrt oder Qualität „niedrig“ | Nur offizielle API, Opt-in, kein Marketing, Bündelung, Qualitätsbewertung überwachen |
| Meta ändert Preise oder Regeln | Kosten trägt der Mandant direkt bei Meta, Preise nicht fest einbauen, E-Mail bleibt Standard |

## 15. Offene Entscheidungen

| ID | Frage | Stand / Entscheidung |
|---|---|---|
| D1 | Restlicher Stack (Next.js, shadcn/ui und Go sind festgelegt): Datenbank, Queue, Go-Bibliotheken | **[F]** Entschieden & umgesetzt: PostgreSQL mit RLS, `pgx`, `goose`, `net/http`, transaktionale PostgreSQL-Outbox/Job-Queue (`outbox_jobs`, `webhooks`, `syncer`) |
| D2 | Wer stellt bis opngw M17 die Nutzer-Tokens aus? (Prüfung durch opngw ist festgelegt) | **[F]** Entschieden: strikte OIDC-Abstraktion über `opngw` (lokal über opngw-Verzeichnis „Manduo Dev“; produktiv opngw M17 bzw. Standard-OIDC-IdP mit `(issuer, sub)`-Bindung) |
| D3 | Freigabegrenze netto oder brutto | **[F]** Entschieden & umgesetzt: netto als Standard, je Kunde auf brutto umstellbar |
| D4 | Signaturanbieter und Rolle von opnsig | **[F]** Entschieden: einfache Signatur mit SHA-256-Siegel nativ in Manduo umgesetzt; fortgeschrittene/qualifizierte Signatur über Adapter (Pilot mit DocuSeal, offen für opnsig) |
| D5 | Stripe oder Mollie zuerst | **[F]** Entschieden & umgesetzt: beide Anbieter (Stripe Connect und Mollie) mit verschlüsselter Konfiguration und idempotenten Webhooks in M7 vorhanden; im Pilot wird ein Anbieter aktiviert |
| D6 | Domain für Nutzerdateien | **[F]** Entschieden & umgesetzt: separate Download-Origin (`cdn.manduo.app`, lokal `cdn.localhost`) ohne Manduo-Sitzung und mit kurzlebigen, versionsgebundenen Links (≤ 60 s) |
| D7 | Tarife und Limits | **[O]** Nach Pilot festlegen |
| D8 | Eingangsbelege/Banking selbst bauen | **[O]** Erst nach nachgewiesenem Bedarf |
| D9 | Lizenz: proprietär oder Open Source | **[O]** Vor Veröffentlichung entscheiden |
| D10 | Hosting und E-Mail-Anbieter | **[V]** EU-Anbieter |
| D11 | Druckservice: Abrechnung und Umsatzsteuer | **[F]** Guthaben (Pay-as-you-go) über den Marktplatz; **[O]** Einzweck-Gutschein und Porto steuerlich bestätigen (§12a) |
| D12 | WhatsApp: Meta direkt oder BSP | **[V]** Meta Cloud API direkt als Tech Provider mit Local Storage DE; Fallback 360dialog (§10a) |
