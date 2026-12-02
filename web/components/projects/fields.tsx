import { priorities } from "@/components/priority-tag"
import {
  CheckboxField,
  SelectField,
  TextAreaField,
  DateField,
  TextField,
} from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import type { Members, Task, TimeEntry } from "@/lib/api"
import { berlinParts } from "@/lib/time"

export const taskStatuses = {
  todo: "Offen",
  doing: "In Arbeit",
  review: "Prüfung",
  done: "Erledigt",
} as const

export function TaskFields({
  task,
  members,
  status = "todo",
  boardColumnId,
}: {
  task?: Task
  members: Members["items"]
  status?: Task["status"]
  boardColumnId?: string | null
}) {
  const options = (labels: Record<string, string>) =>
    Object.entries(labels).map(([value, label]) => (
      <option key={value} value={value}>
        {label}
      </option>
    ))
  return (
    <>
      {!task && <IdempotencyKey />}
      <TextField
        name="title"
        label="Titel"
        defaultValue={task?.title}
        required
      />
      <TextAreaField
        name="description"
        label="Beschreibung"
        defaultValue={task?.description}
      />
      <div className="flex flex-wrap gap-4">
        {boardColumnId ? (
          <>
            <input type="hidden" name="status" value={status} />
            <input type="hidden" name="boardColumnId" value={boardColumnId} />
          </>
        ) : (
          <SelectField
            name="status"
            label="Status"
            defaultValue={task?.status ?? status}
          >
            {options(taskStatuses)}
          </SelectField>
        )}
        <SelectField
          name="priority"
          label="Priorität"
          defaultValue={task?.priority ?? "medium"}
        >
          {options(priorities)}
        </SelectField>
      </div>
      <div className="flex flex-wrap gap-4">
        <SelectField
          name="assigneeId"
          label="Zuständig"
          defaultValue={task?.assigneeId ?? ""}
        >
          <option value="">Niemand</option>
          {members.map((member) => (
            <option key={member.id} value={member.id}>
              {member.name}
            </option>
          ))}
        </SelectField>
        <DateField
          name="dueDate"
          label="Fällig am"
          defaultValue={task?.dueDate ?? undefined}
        />
      </div>
      <CheckboxField
        name="public"
        label="Für den Kunden sichtbar"
        hint="Beschreibung und Zuständigkeit bleiben intern."
        defaultChecked={task?.public}
      />
    </>
  )
}

export function WorkFields({
  tasks,
  entry,
  hourly,
}: {
  tasks: Task[]
  entry?: TimeEntry
  hourly: boolean
}) {
  const defaultWorkMode = entry
    ? !entry.billable
      ? "non_billable"
      : entry.extraWork
        ? "extra"
        : "standard"
    : "standard"

  return (
    <>
      {tasks.length > 0 && (
        <SelectField
          name="taskId"
          label="Aufgabe"
          defaultValue={entry?.taskId ?? ""}
        >
          <option value="">Keine</option>
          {tasks.map((task) => (
            <option key={task.id} value={task.id}>
              {task.title}
            </option>
          ))}
        </SelectField>
      )}
      <TextField
        name="description"
        label="Tätigkeit"
        hint={
          hourly
            ? "Der Kunde sieht diesen Text im Leistungsnachweis."
            : "Bei Zusatzleistungen erscheint der Text als Position im Rechnungsentwurf."
        }
        maxLength={1000}
        defaultValue={entry?.description}
      />
      <SelectField
        name="workMode"
        label="Abrechnung dieser Zeit"
        defaultValue={defaultWorkMode}
        hint="Zusatzleistungen werden zum Stundensatz berechnet und bei Projektabschluss als Rechnungsentwurf vorgeschlagen."
      >
        <option value="standard">
          {hourly ? "Regulär abrechenbar" : "Im Festpreis enthalten"}
        </option>
        <option value="extra">Zusatzleistung (Stundensatz)</option>
        <option value="non_billable">Nicht abrechenbar (intern)</option>
      </SelectField>
    </>
  )
}

export function TimeFields(props: React.ComponentProps<typeof WorkFields>) {
  const { entry } = props
  const start = entry && berlinParts(entry.startedAt)
  const end = entry?.endedAt ? berlinParts(entry.endedAt) : undefined
  return (
    <>
      {!entry && <IdempotencyKey />}
      <DateField
        name="date"
        label="Datum"
        defaultValue={start?.date ?? berlinParts(new Date()).date}
        required
      />
      <div className="flex flex-wrap gap-4">
        <TextField
          name="start"
          label="Beginn"
          type="time"
          step={1}
          defaultValue={start?.time}
          required
        />
        <TextField
          name="end"
          label="Ende"
          type="time"
          step={1}
          hint="Ein früheres Ende liegt am Folgetag."
          defaultValue={end?.time}
          required
        />
      </div>
      <WorkFields {...props} />
    </>
  )
}
