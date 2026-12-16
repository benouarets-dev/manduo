# Manduo-API in n8n

Die [OpenAPI-Beschreibung](../../api/openapi.yaml) enthält Routen, Eingaben und Fehlerschemas. In Manduo unter **Einstellungen → API & Sicherheit** legst du einen API-Schlüssel an. Wähle für dieses Beispiel **Lesen (GET)** und **Abrechnung lesen (GET)**. Kopiere den einmal angezeigten Schlüssel in die n8n-Zugangsdaten. Manduo bestimmt den Mandanten aus dem Schlüssel.

## Anfragen und bezahlte Rechnungen abrufen

1. Importiere [manduo-overview.json](manduo-overview.json) in n8n.
2. Stelle im Knoten **Manduo-URL** die Basisadresse der API ohne abschließenden Schrägstrich ein. Bei n8n auf demselben Rechner funktioniert lokal `http://localhost:8089`. In Docker verwende die vom Container erreichbare Hostadresse, beispielsweise `http://host.docker.internal:8089`. Im Betrieb verwende den HTTPS-Zugang, der Manduo-Bearer-Schlüssel an die API weiterleitet.
3. Lege in n8n unter **Header Auth** eine Zugangsdaten-Verbindung mit Headername `Authorization` und dem Wert `Bearer <dein Manduo-Schlüssel>` an. Wähle diese Verbindung in **Anfragen abrufen** und **Rechnungen abrufen** aus.
4. Starte den Workflow manuell und öffne die Ausgabe von **Übersicht ausgeben**.

Der Workflow liest je eine Seite mit 50 Anfragen und Rechnungen. Die Ausgabe enthält die Anfragen und die bezahlten regulären Rechnungen aus diesen beiden Seiten. `requestNextCursor` und `invoiceNextCursor` zeigen an, ob die jeweilige API-Liste weitere Seiten hat. Für die nächste Seite sende den passenden Wert als `cursor` an denselben Endpunkt. Für eine Zuordnung zu einer einzelnen Anfrage braucht es eine durchgängige Verknüpfung zur Rechnung. [n8n · HTTP Request](https://docs.n8n.io/integrations/builtin/core-nodes/n8n-nodes-base.httprequest)

Für schreibende Workflows erstelle einen eigenen Schlüssel mit den notwendigen Berechtigungen. Verwende für unterstützte POST-Aufrufe einen stabilen `Idempotency-Key` je Vorgang. Bei einer Wiederholung müssen Pfad und Eingabe identisch sein.

## Signierte Fachereignisse empfangen

Der Workflow [manduo-events.json](manduo-events.json) ist für eine isolierte, selbst gehostete n8n-Instanz vorgesehen. Er prüft HMAC-SHA256 am unveränderten HTTP-Body und gibt die Stufe des Geschäftsprozesses als JSON zurück. Er erfasst Anfrage, Angebotsannahme, Projektanlage, Rechnung und Vollzahlung.

1. Importiere und veröffentliche den Workflow. Seine Webhook-Adresse endet mit `/webhook/manduo-events`.
2. Lege unter **Einstellungen → Webhooks** einen Manduo-Webhook für diese Adresse an. Wähle **Anfrage eingegangen**, **Angebot angenommen**, **Projekt erstellt**, **Rechnung erstellt** und **Rechnung bezahlt**.
3. Setze auf der lokalen n8n-Instanz `MANDUO_WEBHOOK_SECRET` auf das einmal angezeigte Geheimnis. Für den Code-Knoten setze `NODE_FUNCTION_ALLOW_BUILTIN=crypto` und `N8N_BLOCK_ENV_ACCESS_IN_NODE=false`. Bei einem separaten Task Runner konfiguriere den Modulzugriff auch dort. Starte die Instanz anschließend neu. [n8n · Webhook-Knoten](https://docs.n8n.io/integrations/builtin/core-nodes/n8n-nodes-base.webhook/) · [n8n · Module im Code-Knoten](https://docs.n8n.io/hosting/configuration/configuration-examples/modules-in-code-node/)
4. Sende in Manduo einen **Test-Ping**. Das Zustellprotokoll unter `GET /v1/webhooks/{id}/deliveries` enthält Ergebnis, HTTP-Status und Anzahl der Versuche.

Manduo akzeptiert im Betrieb öffentliche HTTPS-Ziele. Eine lokale Entwicklungsinstanz kann HTTP-Adressen im lokalen Netz verwenden. Manduo folgt keinen Weiterleitungen.

Der Header `X-Manduo-Signature` hat das Format `t=<Unix-Sekunden>,v1=<Hex-Signatur>`. Die signierten Bytes bestehen aus dem Header-Zeitstempel, einem Punkt und dem unveränderten JSON-Body. Abgleiche mit `X-Manduo-Event` und `X-Manduo-Delivery` erfolgen nach der Signaturprüfung. Der Body enthält `event`, `tenantId`, `deliveryId`, `timestamp` und für Fachereignisse `objectType` und `objectId`. `invoice.created` meldet die native Ausstellung. `invoice.paid` meldet den Wechsel einer vorhandenen Rechnung auf vollständig bezahlt.

Manduo wertet HTTP 2xx als zugestellt. Fachereignisse werden bei Fehlern bis zu fünfmal wiederholt. Bei einem Prozessabbruch ist eine erneute Zustellung möglich. Verwende die signierte `deliveryId` als Schlüssel gegen doppelte Verarbeitung, bevor du externe Aktionen auslöst. Wiederholungen können die Empfangsreihenfolge verändern. Ein manueller Test-Ping wird einmal versendet.

## Community-Knoten `n8n-nodes-manduo`

Statt HTTP-Request-Knoten und eigener Signaturprüfung kannst du den Community-Knoten aus [packages/n8n-nodes-manduo](../../packages/n8n-nodes-manduo/README.md) verwenden. Installiere ihn in n8n unter **Einstellungen → Community Nodes** mit dem Paketnamen `n8n-nodes-manduo`. Der Knoten **Manduo** liest und schreibt Kunden, Ansprechpartner, Anfragen, Tickets, Projekte und Rechnungen und startet Automatisierungen. **Manduo Trigger** legt den Webhook für die gewählten Ereignisse selbst an, prüft `X-Manduo-Signature` und ignoriert doppelte Zustellungen anhand der `deliveryId`. Für den Trigger braucht der API-Schlüssel die Berechtigung Verwaltung.
