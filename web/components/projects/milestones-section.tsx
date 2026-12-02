import {
  CalendarIcon,
  CheckCircle2Icon,
  CircleIcon,
  Trash2Icon,
} from "lucide-react"

import { createMilestone, deleteMilestone, toggleMilestone } from "./actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DateField, TextField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

export type Milestone = {
  id: string
  projectId: string
  title: string
  dueDate: string | null
  completedAt: string | null
  amountCents: number | null
  position: number
  createdAt: string
}

export function MilestonesSection({
  projectId,
  milestones,
  canWrite,
  canManage,
}: {
  projectId: string
  milestones: Milestone[]
  canWrite: boolean
  canManage: boolean
}) {
  const doneCount = milestones.filter((m) => m.completedAt !== null).length
  return (
    <SettingsSection
      title="Meilensteine"
      description={
        milestones.length > 0
          ? `${doneCount} von ${milestones.length} Meilensteinen abgeschlossen.`
          : "Etappenziele, Termine und Teilbeträge für dieses Projekt."
      }
      action={
        canManage && (
          <CreateDialog
            compact
            trigger="Meilenstein hinzufügen"
            title="Neuer Meilenstein"
            action={createMilestone.bind(null, projectId)}
            submit="Anlegen"
          >
            <TextField
              name="title"
              label="Bezeichnung"
              placeholder="z. B. Design-Freigabe"
              maxLength={200}
              required
            />
            <div className="flex flex-wrap gap-4">
              <DateField name="dueDate" label="Zieldatum" />
              <TextField
                name="amount"
                label="Teilbetrag netto (€)"
                placeholder="z. B. 1500,00"
              />
            </div>
          </CreateDialog>
        )
      }
    >
      {milestones.length === 0 ? (
        <p className="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          Noch keine Meilensteine angelegt.
        </p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-xl border bg-card">
          {milestones.map((m) => {
            const done = m.completedAt !== null
            return (
              <li
                key={m.id}
                className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
              >
                <div className="flex min-w-0 items-center gap-3">
                  {canWrite ? (
                    <ActionForm
                      action={toggleMilestone.bind(null, projectId, m.id)}
                      submit={done ? "Wieder öffnen" : "Abschließen"}
                      icon={
                        done ? (
                          <CheckCircle2Icon className="text-kumo-success" />
                        ) : (
                          <CircleIcon className="text-muted-foreground" />
                        )
                      }
                      className="flex"
                    />
                  ) : done ? (
                    <CheckCircle2Icon
                      aria-hidden
                      className="size-4 text-kumo-success"
                    />
                  ) : (
                    <CircleIcon
                      aria-hidden
                      className="size-4 text-muted-foreground"
                    />
                  )}
                  <div className="min-w-0">
                    <p
                      className={
                        done
                          ? "font-medium text-muted-foreground line-through"
                          : "font-medium"
                      }
                    >
                      {m.title}
                    </p>
                    <div className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                      {m.dueDate && (
                        <span className="inline-flex items-center gap-1">
                          <CalendarIcon aria-hidden className="size-3" />
                          {formatDate(m.dueDate)}
                        </span>
                      )}
                      {m.amountCents !== null && (
                        <Badge variant="outline" className="tabular-nums">
                          {formatCents(m.amountCents)} netto
                        </Badge>
                      )}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <Badge variant={done ? "success" : "secondary"}>
                    {done ? "Erledigt" : "Offen"}
                  </Badge>
                  {canManage && (
                    <ActionForm
                      action={deleteMilestone.bind(null, projectId, m.id)}
                      submit="Meilenstein löschen"
                      icon={<Trash2Icon />}
                      confirm="Der Meilenstein wird gelöscht."
                      className="flex"
                    />
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </SettingsSection>
  )
}
