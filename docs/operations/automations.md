# Automatisierungen (Flows)

Flows verbinden Ereignisse in Manduo mit Aktionen: Ein Ereignis, ein eingehender Webhook, ein
Zeitplan oder ein manueller Start löst eine Folge von Schritten aus. Verwaltet werden sie unter
**Verwaltung → System → Automatisierungen** (Inhaber und Admins).

## Aufbau

| Teil | Ort | Aufgabe |
|---|---|---|
| Engine | [`api/pkg/flows`](../../api/pkg/flows/README.md) | Eigenständiges Go-Modul ohne Abhängigkeiten, auch in anderen Projekten nutzbar |
| Adapter | `api/internal/automations` | Manduo-Ereignisse, -Aktionen, Speicherung mit RLS, Worker |
| API | `/v1/automations…`, `/v1/automation-runs…`, `/v1/automation-lookups/{kind}`, `/v1/automation-hooks/{token}` | Siehe [OpenAPI](../../api/openapi.yaml) |
| Oberfläche | `web/app/(verwaltung)/automations` | Editor, Vorlagen, JSON-Ansicht, Testlauf, Laufprotokoll |
| n8n | [`packages/n8n-nodes-manduo`](../../packages/n8n-nodes-manduo/README.md) | Community-Node mit Trigger |

## Ablauf eines Laufs

1. **Start.** Ereignisse entstehen per Trigger aus `audit_events` (und `invoice.paid`) in derselben
   Transaktion wie die Änderung. Webhooks, Zeitpläne und manuelle Starts legen den Lauf über die API
   oder den Worker an. Jeder Lauf speichert die Definition, mit der er startet.
2. **Anreichern.** Der Worker lädt bei Ereignissen den Datensatz (`trigger.object`) mit den Rechten
   der Person, die den Flow zuletzt gespeichert oder aktiviert hat, und prüft den Filter.
3. **Schritte.** Jeder Schritt läuft in einer eigenen Transaktion. Manduo-Aktionen und der neue
   Zustand werden gemeinsam gespeichert; scheitert eine Aktion, rollt nur ihr Savepoint zurück.
4. **Warten und Wiederholen.** `delay` und vorübergehende Fehler (HTTP 429/5xx, Netzwerk) setzen
   `next_attempt_at`. Standard: fünf Versuche, Backoff ab 30 s, höchstens 1 h.

## Sicherheit

- **Rechte:** Läufe handeln als die speichernde Person mit deren aktueller Rolle. Verlässt sie den
  Mandanten, scheitern weitere Läufe mit einer Meldung im Protokoll.
- **Schleifenschutz:** Ereignisse aus einem Lauf starten höchstens drei Stufen weiterer Läufe und nie
  denselben Flow.
- **Ausgehend:** HTTP-Schritte nutzen den Webhook-Client: keine Weiterleitungen, im Betrieb nur
  öffentliche HTTPS-Ziele. Mit `sign` setzt Manduo `X-Manduo-Signature: t=<unix>,v1=<hmac>` über
  `<t>.<body>` mit dem Geheimnis des Flows und `Idempotency-Key: <lauf>:<schritt>`.
- **Eingehend:** Die Adresse enthält ein zufälliges Token (gespeichert wird nur der SHA-256-Hash).
  Mit „Signatur verlangen“ muss zusätzlich `X-Manduo-Signature` stimmen (5 Minuten Toleranz).
  `Authorization`, Cookies und Weiterleitungsheader werden nicht gespeichert.
  Der Gateway gibt `/v1/automation-hooks` öffentlich frei (120 Anfragen/Minute je IP).
- **Geheimnisse** liegen verschlüsselt (`secrets.Box`) und werden nur beim Anlegen oder Erneuern
  einmal angezeigt.

## Format

```json
{
  "trigger": {"type": "event", "event": "ticket.created",
              "filter": {"left": "{{ trigger.object.priority }}", "op": "eq", "right": "high"}},
  "steps": [
    {"id": "note", "type": "manduo.ticket.reply",
     "params": {"ticketId": "{{ trigger.objectId }}", "body": "Dringend", "internal": true}},
    {"id": "notify", "type": "http",
     "params": {"url": "https://n8n.example.com/webhook/manduo", "body": {"ticket": "{{ trigger.object.number }}"}}}
  ]
}
```

Werte in `trigger`: Ereignisse liefern `event`, `objectType`, `objectId`, `object`, `actorId`,
`timestamp`; Webhooks `body`, `headers`, `query`; manuelle Starts `data`; Zeitpläne `scheduledAt`.
Spätere Schritte lesen Ergebnisse über `{{ steps.<id>.… }}`. Den vollständigen Katalog liefert
`GET /v1/automations/catalog`.

Felder für Kunden, Projekte, Tickets und CRM-Tabellen sind im Editor Auswahllisten mit Suche
(`GET /v1/automation-lookups/{customers|projects|tickets|crm_tables}?search=…`, mit `ids=…` löst
die API gespeicherte Werte in Namen auf). Über „Ausdruck“ trägt man stattdessen einen Platzhalter
wie `{{ trigger.objectId }}` ein; gespeichert wird in beiden Fällen nur der Wert.

## Betrieb

- Migration `00151_automations` legt Tabellen, Policies und Trigger an.
- Der Worker (`manduo worker`) arbeitet Läufe ab und prüft Zeitpläne alle 20 Sekunden.
  Kennzahl: `manduo_worker_cycles_total{queue="automation"}`.
- Läufe bleiben gespeichert; die Übersicht zeigt die letzten 50 je Flow.
