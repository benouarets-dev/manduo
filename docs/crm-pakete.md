# CRM-Pakete in Manduo

Unter **Vertrieb → CRM** können Inhaber und Admins eine Vertriebsvorlage oder ein eigenes JSON-Paket installieren. Die Kundendaten, Angebote, Aufträge und Rechnungen kommen aus Manduo. Eigene Tabellen erscheinen im CRM. Datensätze mit einer Kundenrelation erscheinen auch in der Kontakthistorie der Kundenakte.

## Beispiel

Speichere die Definition als `service.json` und wähle sie unter **Paket importieren** aus.

```json
{
  "format": 1,
  "key": "service",
  "version": 1,
  "name": "Servicevertrieb",
  "plugins": ["webhooks"],
  "tables": [
    {
      "key": "service_areas",
      "name": "Leistungsbereiche",
      "fields": []
    },
    {
      "key": "service_deals",
      "name": "Servicechancen",
      "description": "Vom Bedarf bis zur Beauftragung.",
      "groupBy": "phase",
      "fields": [
        { "key": "customer", "name": "Kunde", "type": "relation", "target": "customers", "required": true },
        { "key": "area", "name": "Leistungsbereich", "type": "relation", "target": "service_areas" },
        { "key": "phase", "name": "Phase", "type": "select", "options": ["Offen", "Angeboten", "Beauftragt"] },
        { "key": "follow_up", "name": "Wiedervorlage", "type": "date" },
        { "key": "offer", "name": "Angebot", "type": "relation", "target": "quotes" },
        { "key": "order", "name": "Auftrag", "type": "relation", "target": "orders" },
        { "key": "invoice", "name": "Rechnung", "type": "relation", "target": "invoices" }
      ]
    }
  ]
}
```

- Jeder Datensatz hat einen Namen. Feldtypen sind `text`, `number`, `boolean`, `date`, `select` und `relation`.
- Relationen verweisen auf je einen Datensatz einer eigenen Tabelle oder auf `customers`, `quotes`, `orders` und `invoices`. Bestandsberechtigungen gelten für Rechnungsrelationen.
- Ein Auswahlfeld als `groupBy` ergänzt eine Board-Ansicht. Karten wechseln ihre Spalte, wenn sich der Feldwert ändert.
- Pakete, Tabellen und Felder haben stabile Schlüssel. Verwende Kleinbuchstaben, Zahlen und Unterstriche und beginne mit einem Buchstaben. Tabellen sind je Mandant eindeutig.
- Für Änderungen am installierten Paket erhöhe die Versionsnummer. Ein Update kann Tabellen und Auswahloptionen ergänzen, Bezeichnungen ändern und optionale Felder hinzufügen. Eine unveränderte Paketdatei kann erneut importiert werden.
- Ein Paket importiert Definitionen. Datensätze werden anschließend in Manduo oder über `/v1/crm/tables/{key}/records` angelegt.

Unter **Integrationen → Plugins** kannst du mitgelieferte Integrationsadapter auch einzeln installieren. Die Paketdatei kann sie über ihre Schlüssel mitinstallieren. Verfügbar sind `sevdesk`, `outlook`, `docuseal`, `payments`, `stalwart` und `webhooks`. Anmeldedaten und Verbindungen werden im jeweiligen Integrationsbereich eingerichtet. Bereits verbundene Dienste erscheinen als installiert.
