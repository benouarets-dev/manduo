// Package flows ist eine einbettbare Automatisierungs-Engine ohne Abhängigkeiten außer der
// Standardbibliothek.
//
// Ein Flow besteht aus einem Auslöser (Ereignis, eingehender Webhook, Zeitplan oder manueller
// Start) und einer Folge von Schritten. Schritte sind eingebaute Kontrollstrukturen (if, filter,
// set, delay, stop, http) oder Aktionen, die die einbettende Anwendung im Registry registriert.
//
// Die Engine selbst speichert nichts. Ein Lauf ist ein serialisierbarer [State]; [Engine.Step]
// führt genau einen Schritt aus und verändert den Zustand. Anwendungen persistieren den Zustand
// zwischen den Schritten, zum Beispiel in derselben Datenbanktransaktion wie die Aktion. Der
// [Runner] übernimmt diese Schleife für jede Implementierung von [Store]; [MemoryStore] reicht
// für Tests und kleine Einbettungen.
//
// Werte in Parametern und Bedingungen dürfen Ausdrücke wie {{ trigger.objectId }},
// {{ steps.ticket.id }} oder {{ vars.name | default: "unbekannt" }} enthalten.
package flows
