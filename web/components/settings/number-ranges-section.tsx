"use client"

import { HashIcon, PencilIcon } from "lucide-react"
import { useState } from "react"

import { saveNumberRange } from "./company-branding-actions"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextField } from "@/components/field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import type { NumberRange } from "@/lib/api"

const RESET_LABELS: Record<NumberRange["resetPeriod"], string> = {
  never: "Nie (fortlaufend)",
  yearly: "Jährlich",
  monthly: "Monatlich",
}

const PLACEHOLDERS = [
  { token: "{JAHR}", label: "Jahr (4-stellig)" },
  { token: "{JAHR2}", label: "Jahr (2-stellig)" },
  { token: "{MONAT}", label: "Monat (01–12)" },
  { token: "{TAG}", label: "Tag (01–31)" },
  { token: "{NR}", label: "Laufnummer" },
  { token: "{NR:4}", label: "4-stellige Nr." },
  { token: "{NR:5}", label: "5-stellige Nr." },
]

function previewPattern(pattern: string, seq: number, minDigits: number) {
  const now = new Date()
  const yyyy = String(now.getFullYear())
  const yy = yyyy.slice(-2)
  const mm = String(now.getMonth() + 1).padStart(2, "0")
  const dd = String(now.getDate()).padStart(2, "0")
  const safeDigits = Math.max(1, Math.min(8, minDigits || 4))
  const safeSeq = Math.max(1, seq || 1)
  let out = pattern
    .replaceAll("{JAHR}", yyyy)
    .replaceAll("{JAHR2}", yy)
    .replaceAll("{MONAT}", mm)
    .replaceAll("{TAG}", dd)
    .replaceAll("{YEAR}", yyyy)
    .replaceAll("{MONTH}", mm)
    .replaceAll("{DAY}", dd)
  let matched = false
  out = out.replace(/\{NR(?::([1-8]))?\}/g, (_, d) => {
    matched = true
    const digits = d ? Number(d) : safeDigits
    return String(safeSeq).padStart(digits, "0")
  })
  if (!matched) {
    out = `${out}-${String(safeSeq).padStart(safeDigits, "0")}`
  }
  return out
}

function RangeEditFields({ range }: { range: NumberRange }) {
  const [pattern, setPattern] = useState(range.pattern)
  const [minDigits, setMinDigits] = useState(String(range.minDigits))
  const [nextValue, setNextValue] = useState(String(range.nextValue))

  const livePreview = previewPattern(
    pattern,
    Number(nextValue) || 1,
    Number(minDigits) || 4
  )

  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <TextField
          name="pattern"
          label="Nummern-Muster"
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          required
          hint="Muss {NR} oder {NR:N} enthalten (max. 64 Zeichen)."
        />
        <div className="flex flex-wrap gap-1.5">
          {PLACEHOLDERS.map((p) => (
            <Button
              key={p.token}
              type="button"
              size="xs"
              variant="outline"
              title={p.label}
              onClick={() => setPattern((prev) => `${prev}${p.token}`)}
            >
              {p.token}
            </Button>
          ))}
        </div>
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          name="minDigits"
          label="Mindeststellen ({NR})"
          type="number"
          min={1}
          max={8}
          value={minDigits}
          onChange={(e) => setMinDigits(e.target.value)}
          required
        />
        <TextField
          name="nextValue"
          label="Startwert / Nächster Zähler"
          type="number"
          min={1}
          value={nextValue}
          onChange={(e) => setNextValue(e.target.value)}
          required
        />
      </div>

      <SelectField
        name="resetPeriod"
        label="Zähler zurücksetzen"
        defaultValue={range.resetPeriod}
      >
        <option value="never">Nie (fortlaufend)</option>
        <option value="yearly">Jährlich (1. Januar)</option>
        <option value="monthly">Monatlich (1. des Monats)</option>
      </SelectField>

      <div className="flex items-center justify-between rounded-lg border bg-muted/40 px-3.5 py-2.5 text-sm">
        <span className="text-muted-foreground">Live-Vorschau:</span>
        <code className="font-mono font-semibold text-foreground">
          {livePreview}
        </code>
      </div>
    </div>
  )
}

export function NumberRangesSection({ ranges }: { ranges: NumberRange[] }) {
  return (
    <Card className="w-full">
      <CardHeader>
        <div className="flex items-center gap-2">
          <HashIcon className="size-4 text-primary" />
          <CardTitle className="text-base">
            Nummernkreise &amp; dynamische Platzhalter
          </CardTitle>
        </div>
        <CardDescription>
          Konfiguriere eigene Muster für Kundennummern, Artikelnummern,
          Projekte, Angebote, Rechnungen, Geschäftsbriefe und alle weiteren
          Belege. Verfügbare Platzhalter: <code>{"{JAHR}"}</code>,{" "}
          <code>{"{JAHR2}"}</code>, <code>{"{MONAT}"}</code>,{" "}
          <code>{"{TAG}"}</code>, <code>{"{NR}"}</code> und{" "}
          <code>{"{NR:4}"}</code>.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <DataTable
          columns={[
            "Bereich",
            "Muster",
            "Zurücksetzen",
            "Nächster Zähler",
            "Vorschau",
            "",
          ]}
          empty="Keine Nummernkreise vorhanden."
          rows={ranges.map((range) => [
            <div key="l" className="flex items-center gap-2 font-medium">
              <span>{range.label}</span>
              {range.configured && (
                <Badge variant="secondary" className="text-[11px]">
                  Angepasst
                </Badge>
              )}
            </div>,
            <code key="p" className="font-mono text-xs">
              {range.pattern}
            </code>,
            RESET_LABELS[range.resetPeriod] ?? range.resetPeriod,
            <span key="n" className="tabular-nums">
              {range.nextValue}
            </span>,
            <Badge key="v" variant="outline" className="font-mono">
              {range.preview}
            </Badge>,
            <div key="a" className="flex justify-end">
              <CreateDialog
                icon={<PencilIcon />}
                trigger={`${range.label} bearbeiten`}
                title={`Nummernkreis: ${range.label}`}
                description="Muster, Stellenanzahl, Zählerstart und Reset-Zyklus anpassen."
                action={saveNumberRange.bind(null, range.kind)}
                submit="Speichern"
              >
                <RangeEditFields range={range} />
              </CreateDialog>
            </div>,
          ])}
        />
      </CardContent>
    </Card>
  )
}
