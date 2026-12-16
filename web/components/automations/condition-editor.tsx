"use client"

import { PlusIcon, Trash2Icon } from "lucide-react"

import { OptionSelect } from "@/components/option-select"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

import { operatorLabels, unaryOperators, type Condition } from "./model"

type Rule = { left?: unknown; op?: string; right?: unknown }

function asText(value: unknown) {
  if (value === undefined || value === null) return ""
  return typeof value === "string" ? value : JSON.stringify(value)
}

/** Liest eine Bedingung als Liste einfacher Vergleiche mit „alle“ oder „mindestens eine“. */
function split(condition?: Condition): { mode: "all" | "any"; rules: Rule[] } {
  if (!condition) return { mode: "all", rules: [] }
  if (condition.any?.length) return { mode: "any", rules: condition.any }
  if (condition.all?.length) return { mode: "all", rules: condition.all }
  if (condition.op) return { mode: "all", rules: [condition] }
  return { mode: "all", rules: [] }
}

function join(mode: "all" | "any", rules: Rule[]): Condition | undefined {
  const clean = rules.map(({ left, op, right }) =>
    op && unaryOperators.includes(op) ? { left, op } : { left, op, right }
  )
  if (clean.length === 0) return undefined
  if (clean.length === 1 && mode === "all") return clean[0]
  return mode === "all" ? { all: clean } : { any: clean }
}

/** Ob die Bedingung im Formular darstellbar ist (sonst nur im JSON). */
export function isSimpleCondition(condition?: Condition) {
  const { rules } = split(condition)
  return rules.every(
    (rule) =>
      !("all" in rule) && !("any" in rule) && !("not" in rule) && !!rule.op
  )
}

export function ConditionEditor({
  value,
  onChange,
  operators,
  disabled,
  emptyLabel = "Keine Bedingung – immer erfüllt.",
}: {
  value?: Condition
  onChange: (value: Condition | undefined) => void
  operators: string[]
  disabled?: boolean
  emptyLabel?: string
}) {
  if (!isSimpleCondition(value)) {
    return (
      <p className="text-sm text-muted-foreground">
        Diese Bedingung ist verschachtelt. Bearbeite sie in der JSON-Ansicht.
      </p>
    )
  }
  const { mode, rules } = split(value)
  const update = (next: Rule[], nextMode = mode) =>
    onChange(join(nextMode, next))

  return (
    <div className="space-y-2">
      {rules.length > 1 && (
        <div className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">Erfüllt, wenn</span>
          <OptionSelect
            size="sm"
            className="w-auto"
            aria-label="Verknüpfung"
            value={mode}
            disabled={disabled}
            onValueChange={(next) => update(rules, next as "all" | "any")}
          >
            <option value="all">alle Regeln</option>
            <option value="any">mindestens eine Regel</option>
          </OptionSelect>
          <span className="text-muted-foreground">zutreffen</span>
        </div>
      )}
      {rules.length === 0 && (
        <p className="text-sm text-muted-foreground">{emptyLabel}</p>
      )}
      {rules.map((rule, index) => (
        <div
          key={index}
          className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_11rem_minmax(0,1fr)_auto]"
        >
          <Input
            aria-label="Wert"
            placeholder="{{ trigger.object.priority }}"
            className="font-mono text-xs"
            value={asText(rule.left)}
            disabled={disabled}
            onChange={(event) =>
              update(
                rules.map((r, i) =>
                  i === index ? { ...r, left: event.target.value } : r
                )
              )
            }
          />
          <OptionSelect
            aria-label="Vergleich"
            value={rule.op ?? "eq"}
            disabled={disabled}
            onValueChange={(op) =>
              update(rules.map((r, i) => (i === index ? { ...r, op } : r)))
            }
          >
            {operators.map((op) => (
              <option key={op} value={op}>
                {operatorLabels[op] ?? op}
              </option>
            ))}
          </OptionSelect>
          {unaryOperators.includes(rule.op ?? "") ? (
            <span className="hidden sm:block" />
          ) : (
            <Input
              aria-label="Vergleichswert"
              placeholder="high"
              className="font-mono text-xs"
              value={asText(rule.right)}
              disabled={disabled}
              onChange={(event) =>
                update(
                  rules.map((r, i) =>
                    i === index ? { ...r, right: event.target.value } : r
                  )
                )
              }
            />
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Regel entfernen"
            disabled={disabled}
            onClick={() => update(rules.filter((_, i) => i !== index))}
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
        onClick={() => update([...rules, { left: "", op: "eq", right: "" }])}
      >
        <PlusIcon aria-hidden /> Regel
      </Button>
    </div>
  )
}
