# Manduo-Monitoring

## Lokaler Stack

Die Entwicklungsstartskripte legen die Prometheus-Endpunkte für die API auf `127.0.0.1:9091/metrics` und für den Worker auf `127.0.0.1:9092/metrics`. Die Adressen lassen sich über `MANDUO_API_METRICS_LISTEN` und `MANDUO_WORKER_METRICS_LISTEN` ändern. Ein leerer Wert deaktiviert den jeweiligen Listener im Startskript.

Für einen manuellen Prozessstart setze `MANDUO_METRICS_LISTEN` je Prozess. Der Listener akzeptiert eine numerische Loopback-Adresse. Die Anwendungsadresse und das opngw-Routing bleiben getrennt. Ein Scraper auf demselben Host oder im selben Netzwerk-Namespace kann beide Endpunkte abfragen. [Prometheus · Go-Anwendungen instrumentieren](https://prometheus.io/docs/guides/go-application/)

Die HTTP-Prüfung läuft gegen den laufenden lokalen opngw-Stack:

```bash
set -a
source "$HOME/.config/opngw/manduo-dev.env"
source "$HOME/.config/opngw/manduo-gateway/manduo-gateway.env"
set +a
MANDUO_HEALTH_API_METRICS_URL=http://127.0.0.1:9091/metrics \
MANDUO_HEALTH_WORKER_METRICS_URL=http://127.0.0.1:9092/metrics \
  scripts/check-health.sh
```

Der Skriptstatus ist 1, sobald eine Prüfung abweicht. `MANDUO_HEALTH_API_URL` und `MANDUO_HEALTH_GATEWAY_URL` überschreiben die lokalen API- und Gateway-Ziele. Die Prüfung führt keine Anmeldung durch und legt keine Sitzungen an.

## Scrape-Ziele

Die [Prometheus-Konfiguration](prometheus/prometheus.yml) lädt die [Manduo-Regeln](prometheus/rules.yml) und fragt beide lokalen Endpunkte alle 15 Sekunden ab. Starte Prometheus auf dem Host, auf dem API und Worker laufen. Das Beispiel speichert Messwerte unter `.dev/prometheus`.

```bash
prometheus --config.file=docs/operations/prometheus/prometheus.yml \
  --web.listen-address=127.0.0.1:9090 --storage.tsdb.path=.dev/prometheus
curl -fsS http://127.0.0.1:9090/api/v1/alerts
```

| Signal | Auswertung |
| --- | --- |
| `manduo_http_requests_total` | Statuscodes pro Routenvorlage. Unbekannte URLs werden als `unmatched` zusammengefasst. |
| `manduo_http_request_duration_seconds` | Antwortzeit pro Routenvorlage. Bei SSE zeigt der Wert die Lebensdauer des Streams. SSE-Routen bei der Auswertung kurzer HTTP-Anfragen ausfiltern. |
| `manduo_http_requests_in_flight` | Laufende HTTP-Anfragen einschließlich offener Streams. |
| `manduo_worker_cycles_total` | Polls je Warteschlange mit Ergebnis `idle`, `worked` oder `error`. Ein leerer Poll ist ein normaler Zustand. |
| `manduo_worker_last_success_timestamp_seconds` | Letzter abgeschlossener Poll ohne Betriebsfehler. Der Wert ist vor dem ersten erfolgreichen Poll null. Bei langen sevDesk-Läufen bleibt er bis zum Ende des Polls unverändert. |
| `manduo_worker_jobs_total` | Gespeicherte Ergebnisse. sevDesk zählt `success` und `failed`. Webhooks zählen `delivered`, `retry` und `failed`. |
| `manduo_webhook_due` und `manduo_webhook_oldest_due_seconds` | Anzahl und Wartezeit fälliger Zustellungen aktiver Webhooks. Spätere Wiederholungen und laufende Leases sind ausgenommen. Bei mehreren Worker-Instanzen zeigen alle denselben Datenbankwert. |
| `manduo_webhook_backlog_query_success` | 1 bei erfolgreicher Abfrage. Bei 0 fehlen beide Rückstauwerte in diesem Scrape. |

## Alarmregeln

| Alarm | Startschwelle |
| --- | --- |
| `ManduoMetricsTargetDown` | Ein konfiguriertes API- oder Worker-Ziel ist eine Minute lang für Prometheus unerreichbar. |
| `ManduoAPIHighServerErrors` | Das Fünf-Minuten-Fenster enthält mindestens fünf 5xx-Antworten und mehr als 5 % Serverfehler. Der Zustand muss fünf Minuten bestehen. |
| `ManduoWebhookWorkerStalled` | Der letzte erfolgreiche Poll liegt mehr als eine Minute zurück. Der Zustand muss bei erreichbarem Scrape-Ziel zwei Minuten bestehen. |
| `ManduoWebhookBacklogQueryFailed` | Die Rückstauabfrage scheitert zwei Minuten lang bei erreichbarem Worker. |
| `ManduoWebhookBacklogStale` | Die älteste fällige Zustellung wartet mehr als zwei Minuten. Der Zustand muss zwei Minuten bestehen. Worker derselben Warteschlange erzeugen einen gemeinsamen Alarm. |
| `ManduoBackgroundJobsFailed` | In den letzten 20 Minuten wurde ein fehlgeschlagener sevDesk-Abgleich oder eine endgültig fehlgeschlagene Webhook-Zustellung registriert. |

Prometheus prüft die Regeln anhand der Metriken, während `scripts/check-health.sh` auch Web, OIDC, Gateway und PostgreSQL direkt abfragt. Für die Benachrichtigung im Betrieb braucht Prometheus unter `alerting.alertmanagers` das zuständige Alertmanager-Ziel. Alertmanager ordnet die Alarme den eingerichteten Empfängern zu. [Prometheus · Alarmregeln](https://prometheus.io/docs/prometheus/latest/configuration/alerting_rules/) · [Alertmanager · Konfiguration](https://prometheus.io/docs/alerting/latest/configuration/)

Konfiguration und [Regeltests](prometheus/rules.test.yml) lokal prüfen:

```bash
cd docs/operations/prometheus
promtool check config prometheus.yml
promtool test rules rules.test.yml
```

## Störung eingrenzen

- **API-Prozess antwortet, PostgreSQL-Prüfung schlägt fehl.** Mit `docker compose ps postgres` und `docker compose logs postgres` zuerst Zustand und Startfehler der Datenbank prüfen. Bei bestätigtem Datenverlust gilt der [Restore-Ablauf](restore-local.md) für die lokale Übung.
- **OIDC-Discovery schlägt fehl.** Den Anmeldedienst auf Port 3012 und seinen opngw-Backenddienst prüfen. Die Manduo-Anmeldung benötigt erreichbar ausgelieferte Discovery-Daten. [opngw-Handoff](../../../opngw/docs/guides/manduo-handoff.md)
- **API und PostgreSQL sind bereit, Gateway-Prüfung schlägt fehl.** Gateway-Prozess, CA und Weiterleitung zum lokalen API-Ziel prüfen. Der Statuscode und der curl-Fehler geben die Richtung vor.
- **Webhook-Rückstau wächst.** Scrape-Verfügbarkeit, Worker-Polls und gespeicherte Zustellergebnisse vergleichen. Für betroffene Endpunkte liefert `GET /v1/webhooks/{id}/deliveries` den HTTP-Status. Bei einer Störung des Empfängers verarbeitet der Worker wieder fällige Zustellungen nach seiner Wiederholungsfrist.

Nach der Behebung die HTTP-Prüfung erneut ausführen und den Alarmzustand prüfen. Bei einem Datenbankvorfall zuerst den letzten brauchbaren Sicherungsstand ermitteln und die Wiederherstellung in einer separaten Datenbank validieren. Dokumentiere den betroffenen Zeitraum, die Prüfung und das Ergebnis.

Produktive Scrape-Ziele, Alarmempfänger und die Wiederherstellung in der Zielumgebung werden mit dem Produktionsstack eingerichtet.
