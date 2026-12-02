import Link from "next/link"

import { updateProject } from "./actions"
import { billingLabels } from "./billing"
import { QuoteField } from "./quote-field"
import { ActionForm } from "@/components/action-form"
import { changeState, deleteItem } from "@/components/collab/actions"
import { TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import type { ExternalQuote, Project } from "@/lib/api"
import { formatDate } from "@/lib/dates"

export function ProjectSettings({
  project,
  quotes,
  canWrite,
  canDelete,
}: {
  project: Project
  quotes: ExternalQuote[]
  canWrite: boolean
  canDelete: boolean
}) {
  const archived = project.archivedAt !== null
  const retained =
    project.retainedUntil !== null &&
    project.retainedUntil >= new Date().toISOString().slice(0, 10)
  const budgetHours =
    project.budgetMinutes != null
      ? (project.budgetMinutes / 60).toFixed(2).replace(".", ",")
      : ""
  const budgetEuros =
    project.budgetCents != null
      ? (project.budgetCents / 100).toFixed(2).replace(".", ",")
      : ""
  return (
    <div className="flex flex-col gap-8">
      <SettingsSection title="Allgemein">
        {canWrite && !archived ? (
          <ActionForm
            key={`${project.title}-${project.externalQuoteId}-${project.budgetMinutes}-${project.budgetCents}`}
            action={updateProject.bind(null, project.id)}
            submit="Speichern"
            className="flex max-w-xl flex-col gap-6 rounded-xl border bg-card p-6"
          >
            <TextField
              name="title"
              label="Titel"
              defaultValue={project.title}
              required
            />
            {quotes.length > 0 && (
              <QuoteField
                quotes={quotes}
                customer={project.customerId}
                project={project.id}
                defaultValue={project.externalQuoteId}
              />
            )}
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                name="budgetHours"
                label="Zeitbudget (Stunden)"
                placeholder="z. B. 20,00"
                defaultValue={budgetHours}
              />
              <TextField
                name="budgetEuros"
                label="Kostenbudget netto (€)"
                placeholder="z. B. 2500,00"
                defaultValue={budgetEuros}
              />
            </div>
          </ActionForm>
        ) : null}
        <SettingsCard>
          <SettingsRow label="Kunde">
            <Link
              href={`/customers/${project.customerId}`}
              className="text-sm text-kumo-link hover:underline"
            >
              {project.customer}
            </Link>
          </SettingsRow>
          <SettingsRow
            label="Abrechnung"
            description="Nicht änderbar, weil sie bestimmt, was der Kunde sieht."
          >
            <span className="text-sm text-muted-foreground">
              {billingLabels[project.billing]}
            </span>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>
      {canWrite && (
        <SettingsSection title="Archivieren und löschen">
          <SettingsCard>
            <SettingsRow
              label={archived ? "Archiviert" : "Projekt archivieren"}
              description={
                archived
                  ? "Das Projekt ist ausgeblendet und gesperrt."
                  : "Blendet das Projekt aus und sperrt es. Jederzeit umkehrbar."
              }
            >
              <ActionForm
                key={archived ? "restore" : "archive"}
                action={changeState.bind(
                  null,
                  "projects",
                  project.id,
                  archived ? "restore" : "archive"
                )}
                submit={archived ? "Wiederherstellen" : "Archivieren"}
                variant={archived ? "outline" : "destructive"}
                size="sm"
                confirm={
                  archived
                    ? undefined
                    : "Das Projekt wird ausgeblendet und kann nicht mehr geändert werden."
                }
              />
            </SettingsRow>
            <SettingsRow
              label="Projekt löschen"
              description={
                retained
                  ? `Aufzubewahren bis ${formatDate(project.retainedUntil!)}.`
                  : "Nur archiviert möglich. Löscht Aufgaben und Zeiten endgültig, Tickets und Dokumente bleiben beim Kunden."
              }
            >
              {canDelete && archived && !retained && (
                <ActionForm
                  action={deleteItem.bind(
                    null,
                    "projects",
                    project.id,
                    "/projects"
                  )}
                  submit="Löschen"
                  variant="destructive"
                  size="sm"
                  confirm={`${project.title} wird mit allen Aufgaben und Zeiten endgültig gelöscht.`}
                />
              )}
            </SettingsRow>
          </SettingsCard>
        </SettingsSection>
      )}
    </div>
  )
}
