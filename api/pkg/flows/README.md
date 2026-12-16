# flows

Einbettbare Automatisierungs-Engine für Go. Ohne Abhängigkeiten außer der Standardbibliothek.
Manduo nutzt sie für **Automatisierungen**. Sie ist aber nicht an Manduo gebunden.

```sh
go get github.com/benouarets-dev/manduo/api/pkg/flows
```

## Bausteine

| Baustein | Aufgabe |
|---|---|
| `Flow` | Auslöser (`event`, `webhook`, `schedule`, `manual`) und Schritte als JSON |
| `Registry` | Eigene Aktionen und Ereignisse der Anwendung, `Catalog()` für Editoren |
| `Engine` | Führt genau einen Schritt je `Step` aus: Zweige, Verzögerungen, Wiederholungen |
| `State` | Serialisierbarer Zustand eines Laufs (Eingabe, Variablen, Ergebnisse, Protokoll) |
| `Runner` + `Store` | Arbeitsschleife über eine beliebige Persistenz; `MemoryStore` liegt bei |
| `Sign`/`Verify`, `NewToken` | Signierte Webhooks (`t=<unix>,v1=<hmac>`) und Webhook-Tokens |
| `ParseSchedule` | Cron mit fünf Feldern, `@daily`, `@every 15m`, mit Zeitzone |

## Beispiel

```go
reg := flows.NewRegistry()
reg.RegisterEvent(flows.EventSpec{Name: "order.paid", Label: "Bestellung bezahlt"})
reg.RegisterHTTP(flows.HTTPOptions{}) // eigener Client mit SSRF-Schutz empfohlen
reg.MustRegister(flows.Action{
	Type: "shop.mail", Label: "E-Mail senden",
	Params: []flows.ParamSpec{{Key: "to", Label: "Empfänger", Type: flows.ParamString, Required: true}},
	Run: func(ctx context.Context, x *flows.Exec, p map[string]any) (any, error) {
		// x.IdempotencyKey ist je Lauf und Schritt stabil.
		return map[string]any{"sent": true}, nil
	},
})

engine := flows.New(reg)
store := flows.NewMemoryStore(engine)
_ = store.SaveFlow(flow) // validiert gegen das Registry
store.Emit("order.paid", map[string]any{"email": "kunde@example.com"})
go (&flows.Runner{Engine: engine, Store: store}).Run(ctx)
```

## Definition

```json
{
  "name": "Dringende Tickets melden",
  "trigger": {"type": "event", "event": "ticket.created",
              "filter": {"left": "{{ trigger.priority }}", "op": "eq", "right": "high"}},
  "steps": [
    {"id": "label", "type": "set", "params": {"values": {"title": "{{ trigger.subject | upper }}"}}},
    {"id": "vip", "type": "if", "when": {"left": "{{ trigger.tags }}", "op": "contains", "right": "vip"},
     "then": [{"id": "notify", "type": "http", "params": {"url": "https://n8n.example.com/webhook/vip"}}]},
    {"id": "later", "type": "delay", "params": {"amount": 2, "unit": "hours"}}
  ]
}
```

- **Ausdrücke:** `{{ trigger.x }}`, `{{ vars.x }}`, `{{ steps.<id>.feld }}`, `{{ run.id }}`, `{{ now }}`.
  Filter: `default`, `upper`, `lower`, `trim`, `json`, `string`, `number`, `join`, `length`, `first`.
  Besteht ein Wert aus genau einem Ausdruck, bleibt sein Typ erhalten.
- **Bedingungen:** `all`, `any`, `not` oder `left`/`op`/`right` mit `eq`, `ne`, `gt`, `gte`, `lt`, `lte`,
  `contains`, `not_contains`, `starts_with`, `ends_with`, `in`, `not_in`, `exists`, `not_exists`,
  `empty`, `not_empty` und `matches` (RE2).
- **Eingebaute Schritte:** `if`, `filter`, `set`, `delay`, `stop` und nach `RegisterHTTP` auch `http`.
- **Fehler:** `flows.Retry(err, after)` wiederholt mit Backoff (Standard fünf Versuche),
  `continueOnError` setzt nach einem Fehler fort, `flows.ErrStop` beendet erfolgreich.

## Eigene Persistenz

`Store.Execute` bekommt eine Funktion, die einen Schritt ausführt. Die Anwendung ruft sie
innerhalb ihrer Transaktion auf und speichert den zurückgegebenen `State` in derselben
Transaktion. Aktionen, die nur in die eigene Datenbank schreiben, laufen dadurch genau einmal.
Externe Aufrufe sind mindestens einmal und tragen den `Idempotency-Key`.
