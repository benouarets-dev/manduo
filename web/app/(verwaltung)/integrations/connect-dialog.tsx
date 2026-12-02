"use client"

import { connect } from "./actions"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import type { Impact } from "@/lib/api"

const labels: [Exclude<keyof Impact, "confirm">, string][] = [
  ["customers", "Kunden"],
  ["contacts", "Kontakte"],
  ["access", "Portalzugänge"],
  ["requests", "Anfragen"],
  ["quotes", "Angebote"],
  ["orders", "Aufträge"],
  ["projects", "Projekte"],
  ["times", "Zeiteinträge"],
  ["invoices", "Rechnungskopien"],
  ["documents", "Dokumente"],
  ["tickets", "Tickets"],
  ["brandItems", "Brand-Kit-Einträge"],
]

/** Einrichten löscht alle bisherigen Daten; ohne `impact` wird nur der Token gewechselt. */
export function ConnectDialog({ impact }: { impact?: Impact }) {
  return (
    <CreateDialog
      compact
      trigger={impact ? "Verbinden" : "Token ändern"}
      title={impact ? "sevDesk einrichten" : "Token ändern"}
      description="Den API-Token findest du in sevDesk unter Einstellungen → Benutzer. Er wird verschlüsselt gespeichert."
      action={connect}
      submit={impact ? "Alle Daten löschen und verbinden" : "Speichern"}
      submitVariant={impact ? "destructive" : "default"}
    >
      <TextField
        name="token"
        label="API-Token"
        type="password"
        autoComplete="off"
        required
      />
      {impact && (
        <>
          <Alert variant="destructive">
            <AlertTitle>Alle bisherigen Daten werden gelöscht</AlertTitle>
            <AlertDescription className="flex flex-col gap-2">
              <span>
                Danach gibt es nur noch die Daten aus sevDesk. Das lässt sich
                nicht rückgängig machen. Gelöscht wird erst, wenn sevDesk alle
                Daten geliefert hat.
              </span>
              <ul className="list-disc pl-4">
                {labels
                  .filter(([key]) => impact[key] > 0)
                  .map(([key, label]) => (
                    <li key={key}>
                      {impact[key]} {label}
                    </li>
                  ))}
              </ul>
              <span>
                Erhalten bleiben Mitarbeiter, Nummernkreise und das Protokoll.
                Kunden müssen neu in das Portal eingeladen werden. Prüfe vorher,
                ob du Angebote oder Aufträge aufbewahren musst.
              </span>
            </AlertDescription>
          </Alert>
          <TextField
            name="confirm"
            label={`Zur Bestätigung „${impact.confirm}" eingeben`}
            autoComplete="off"
            required
          />
        </>
      )}
    </CreateDialog>
  )
}
