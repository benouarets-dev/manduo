"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  ArrowDownIcon,
  ArrowUpIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
} from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { ConfirmAction } from "@/components/confirm-action"
import {
  createField,
  deleteField,
  orderFields,
  updateField,
  type DataObject,
  type ObjectField,
} from "@/components/objects/actions"
import {
  fieldType,
  fieldTypes,
  keyFromName,
  type FieldType,
} from "@/components/objects/field-types"
import { SettingsSection } from "@/components/settings-list"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { cn } from "@/lib/utils"

/**
 * Datenmodell: eigene Felder je Objekt, wie Eigenschaften einer Notion-Datenbank. Links die
 * Objekte, rechts ihre Felder. Eigene Objekte aus CRM-Paketen sind sichtbar, ihre Felder kommen
 * aus dem Paket.
 */
export function DataModelSection({ objects }: { objects: DataObject[] }) {
  const [selected, setSelected] = React.useState(objects[0]?.key ?? "")
  const [editing, setEditing] = React.useState<ObjectField | "new" | null>(null)
  const [pending, startTransition] = React.useTransition()
  const object = objects.find((o) => o.key === selected) ?? objects[0]
  if (!object) return null

  function move(index: number, by: -1 | 1) {
    const keys = object.fields.map((f) => f.key)
    const target = index + by
    if (target < 0 || target >= keys.length) return
    ;[keys[index], keys[target]] = [keys[target], keys[index]]
    startTransition(async () => {
      const result = await orderFields(object.key, keys)
      if (!result.ok) toast.error(result.error)
    })
  }

  function remove(field: ObjectField) {
    startTransition(async () => {
      const result = await deleteField(object.key, field.key)
      if (result.ok) toast.success(`„${field.name}“ ist gelöscht.`)
      else toast.error(result.error)
    })
  }

  return (
    <SettingsSection
      title="Datenmodell"
      subtitle="Ergänze eigene Felder, etwa „Branche“ am Kunden oder „Baustelle“ am Projekt. Sie erscheinen auf den Detailseiten und in der API."
    >
      <div className="grid gap-4 md:grid-cols-[12rem_1fr]">
        <nav aria-label="Objekte" className="flex flex-col gap-0.5">
          {objects.map((o) => (
            <button
              key={o.key}
              type="button"
              aria-current={o.key === object.key ? "true" : undefined}
              onClick={() => setSelected(o.key)}
              className={cn(
                "flex items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-sm transition-colors hover:bg-accent",
                o.key === object.key && "bg-accent font-medium"
              )}
            >
              <span className="truncate">{o.plural}</span>
              <span className="text-xs text-muted-foreground tabular-nums">
                {o.fields.length}
              </span>
            </button>
          ))}
        </nav>
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex items-center justify-between gap-3">
            <p className="text-sm text-muted-foreground">
              {object.kind === "custom"
                ? "Eigenes Objekt aus einem CRM-Paket. Felder änderst du über das Paket."
                : `Eigene Felder für ${object.plural}. Die Reihenfolge gilt auf allen Detailseiten.`}
            </p>
            {object.editable && (
              <Button size="sm" onClick={() => setEditing("new")}>
                <PlusIcon aria-hidden />
                Feld hinzufügen
              </Button>
            )}
          </div>
          {object.fields.length === 0 ? (
            <div className="flex flex-col items-center gap-2 rounded-xl border border-dashed px-6 py-10 text-center">
              <p className="text-sm font-medium">Noch keine eigenen Felder</p>
              <p className="max-w-sm text-sm text-muted-foreground">
                Felder sind Eigenschaften, die jeder Datensatz bekommt, zum
                Beispiel eine Auswahl, ein Datum oder eine Verknüpfung.
              </p>
            </div>
          ) : (
            <ul className="divide-y rounded-xl border">
              {object.fields.map((field, index) => {
                const type = fieldType(field.type)
                return (
                  <li
                    key={field.key}
                    className="flex items-center gap-3 px-3 py-2.5"
                  >
                    <type.icon
                      aria-hidden
                      className="size-4 shrink-0 text-muted-foreground"
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">
                        {field.name}
                        {field.required && (
                          <span className="ml-1.5 text-xs font-normal text-muted-foreground">
                            Pflicht
                          </span>
                        )}
                      </span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {type.label}
                        {field.options?.length
                          ? ` · ${field.options.join(", ")}`
                          : ""}
                        {field.target
                          ? ` · ${objects.find((o) => o.key === field.target)?.name ?? field.target}`
                          : ""}
                        <span className="font-mono"> · {field.key}</span>
                      </span>
                    </span>
                    {object.editable && (
                      <>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.name} nach oben`}
                          disabled={pending || index === 0}
                          onClick={() => move(index, -1)}
                        >
                          <ArrowUpIcon aria-hidden />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.name} nach unten`}
                          disabled={
                            pending || index === object.fields.length - 1
                          }
                          onClick={() => move(index, 1)}
                        >
                          <ArrowDownIcon aria-hidden />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.name} bearbeiten`}
                          onClick={() => setEditing(field)}
                        >
                          <PencilIcon aria-hidden />
                        </Button>
                        <ConfirmAction
                          variant="ghost"
                          size="icon-sm"
                          title={`„${field.name}“ löschen?`}
                          confirm="Das Feld und alle seine Werte werden gelöscht."
                          confirmLabel="Löschen"
                          pending={pending}
                          onConfirm={() => remove(field)}
                        >
                          <Trash2Icon aria-hidden />
                          <span className="sr-only">{field.name} löschen</span>
                        </ConfirmAction>
                      </>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </div>
      {editing && (
        <FieldDialog
          key={editing === "new" ? "new" : editing.key}
          object={object}
          objects={objects}
          field={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
        />
      )}
    </SettingsSection>
  )
}

function FieldDialog({
  object,
  objects,
  field,
  onClose,
}: {
  object: DataObject
  objects: DataObject[]
  field: ObjectField | null
  onClose: () => void
}) {
  const [name, setName] = React.useState(field?.name ?? "")
  const [key, setKey] = React.useState(field?.key ?? "")
  const [keyTouched, setKeyTouched] = React.useState(false)
  const [type, setType] = React.useState<FieldType>(
    (field?.type as FieldType) ?? "text"
  )
  const [options, setOptions] = React.useState(
    (field?.options ?? []).join("\n")
  )
  const [target, setTarget] = React.useState(field?.target ?? "customers")
  const [required, setRequired] = React.useState(field?.required ?? false)
  const [description, setDescription] = React.useState(field?.description ?? "")
  const [errors, setErrors] = React.useState<Record<string, string>>({})
  const [pending, startTransition] = React.useTransition()
  const choice = type === "select" || type === "multi_select"
  const effectiveKey = field ? field.key : keyTouched ? key : keyFromName(name)

  function save(e: React.FormEvent) {
    e.preventDefault()
    const input = {
      key: effectiveKey,
      name: name.trim(),
      type,
      description: description.trim() || undefined,
      required,
      options: choice
        ? options
            .split("\n")
            .map((o) => o.trim())
            .filter(Boolean)
        : undefined,
      target: type === "relation" ? target : undefined,
    }
    startTransition(async () => {
      const result = field
        ? await updateField(object.key, input)
        : await createField(object.key, input)
      if (!result.ok) {
        setErrors(result.errors ?? { name: result.error })
        return
      }
      toast.success(
        field ? `„${input.name}“ gespeichert.` : `„${input.name}“ angelegt.`
      )
      onClose()
    })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <form onSubmit={save} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>
              {field ? "Feld bearbeiten" : `Neues Feld für ${object.plural}`}
            </DialogTitle>
            <DialogDescription>
              {field
                ? "Den Typ eines Feldes kannst du nach dem Anlegen nicht mehr ändern."
                : "Das Feld erscheint auf jeder Detailseite und in der API."}
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="field-name">Name</Label>
            <Input
              id="field-name"
              autoFocus
              required
              maxLength={120}
              value={name}
              placeholder="z. B. Branche"
              aria-invalid={!!errors.name}
              onChange={(e) => setName(e.target.value)}
            />
            {errors.name && (
              <p className="text-xs text-destructive">{errors.name}</p>
            )}
          </div>
          {!field && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="field-key">Schlüssel für API und Export</Label>
              <Input
                id="field-key"
                value={effectiveKey}
                maxLength={48}
                className="font-mono"
                aria-invalid={!!errors.key}
                onChange={(e) => {
                  setKeyTouched(true)
                  setKey(e.target.value)
                }}
              />
              {errors.key && (
                <p className="text-xs text-destructive">{errors.key}</p>
              )}
            </div>
          )}
          <div className="flex flex-col gap-1.5">
            <Label>Typ</Label>
            {field ? (
              <p className="text-sm">{fieldType(type).label}</p>
            ) : (
              <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3">
                {fieldTypes.map((t) => (
                  <button
                    key={t.value}
                    type="button"
                    aria-pressed={type === t.value}
                    onClick={() => setType(t.value)}
                    className="flex items-center gap-2 rounded-md border px-2.5 py-2 text-left text-sm transition-colors hover:bg-accent aria-pressed:border-foreground aria-pressed:bg-accent"
                  >
                    <t.icon aria-hidden className="size-4 shrink-0" />
                    <span className="truncate">{t.label}</span>
                  </button>
                ))}
              </div>
            )}
          </div>
          {choice && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="field-options">Optionen, eine je Zeile</Label>
              <Textarea
                id="field-options"
                value={options}
                placeholder={"Bau\nIT\nHandel"}
                aria-invalid={!!errors.options}
                onChange={(e) => setOptions(e.target.value)}
              />
              {errors.options && (
                <p className="text-xs text-destructive">{errors.options}</p>
              )}
            </div>
          )}
          {type === "relation" && (
            <FieldScope className="flex flex-col gap-1.5">
              <Label>Verknüpft mit</Label>
              {field ? (
                <p className="text-sm">
                  {objects.find((o) => o.key === target)?.plural ?? target}
                </p>
              ) : (
                <Select
                  value={target}
                  onValueChange={(v) => v && setTarget(String(v))}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {objects.map((o) => (
                      <SelectItem key={o.key} value={o.key}>
                        {o.plural}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </FieldScope>
          )}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="field-description">Beschreibung (optional)</Label>
            <Input
              id="field-description"
              maxLength={500}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={required}
              onCheckedChange={(v) => setRequired(v === true)}
            />
            Pflichtfeld (darf nicht geleert werden)
          </label>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Abbrechen
            </Button>
            <Button type="submit" disabled={pending || !name.trim()}>
              {field ? "Speichern" : "Feld anlegen"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
