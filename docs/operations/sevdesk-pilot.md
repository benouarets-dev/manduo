# sevdesk-Pilot für den Abrechnungs-Eingang

Verwende einen separaten Manduo-Mandanten mit einem dedizierten sevdesk-Testkonto
und fiktiven Kontakten. Halte die Mandantenkennung, die Testbelegnummern und die
angezeigten Status im Testprotokoll fest.

1. Verbinde das Testkonto und prüfe den Erstabgleich. Unter **Rechnungen →
   Abrechnungs-Eingang** muss sevdesk als führendes Abrechnungssystem erscheinen.
2. Erfasse abrechenbare Projektzeit und einen Abschlags- oder Teilrechnungsentwurf.
   Prüfe die Einträge im Abrechnungs-Eingang und öffne das Projekt über den
   jeweiligen Link.
3. Beauftrage eine Rechnung für einen Testkunden. Prüfe, dass ein ausstehender
   Auftrag nach dem Abgleich aus der Liste offener Übertragungen verschwindet.
   Vergleiche Belegnummer und Beträge mit dem sevdesk-Beleg.
4. Gleiche einen Testzahlungseingang ab und vergleiche den Status im Kundenportal.
   Beauftrage anschließend für einen separaten unbezahlten Testbeleg einen Storno
   und prüfe die Rückmeldung in Manduo.

Der automatisierte Pilot in `api/internal/httpapi/m6_sevdesk_test.go` verwendet
einen simulierten sevdesk-Dienst. Er deckt zusätzlich Wiederholungen nach einem
Übertragungsfehler, die Erkennung von Betragskonflikten und den Belegabruf ab.
Richte die Anwendungsrolle in einer isolierten PostgreSQL-Instanz mit
`api/dev/init.sql` ein und setze `MANDUO_TEST_OWNER_URL` auf die Verbindung der
Testinstanz. Starte den Test aus `api/`.

```sh
go test ./internal/httpapi -run '^TestM6SevdeskCommandsXMLCreditNotesPaymentsDocsAndCutover$' -count=1
```
