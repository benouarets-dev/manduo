# Offenes Datenmodell, Apps und Ansichten

Stand: 17. Dezember 2026 · Status: Schritte 1, 2 und 4 umgesetzt (Grundlage), Schritt 3 offen

Manduo wird anpassbar wie Twenty, modular wie Salesforce und bedienbar wie Notion. Jeder Betrieb ergänzt eigene Felder und Objekte, schaltet Funktionsbereiche als Apps zu oder ab und arbeitet in Ansichten. Die rechtssicheren Kernabläufe (Rechnung, Steuer, Archiv) bleiben dabei unverändert.

## Begriffe

| Begriff | Bedeutung | Beispiel |
|---|---|---|
| **Objekt** | eine Art von Datensatz | Kunde, Angebot, Rechnung, eigene „Servicechance“ |
| **Standardobjekt** | von Manduo geführt, mit festen Systemfeldern und Fachlogik | `customers`, `quotes`, `orders`, `invoices`, `projects`, `tickets`, `articles` |
| **Eigenes Objekt** | vom Mandanten definiert, heute über CRM-Pakete (`crm_tables`) | `service_deals` |
| **Feld** | eine Eigenschaft eines Objekts; Systemfelder sind fest, eigene Felder frei | „Branche“ (Auswahl) am Kunden |
| **App** | ein Funktionsbereich mit Objekten, Seiten und Navigation, je Mandant ein- und ausschaltbar | Verkauf, Finanzen, Kommunikation |
| **Ansicht** | gespeicherte Darstellung einer Objektliste | „Nach Status“ als Board, „Alle“ als Tabelle |

## Schritt 1: Eigene Felder auf Standardobjekten

**Datenmodell (Migration `00153_open_data_model`):**

- `object_fields (tenant_id, object, key, definition jsonb, position)`: Felddefinitionen je Mandant und Objekt.
- `object_values (tenant_id, object, record_id, values jsonb)`: Werte der eigenen Felder je Datensatz, getrennt von den Fachtabellen. So bleiben Rechnungen, Angebote und ihr Archiv unverändert, und eigene Felder kommen ohne Schemaänderung aus.
- Zeilensicherheit wie überall: nur Mitarbeiter des Mandanten. Das Kundenportal sieht eigene Felder noch nicht.

**Feldtypen:** Text, langer Text, Zahl, Betrag (Cent), Ja/Nein, Datum, Auswahl, Mehrfachauswahl, E-Mail, URL, Telefon, Relation (Ziel: Standardobjekt oder eigenes Objekt).

**Regeln:**

- Schlüssel `^[a-z][a-z0-9_]{0,47}$`, höchstens 50 eigene Felder je Objekt.
- Der Typ eines Feldes ist nach dem Anlegen fest; Name, Beschreibung, Pflicht und neue Auswahloptionen lassen sich ändern. Gelöschte Felder entfernen ihre Werte.
- Lesen und Schreiben der Werte folgt den Rechten des Objekts (zum Beispiel Rechnungen nur mit Abrechnungsrecht). Felder verwalten dürfen Inhaber und Admins.
- Werte werden beim Speichern geprüft (Typ, Optionen, Relationsziel vorhanden, Datensatz vorhanden).

**API (generisch, für Web, n8n, MCP und Assistent):**

| Methode und Pfad | Zweck |
|---|---|
| `GET /v1/objects` | alle Objekte mit ihren eigenen Feldern (Standard und eigene) |
| `POST /v1/objects/{object}/fields` | Feld anlegen |
| `PUT /v1/objects/{object}/fields/{key}` | Feld ändern |
| `DELETE /v1/objects/{object}/fields/{key}` | Feld samt Werten löschen |
| `GET /v1/objects/{object}/records/{id}/values` | Werte eines Datensatzes |
| `PATCH /v1/objects/{object}/records/{id}/values` | Werte zusammenführen; `null` leert ein Feld |

**Oberfläche:** Einstellungen → „Datenmodell“ verwaltet die Felder je Objekt. Auf den Detailseiten zeigt ein Eigenschaften-Panel wie in Notion die Felder als Zeilen mit Bezeichnung links und Wert rechts, direkt bearbeitbar.

## Schritt 2: Apps

- `tenant_apps (tenant_id, app, enabled)`, ohne Eintrag gilt eine App als eingeschaltet.
- Katalog im Code: **Verkauf** (Angebote, Aufträge, Projekte), **Finanzen** (Rechnungen, Ausgaben, Zahlungen, Auswertungen), **Artikel** (Artikel, Lager), **Kommunikation** (Tickets, Dokumente, Briefe, E-Mail-Protokoll), **CRM** (eigene Objekte), **Termine**, **Automatisierungen**. Übersicht, Kunden und Einstellungen sind immer da.
- `GET /v1/apps`, `PUT /v1/apps/{key}` (Inhaber und Admins).
- Ausgeschaltete Apps verschwinden aus Navigation und Suche. Ihre Seiten zeigen einen Hinweis mit dem Weg zum Einschalten. Die Daten bleiben erhalten.
- Folgeschritt: Die API lehnt Aufrufe ausgeschalteter Apps ab, und CRM-Pakete werden zu installierbaren Apps mit Objekten, Feldern, Ansichten und Automatisierungen (ein Manifest-Format für alles).

## Schritt 3: Eigene Objekte vereinheitlichen

- CRM-Tabellen werden zu eigenen Objekten im selben Katalog (`GET /v1/objects`), mit denselben Feldtypen und derselben Feldverwaltung.
- Standardobjekte und eigene Objekte teilen Relationen in beide Richtungen; die Detailseite zeigt verknüpfte Datensätze.
- Eigene Felder in Listen (Spalten), Filtern, Suche, Exporten, Automatisierungen (Bedingungen und Aktionen) und im KI-Assistenten.

## Schritt 4: Ansichten wie Notion

- `object_views (tenant_id, object, id, name, layout, config)` (Migration `00154`); Layouts: Tabelle, Board, Kalender (Zeitleiste folgt). `config` hält Gruppierung, Datumsfeld, Suche, Filter, Sortierung und ausgeblendete Eigenschaften.
- Web: `components/database/object-database.tsx` (Reiter, Werkzeugleiste, Darstellungen), `load.ts` (eigene Felder und gespeicherte Ansichten). Eingebaute Ansichten kommen von der Seite; die bisherigen Listen mit Zeilenaktionen bleiben als erster Reiter erhalten.
- Listen bekommen Ansichtsreiter („Nach Status“, „Alle“), eine Werkzeugleiste (Filter, Sortierung, Suche, Ansichtseinstellungen) und „Neu ▾“.
- Die heutigen gespeicherten Ansichten (`saved_views`) gehen darin auf.

## Grenzen

- Festgeschriebene Belege (ausgestellte Rechnungen) sind unveränderlich; eigene Felder daran sind Notizen, keine Belegbestandteile, und erscheinen nicht im PDF.
- Werte von Datensätzen, die gelöscht werden, bleiben bis zur nächsten Bereinigung liegen und sind nicht mehr erreichbar; ein Bereinigungsjob folgt.
