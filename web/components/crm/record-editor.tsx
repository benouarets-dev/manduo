"use client"

import { RequiredMark } from "@/components/required-mark"
import { PencilIcon, PlusIcon, SearchIcon, Trash2Icon } from "lucide-react"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import {
  deleteCrmRecord,
  saveCrmRecord,
  searchCrmChoices,
} from "@/components/crm/actions"
import { OptionSelect } from "@/components/option-select"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import type { Schemas } from "@/lib/api"

type Field = Schemas["CRMField"]
type Choice = Schemas["CRMChoice"]
type Table = Schemas["CRMTable"]
type RecordData = Schemas["CRMRecord"]

export function RecordEditor({
  table,
  record,
}: {
  table: Table
  record?: RecordData
}) {
  const nameId = useId()
  const [dialog, setDialog] = useState<"edit" | "delete" | null>(null)
  const [error, setError] = useState("")
  const [pending, startTransition] = useTransition()
  function open(mode: "edit" | "delete") {
    setError("")
    setDialog(mode)
  }

  return (
    <>
      {record ? (
        <div className="flex items-center justify-end gap-1">
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label="Datensatz bearbeiten"
            onClick={() => open("edit")}
          >
            <PencilIcon aria-hidden />
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label="Datensatz löschen"
            onClick={() => open("delete")}
          >
            <Trash2Icon aria-hidden />
          </Button>
        </div>
      ) : (
        <Button onClick={() => open("edit")}>
          <PlusIcon aria-hidden /> Datensatz anlegen
        </Button>
      )}

      <Dialog
        open={dialog !== null}
        onOpenChange={(open) => {
          if (!open && !pending) setDialog(null)
        }}
      >
        {dialog && (
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {dialog === "delete"
                  ? "Datensatz löschen"
                  : record
                    ? "Datensatz bearbeiten"
                    : "Datensatz anlegen"}
              </DialogTitle>
              <DialogDescription>
                {dialog === "delete"
                  ? `„${record?.name}“ dauerhaft aus ${table.name} entfernen?`
                  : table.name}
              </DialogDescription>
            </DialogHeader>
            <form
              className="space-y-4"
              onSubmit={(event) => {
                event.preventDefault()
                const data = new FormData(event.currentTarget)
                const values: Schemas["CRMRecordInput"]["values"] = {}
                for (const field of table.fields) {
                  const value = String(data.get(field.key) ?? "").trim()
                  if (value !== "") {
                    if (field.type === "number")
                      values[field.key] = Number(value)
                    else if (field.type === "boolean")
                      values[field.key] = value === "true"
                    else values[field.key] = value
                  }
                }
                startTransition(async () => {
                  const result =
                    dialog === "delete" && record
                      ? await deleteCrmRecord(table.key, record.id)
                      : await saveCrmRecord(table.key, record?.id ?? null, {
                          name: String(data.get("record:name") ?? ""),
                          version: record?.version,
                          values,
                        })
                  if (result.error) {
                    setError(result.errors?.crm || result.error)
                    return
                  }
                  toast.success(
                    dialog === "delete"
                      ? "Datensatz gelöscht."
                      : "Datensatz gespeichert."
                  )
                  setDialog(null)
                })
              }}
            >
              {dialog === "edit" && (
                <div className="max-h-[55dvh] space-y-4 overflow-y-auto p-1">
                  <div className="space-y-2">
                    <Label htmlFor={nameId}>Name</Label>
                    <Input
                      id={nameId}
                      name="record:name"
                      maxLength={200}
                      required
                      defaultValue={record?.name}
                    />
                  </div>
                  {table.fields.map((field) => (
                    <RecordField
                      key={field.key}
                      field={field}
                      record={record}
                    />
                  ))}
                </div>
              )}
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <DialogFooter>
                <Button
                  type="button"
                  variant="outline"
                  disabled={pending}
                  onClick={() => setDialog(null)}
                >
                  Abbrechen
                </Button>
                <Button
                  type="submit"
                  variant={dialog === "delete" ? "destructive" : "default"}
                  disabled={pending}
                >
                  {dialog === "delete" ? "Löschen" : "Speichern"}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        )}
      </Dialog>
    </>
  )
}

function RecordField({ field, record }: { field: Field; record?: RecordData }) {
  const id = useId()
  const previous = record?.values[field.key]
  const props = {
    id,
    name: field.key,
    defaultValue: previous == null ? "" : String(previous),
    required: field.required,
  }

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>
        {field.name}
        {field.required && <RequiredMark />}
      </Label>
      {field.type === "relation" ? (
        <RelationField
          id={id}
          field={field}
          current={record?.relations[field.key]}
        />
      ) : field.type === "boolean" || field.type === "select" ? (
        <OptionSelect {...props}>
          <option value="">Bitte auswählen</option>
          {field.type === "boolean"
            ? [
                <option key="yes" value="true">
                  Ja
                </option>,
                <option key="no" value="false">
                  Nein
                </option>,
              ]
            : field.options?.map((option) => (
                <option key={option} value={option}>
                  {option}
                </option>
              ))}
        </OptionSelect>
      ) : field.type === "text" ? (
        <Textarea {...props} rows={2} maxLength={5000} />
      ) : (
        <Input
          {...props}
          type={field.type}
          step={field.type === "number" ? "any" : undefined}
        />
      )}
    </div>
  )
}

function RelationField({
  id,
  field,
  current,
}: {
  id: string
  field: Field
  current?: Choice
}) {
  const [selected, setSelected] = useState(current)
  const [choices, setChoices] = useState<Choice[]>([])
  const [error, setError] = useState("")
  const [query, setQuery] = useState("")
  const [pending, startTransition] = useTransition()
  const [searched, setSearched] = useState(false)
  const options =
    selected && !choices.some(({ id }) => id === selected.id)
      ? [selected, ...choices]
      : choices

  function search() {
    startTransition(async () => {
      const result = await searchCrmChoices(field.target ?? "", query)
      setChoices(result.items)
      setError(result.error || "")
      setSearched(true)
    })
  }

  return (
    <>
      <div className="flex items-center gap-2">
        <Input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          maxLength={200}
          aria-label={`In ${field.name} suchen`}
          placeholder="Nach Namen suchen …"
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault()
              if (!pending) search()
            }
          }}
        />
        <Button
          type="button"
          variant="outline"
          size="icon"
          aria-label="Suchen"
          onClick={search}
          disabled={pending}
        >
          <SearchIcon aria-hidden />
        </Button>
      </div>
      <OptionSelect
        id={id}
        name={field.key}
        required={field.required}
        value={selected?.id ?? ""}
        onValueChange={(id) =>
          setSelected(options.find((item) => item.id === id))
        }
      >
        <option value="">Keine Zuordnung</option>
        {options.map((item) => (
          <option value={item.id} key={item.id}>
            {item.name}
          </option>
        ))}
      </OptionSelect>
      {error ? (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      ) : (
        searched &&
        choices.length === 0 && (
          <p className="text-xs text-muted-foreground">Keine Treffer.</p>
        )
      )}
    </>
  )
}
