"use client"

import {
  ArrowDownIcon,
  ArrowUpIcon,
  GitBranchIcon,
  PlusIcon,
  Trash2Icon,
} from "lucide-react"
import { useId } from "react"

import { OptionSelect } from "@/components/option-select"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"

import { ConditionEditor } from "./condition-editor"
import { LookupField } from "./lookup-field"
import { newStepID, type Action, type Catalog, type Step } from "./model"

type Param = NonNullable<Action["params"]>[number]

type Context = {
  catalog: Catalog
  errors: Record<string, string>
  disabled?: boolean
  taken: Set<string>
}

function groups(actions: Action[]) {
  const out = new Map<string, Action[]>()
  for (const action of actions) {
    const group = action.group || "Weitere"
    out.set(group, [...(out.get(group) ?? []), action])
  }
  return [...out.entries()].sort(([a], [b]) =>
    a === "Ablauf" ? -1 : b === "Ablauf" ? 1 : a.localeCompare(b)
  )
}

export function AddStepMenu({
  catalog,
  taken,
  onAdd,
  disabled,
  label = "Schritt hinzufügen",
}: {
  catalog: Catalog
  taken: Set<string>
  onAdd: (step: Step) => void
  disabled?: boolean
  label?: string
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled}
          />
        }
      >
        <PlusIcon aria-hidden /> {label}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-[60dvh] min-w-72">
        {groups(catalog.actions).map(([group, actions], index) => (
          <DropdownMenuGroup key={group}>
            {index > 0 && <DropdownMenuSeparator />}
            <DropdownMenuLabel>{group}</DropdownMenuLabel>
            {actions.map((action) => (
              <DropdownMenuItem
                key={action.type}
                onClick={() => {
                  const step: Step = {
                    id: newStepID(action.type, taken),
                    type: action.type,
                  }
                  if (action.type === "if" || action.type === "filter") {
                    step.when = { left: "", op: "eq", right: "" }
                  }
                  if (action.type === "if") {
                    step.then = []
                    step.else = []
                  }
                  if (action.type === "set") step.params = { values: {} }
                  onAdd(step)
                }}
              >
                <span className="flex flex-col">
                  <span>{action.label}</span>
                  {action.description && (
                    <span className="text-xs text-muted-foreground">
                      {action.description}
                    </span>
                  )}
                </span>
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function StepList({
  steps,
  onChange,
  path,
  ctx,
}: {
  steps: Step[]
  onChange: (steps: Step[]) => void
  path: string
  ctx: Context
}) {
  const replace = (index: number, step: Step | null) =>
    onChange(
      step === null
        ? steps.filter((_, i) => i !== index)
        : steps.map((s, i) => (i === index ? step : s))
    )
  const move = (index: number, delta: number) => {
    const next = [...steps]
    const [item] = next.splice(index, 1)
    next.splice(index + delta, 0, item)
    onChange(next)
  }
  return (
    <ol className="space-y-3">
      {steps.map((step, index) => (
        <li key={`${step.id}-${index}`}>
          <StepCard
            step={step}
            number={index + 1}
            path={`${path}.${index}`}
            ctx={ctx}
            onChange={(next) => replace(index, next)}
            onRemove={() => replace(index, null)}
            onMove={(delta) => move(index, delta)}
            first={index === 0}
            last={index === steps.length - 1}
          />
        </li>
      ))}
      <li>
        <AddStepMenu
          catalog={ctx.catalog}
          taken={ctx.taken}
          disabled={ctx.disabled}
          onAdd={(step) => onChange([...steps, step])}
        />
      </li>
    </ol>
  )
}

function StepCard({
  step,
  number,
  path,
  ctx,
  onChange,
  onRemove,
  onMove,
  first,
  last,
}: {
  step: Step
  number: number
  path: string
  ctx: Context
  onChange: (step: Step) => void
  onRemove: () => void
  onMove: (delta: number) => void
  first: boolean
  last: boolean
}) {
  const id = useId()
  const action = ctx.catalog.actions.find((a) => a.type === step.type)
  const errorsHere = Object.entries(ctx.errors).filter(
    ([key]) =>
      key === path ||
      (key.startsWith(`${path}.`) &&
        !key.slice(path.length + 1).match(/^(then|else)\./))
  )
  const setParam = (key: string, value: unknown) => {
    const params = { ...(step.params ?? {}) }
    if (value === undefined || value === "") delete params[key]
    else params[key] = value
    onChange({ ...step, params })
  }
  return (
    <div
      className="rounded-lg border bg-card p-4 data-[invalid=true]:border-destructive"
      data-invalid={errorsHere.length > 0}
    >
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="secondary">{number}</Badge>
        <span className="font-medium">{action?.label ?? step.type}</span>
        <code className="text-xs text-muted-foreground">steps.{step.id}</code>
        <div className="ml-auto flex items-center gap-1">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Nach oben"
            disabled={first || ctx.disabled}
            onClick={() => onMove(-1)}
          >
            <ArrowUpIcon aria-hidden />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Nach unten"
            disabled={last || ctx.disabled}
            onClick={() => onMove(1)}
          >
            <ArrowDownIcon aria-hidden />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Schritt entfernen"
            disabled={ctx.disabled}
            onClick={onRemove}
          >
            <Trash2Icon aria-hidden />
          </Button>
        </div>
      </div>
      {action?.description && (
        <p className="mt-1 text-sm text-muted-foreground">
          {action.description}
        </p>
      )}

      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <Label htmlFor={`${id}-name`}>Bezeichnung</Label>
          <Input
            id={`${id}-name`}
            value={step.name ?? ""}
            placeholder={action?.label}
            disabled={ctx.disabled}
            onChange={(e) =>
              onChange({ ...step, name: e.target.value || undefined })
            }
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor={`${id}-id`}>ID für Ausdrücke</Label>
          <Input
            id={`${id}-id`}
            value={step.id}
            className="font-mono text-xs"
            disabled={ctx.disabled}
            aria-invalid={!!ctx.errors[`${path}.id`]}
            onChange={(e) => onChange({ ...step, id: e.target.value.trim() })}
          />
        </div>
      </div>

      {(step.type === "if" || step.type === "filter") && (
        <div className="mt-3 space-y-2">
          <p className="text-sm font-medium">
            {step.type === "if" ? "Bedingung" : "Fortfahren nur, wenn"}
          </p>
          <ConditionEditor
            value={step.when}
            operators={ctx.catalog.operators}
            disabled={ctx.disabled}
            onChange={(when) => onChange({ ...step, when })}
            emptyLabel="Bitte mindestens eine Regel anlegen."
          />
        </div>
      )}

      {step.type === "set" && (
        <MapField
          label="Variablen (vars.<name>)"
          value={(step.params?.values as Record<string, unknown>) ?? {}}
          disabled={ctx.disabled}
          onChange={(values) => setParam("values", values)}
        />
      )}

      {step.type !== "set" && (action?.params?.length ?? 0) > 0 && (
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {action!.params!.map((param) => (
            <ParamField
              key={param.key}
              param={param}
              value={step.params?.[param.key]}
              error={ctx.errors[`${path}.params.${param.key}`]}
              disabled={ctx.disabled}
              onChange={(value) => setParam(param.key, value)}
            />
          ))}
        </div>
      )}

      {step.type === "if" && (
        <div className="mt-4 grid gap-4 lg:grid-cols-2">
          {(["then", "else"] as const).map((branch) => (
            <div key={branch} className="rounded-md border border-dashed p-3">
              <p className="mb-2 flex items-center gap-1.5 text-sm font-medium">
                <GitBranchIcon aria-hidden className="size-4" />
                {branch === "then" ? "Dann" : "Sonst"}
              </p>
              <StepList
                steps={step[branch] ?? []}
                path={`${path}.${branch}`}
                ctx={ctx}
                onChange={(steps) => onChange({ ...step, [branch]: steps })}
              />
            </div>
          ))}
        </div>
      )}

      {!["if", "filter", "stop"].includes(step.type) && (
        <label className="mt-3 flex items-center gap-2 text-sm">
          <Switch
            checked={!!step.continueOnError}
            disabled={ctx.disabled}
            onCheckedChange={(checked) =>
              onChange({ ...step, continueOnError: checked || undefined })
            }
          />
          Bei Fehler weitermachen
        </label>
      )}

      {errorsHere.length > 0 && (
        <ul role="alert" className="mt-3 space-y-0.5 text-sm text-destructive">
          {errorsHere.map(([key, message]) => (
            <li key={key}>{message}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

function text(value: unknown) {
  if (value === undefined || value === null) return ""
  return typeof value === "string" ? value : JSON.stringify(value, null, 2)
}

function ParamField({
  param,
  value,
  error,
  disabled,
  onChange,
}: {
  param: Param
  value: unknown
  error?: string
  disabled?: boolean
  onChange: (value: unknown) => void
}) {
  const id = useId()
  const label = (
    <Label htmlFor={id}>
      {param.label}
      {param.required && <span aria-hidden> *</span>}
    </Label>
  )
  const help = (param.help || error) && (
    <p
      className={
        error ? "text-xs text-destructive" : "text-xs text-muted-foreground"
      }
    >
      {error || param.help}
    </p>
  )
  const placeholder =
    typeof param.default === "string" ? param.default : undefined

  if (param.lookup && (param.type === "id" || param.type === "string")) {
    const current = text(value)
    return (
      <div className="space-y-1">
        {label}
        <LookupField
          id={id}
          kind={param.lookup}
          value={current}
          fallback={placeholder}
          disabled={disabled}
          invalid={!!error}
          onChange={onChange}
        />
        {help}
      </div>
    )
  }

  switch (param.type) {
    case "boolean": {
      const checked =
        value === undefined
          ? param.default === true
          : value === true || value === "true"
      return (
        <div className="flex items-center gap-2 self-end text-sm">
          <Switch
            id={id}
            checked={checked}
            disabled={disabled}
            onCheckedChange={(next) => onChange(next)}
          />
          {label}
        </div>
      )
    }
    case "select": {
      const current = text(value) || text(param.default)
      const isExpr = current.includes("{{")
      return (
        <div className="space-y-1">
          {label}
          {isExpr ? (
            <Input
              id={id}
              value={current}
              className="font-mono text-xs"
              disabled={disabled}
              onChange={(e) => onChange(e.target.value)}
            />
          ) : (
            <OptionSelect
              id={id}
              value={current}
              disabled={disabled}
              onValueChange={(next) => onChange(next)}
            >
              {!param.required && <option value="">–</option>}
              {(param.options ?? []).map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </OptionSelect>
          )}
          {help}
        </div>
      )
    }
    case "text":
    case "json":
      return (
        <div className="space-y-1 sm:col-span-2">
          {label}
          <Textarea
            id={id}
            rows={param.type === "json" ? 5 : 3}
            className={param.type === "json" ? "font-mono text-xs" : undefined}
            value={text(value)}
            placeholder={placeholder}
            disabled={disabled}
            aria-invalid={!!error}
            onChange={(e) => {
              const raw = e.target.value
              if (param.type === "json") {
                try {
                  onChange(raw.trim() ? JSON.parse(raw) : undefined)
                  return
                } catch {
                  // Unfertiges JSON bleibt als Text stehen; die API meldet Fehler beim Speichern.
                }
              }
              onChange(raw)
            }}
          />
          {help}
        </div>
      )
    case "map":
      return (
        <div className="sm:col-span-2">
          <MapField
            label={param.label}
            value={(value as Record<string, unknown>) ?? {}}
            disabled={disabled}
            onChange={(next) =>
              onChange(Object.keys(next).length ? next : undefined)
            }
          />
          {help}
        </div>
      )
    default:
      return (
        <div className="space-y-1">
          {label}
          <Input
            id={id}
            value={text(value)}
            placeholder={
              placeholder ??
              (param.type === "id" ? "ID oder Ausdruck" : undefined)
            }
            className={param.type === "id" ? "font-mono text-xs" : undefined}
            inputMode={param.type === "number" ? "decimal" : undefined}
            disabled={disabled}
            aria-invalid={!!error}
            onChange={(e) => {
              const raw = e.target.value
              if (
                param.type === "number" &&
                raw.trim() &&
                !raw.includes("{{") &&
                !Number.isNaN(Number(raw))
              ) {
                onChange(Number(raw))
              } else {
                onChange(raw)
              }
            }}
          />
          {help}
        </div>
      )
  }
}

function MapField({
  label,
  value,
  disabled,
  onChange,
}: {
  label: string
  value: Record<string, unknown>
  disabled?: boolean
  onChange: (value: Record<string, unknown>) => void
}) {
  const entries = Object.entries(value)
  const set = (next: [string, unknown][]) => onChange(Object.fromEntries(next))
  return (
    <div className="mt-3 space-y-2">
      <p className="text-sm font-medium">{label}</p>
      {entries.map(([key, val], index) => (
        <div
          key={index}
          className="grid gap-2 sm:grid-cols-[12rem_minmax(0,1fr)_auto]"
        >
          <Input
            aria-label="Name"
            value={key}
            className="font-mono text-xs"
            disabled={disabled}
            onChange={(e) =>
              set(
                entries.map((entry, i) =>
                  i === index ? [e.target.value, entry[1]] : entry
                )
              )
            }
          />
          <Input
            aria-label="Wert"
            value={text(val)}
            className="font-mono text-xs"
            disabled={disabled}
            onChange={(e) =>
              set(
                entries.map((entry, i) =>
                  i === index ? [entry[0], e.target.value] : entry
                )
              )
            }
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Eintrag entfernen"
            disabled={disabled}
            onClick={() => set(entries.filter((_, i) => i !== index))}
          >
            <Trash2Icon aria-hidden />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={disabled}
        onClick={() => {
          let name = "feld"
          for (let i = 2; name in value; i++) name = `feld_${i}`
          set([...entries, [name, ""]])
        }}
      >
        <PlusIcon aria-hidden /> Eintrag
      </Button>
    </div>
  )
}
