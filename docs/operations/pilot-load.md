# Lokale Pilot-Lastprobe

Die Lastprobe nutzt den regulären Go-HTTP-Handler auf einem temporären Loopback-Port und eine frisch migrierte PostgreSQL-Testdatenbank. Zwei Mandanten, ein zweiter Kunde innerhalb desselben Mandanten, ein aktiver Portalkontakt, Projekte, Tickets und Dokumente werden synthetisch angelegt. Die Testdatenbank wird nach dem Lauf entfernt.

Der Test fährt drei Stufen mit 8, 24 und 48 parallelen HTTP-Clients. Jede Stufe mischt Kunden- und Projektlisten, Portalansichten, Dateidownloads, Nachrichten und verweigerte Zugriffe. Der Test prüft HTTP-Status und erwartete Antwortdaten. Fremde Mandantendaten und interne Dokumente dürfen im Portal nicht erscheinen. Für gespeicherte Nachrichten prüft er die Anzahl pro Mandant und Projekt.

## Ausführen

Vom Repository-Stammverzeichnis aus:

```bash
docker compose up -d --wait postgres
(
  cd api
  MANDUO_PILOT_LOAD=1 \
  MANDUO_TEST_OWNER_URL='postgres://postgres:postgres@127.0.0.1:54329/manduo' \
    go test -run '^TestPilotConcurrentLoad$' -count=1 -timeout 2m -v ./internal/httpapi
)
```

Ein Lauf mit `-race` prüft dieselben Zugriffe auf Datenrennen. Verwende für die Latenzmessung den Lauf ohne Race Detector. Die ausgewiesenen Fehler sind Abweichungen vom erwarteten Ergebnis. Erwartete HTTP-403- und HTTP-404-Antworten gelten als erfolgreich geprüfte Ablehnungen.

## Messergebnis vom 25. November 2026

| Parallele Clients | Anfragen | Anfragen pro Sekunde | p50 | p95 | p99 | Abweichungen |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 8 | 480 | 426 | 15,4 ms | 36,1 ms | 84,4 ms | 0 |
| 24 | 960 | 704 | 31,0 ms | 53,0 ms | 90,6 ms | 0 |
| 48 | 1.920 | 721 | 63,7 ms | 92,6 ms | 135,5 ms | 0 |

Die Messung beschreibt einen kurzen Lastlauf auf dem lokalen Entwicklungsrechner. Die Autorisierungs- und RLS-Prüfungen der Manduo-API liefen mit kontrollierten Testidentitäten. Für die Pilotabnahme bleiben der produktive opngw-Pfad samt OIDC und TLS, ein längeres Lastprofil und die Zielhardware separat zu prüfen.
