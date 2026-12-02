"use client"

import * as React from "react"

import {
  defaultPanel,
  rangeLabels,
  visualizationLabels,
  visualizationsFor,
} from "@/components/reporting/format"
import { PanelBody, rowHeight } from "@/components/reporting/panel-card"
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
import { OptionSelect } from "@/components/ui/option-select"
import type {
  ReportingMetric,
  ReportingPanel,
  ReportingRange,
  ReportingVisualization,
} from "@/lib/api"

const widths: [number, string][] = [
  [3, "Viertel"],
  [4, "Drittel"],
  [6, "Hälfte"],
  [8, "Zwei Drittel"],
  [12, "Volle Breite"],
]
const heights: [number, string][] = [
  [1, "Klein"],
  [2, "Mittel"],
  [3, "Groß"],
  [4, "Sehr groß"],
]

/** Anlegen und Bearbeiten einer Karte mit Live-Vorschau. */
export function PanelDialog({
  open,
  onOpenChange,
  panel,
  metrics,
  ranges,
  dashboardRange,
  generation,
  onSave,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Ohne Karte wird eine neue angelegt. */
  panel: ReportingPanel | null
  metrics: ReportingMetric[]
  ranges: ReportingRange[]
  dashboardRange: ReportingRange
  generation: number
  onSave: (panel: ReportingPanel) => void
}) {
  const [draft, setDraft] = React.useState<ReportingPanel>(
    () => panel ?? defaultPanel(metrics[0])
  )
  const metric = metrics.find((m) => m.id === draft.metric)
  const options = metric ? visualizationsFor[metric.kind] : []
  const range = (draft.range as ReportingRange | "") || dashboardRange

  function changeMetric(id: string) {
    const next = metrics.find((m) => m.id === id)
    if (!next) return
    setDraft((d) => {
      const fits = visualizationsFor[next.kind].includes(d.visualization)
      return {
        ...d,
        metric: id,
        visualization: fits ? d.visualization : visualizationsFor[next.kind][0],
        range: next.timeBound ? d.range : "",
      }
    })
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>
            {panel ? "Karte bearbeiten" : "Karte hinzufügen"}
          </DialogTitle>
          <DialogDescription>
            Wähle eine Kennzahl und wie sie dargestellt wird. Die Vorschau zeigt
            echte Werte.
          </DialogDescription>
        </DialogHeader>
        <form
          id="reporting-panel"
          className="grid gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]"
          onSubmit={(event) => {
            event.preventDefault()
            onSave({ ...draft, title: draft.title.trim() })
          }}
        >
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="panel-metric">Kennzahl</Label>
              <OptionSelect
                id="panel-metric"
                className="w-full"
                value={draft.metric}
                onValueChange={changeMetric}
              >
                {metrics.map((m) => (
                  <option key={m.id} value={m.id}>
                    {`${m.group} · ${m.label}`}
                  </option>
                ))}
              </OptionSelect>
              {metric && (
                <p className="text-xs text-muted-foreground">
                  {metric.description}
                </p>
              )}
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="panel-visualization">Darstellung</Label>
              <OptionSelect
                id="panel-visualization"
                className="w-full"
                value={draft.visualization}
                onValueChange={(v) =>
                  setDraft((d) => ({
                    ...d,
                    visualization: v as ReportingVisualization,
                  }))
                }
              >
                {options.map((v) => (
                  <option key={v} value={v}>
                    {visualizationLabels[v]}
                  </option>
                ))}
              </OptionSelect>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="panel-title">Titel</Label>
              <Input
                id="panel-title"
                value={draft.title}
                maxLength={120}
                placeholder={metric?.label}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, title: e.target.value }))
                }
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="panel-range">Zeitraum</Label>
              <OptionSelect
                id="panel-range"
                className="w-full"
                value={draft.range}
                disabled={!metric?.timeBound}
                onValueChange={(v) => setDraft((d) => ({ ...d, range: v }))}
              >
                <option value="">
                  {`Wie Dashboard (${rangeLabels[dashboardRange]})`}
                </option>
                {ranges.map((r) => (
                  <option key={r} value={r}>
                    {rangeLabels[r]}
                  </option>
                ))}
              </OptionSelect>
              {metric && !metric.timeBound && (
                <p className="text-xs text-muted-foreground">
                  Diese Kennzahl zeigt immer den Stand von heute.
                </p>
              )}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="panel-width">Breite</Label>
                <OptionSelect
                  id="panel-width"
                  className="w-full"
                  value={String(draft.width)}
                  onValueChange={(v) =>
                    setDraft((d) => ({ ...d, width: Number(v) }))
                  }
                >
                  {!widths.some(([w]) => w === draft.width) && (
                    <option value={String(draft.width)}>
                      {`${draft.width} von 12 Spalten`}
                    </option>
                  )}
                  {widths.map(([w, label]) => (
                    <option key={w} value={String(w)}>
                      {label}
                    </option>
                  ))}
                </OptionSelect>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="panel-height">Höhe</Label>
                <OptionSelect
                  id="panel-height"
                  className="w-full"
                  value={String(draft.height)}
                  onValueChange={(v) =>
                    setDraft((d) => ({ ...d, height: Number(v) }))
                  }
                >
                  {heights.map(([h, label]) => (
                    <option key={h} value={String(h)}>
                      {label}
                    </option>
                  ))}
                </OptionSelect>
              </div>
            </div>
          </div>
          <div className="min-w-0 space-y-1.5">
            <span className="text-sm font-medium">Vorschau</span>
            <div
              className="flex flex-col gap-3 rounded-xl border bg-card p-4"
              style={{ height: Math.min(draft.height, 2) * rowHeight + 60 }}
            >
              <div>
                <h3 className="truncate text-sm font-medium">
                  {draft.title.trim() || metric?.label}
                </h3>
                <p className="text-xs text-muted-foreground">
                  {metric && !metric.timeBound
                    ? "Stichtag heute"
                    : rangeLabels[range]}
                </p>
              </div>
              <div className="min-h-0 flex-1">
                <PanelBody
                  panel={draft}
                  metric={metric}
                  range={range}
                  generation={generation}
                />
              </div>
            </div>
          </div>
        </form>
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Abbrechen
          </Button>
          <Button type="submit" form="reporting-panel" disabled={!metric}>
            {panel ? "Übernehmen" : "Hinzufügen"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
