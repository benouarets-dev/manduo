"use client"

import { useSortable } from "@dnd-kit/sortable"
import { CSS } from "@dnd-kit/utilities"
import {
  CopyIcon,
  EllipsisIcon,
  GripVerticalIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react"
import * as React from "react"

import { rangeLabels } from "@/components/reporting/format"
import { PanelChart } from "@/components/reporting/panel-chart"
import { useMetric } from "@/components/reporting/use-metric"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Skeleton } from "@/components/ui/skeleton"
import type { ReportingMetric, ReportingPanel, ReportingRange } from "@/lib/api"
import { cn } from "@/lib/utils"

/** Rasterhöhe einer Zeile und Abstand; muss zur Klasse des Rasters passen. */
export const rowHeight = 140
export const gridGap = 16

export function PanelBody({
  panel,
  metric,
  range,
  generation,
}: {
  panel: ReportingPanel
  metric?: ReportingMetric
  range: ReportingRange
  generation: number
}) {
  const state = useMetric(panel.metric, range, generation)
  if (!metric) {
    return (
      <p className="text-sm text-muted-foreground">
        Diese Kennzahl steht nicht mehr zur Verfügung.
      </p>
    )
  }
  if (state.status === "loading") {
    return <Skeleton className="h-full min-h-12 w-full" />
  }
  if (state.status === "error") {
    return <p className="text-sm text-destructive">{state.error}</p>
  }
  return (
    <PanelChart result={state.result} visualization={panel.visualization} />
  )
}

export function PanelCard({
  panel,
  metric,
  dashboardRange,
  generation,
  editing,
  grid,
  onEdit,
  onDuplicate,
  onRemove,
  onResize,
}: {
  panel: ReportingPanel
  metric?: ReportingMetric
  dashboardRange: ReportingRange
  generation: number
  editing: boolean
  grid: React.RefObject<HTMLDivElement | null>
  onEdit: () => void
  onDuplicate: () => void
  onRemove: () => void
  onResize: (width: number, height: number) => void
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: panel.id, disabled: !editing })
  const override = panel.range as ReportingRange | ""
  const range = override || dashboardRange
  const title = panel.title || metric?.label || "Karte"

  function startResize(event: React.PointerEvent<HTMLButtonElement>) {
    const element = grid.current
    if (!element) return
    event.preventDefault()
    const colStep = (element.clientWidth + gridGap) / 12
    const rowStep = rowHeight + gridGap
    const start = { x: event.clientX, y: event.clientY }
    const from = { width: panel.width, height: panel.height }
    const target = event.currentTarget
    target.setPointerCapture(event.pointerId)
    let last = from
    const move = (e: PointerEvent) => {
      const width = Math.min(
        12,
        Math.max(2, Math.round(from.width + (e.clientX - start.x) / colStep))
      )
      const height = Math.min(
        4,
        Math.max(1, Math.round(from.height + (e.clientY - start.y) / rowStep))
      )
      if (width !== last.width || height !== last.height) {
        last = { width, height }
        onResize(width, height)
      }
    }
    const end = () => {
      target.removeEventListener("pointermove", move)
      target.removeEventListener("pointerup", end)
      target.removeEventListener("pointercancel", end)
    }
    target.addEventListener("pointermove", move)
    target.addEventListener("pointerup", end)
    target.addEventListener("pointercancel", end)
  }

  function resizeByKey(event: React.KeyboardEvent<HTMLButtonElement>) {
    const steps: Record<string, [number, number]> = {
      ArrowRight: [1, 0],
      ArrowLeft: [-1, 0],
      ArrowDown: [0, 1],
      ArrowUp: [0, -1],
    }
    const step = steps[event.key]
    if (!step) return
    event.preventDefault()
    onResize(
      Math.min(12, Math.max(2, panel.width + step[0])),
      Math.min(4, Math.max(1, panel.height + step[1]))
    )
  }

  return (
    <section
      ref={setNodeRef}
      aria-label={title}
      style={
        {
          "--w": panel.width,
          "--h": panel.height,
          transform: CSS.Translate.toString(transform),
          transition: transition,
        } as React.CSSProperties
      }
      className={cn(
        "group/panel relative [grid-row:span_var(--h)/span_var(--h)] flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-4 text-card-foreground md:[grid-column:span_var(--w)/span_var(--w)]",
        editing && "border-dashed",
        isDragging && "z-10 opacity-80 shadow-lg"
      )}
    >
      <header className="flex min-w-0 items-start gap-2">
        {editing && (
          <button
            type="button"
            aria-label={`${title} verschieben`}
            className="-ml-1 cursor-grab touch-none rounded p-0.5 text-muted-foreground hover:bg-muted active:cursor-grabbing"
            {...attributes}
            {...listeners}
          >
            <GripVerticalIcon className="size-4" aria-hidden />
          </button>
        )}
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-sm font-medium">{title}</h3>
          <p className="truncate text-xs text-muted-foreground">
            {metric && !metric.timeBound
              ? "Stichtag heute"
              : rangeLabels[range]}
          </p>
        </div>
        {override && metric?.timeBound && (
          <Badge variant="outline" className="shrink-0">
            Eigener Zeitraum
          </Badge>
        )}
        {editing && (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={`Aktionen für ${title}`}
                />
              }
            >
              <EllipsisIcon aria-hidden />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuItem onClick={onEdit}>
                <PencilIcon aria-hidden /> Bearbeiten
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onDuplicate}>
                <CopyIcon aria-hidden /> Duplizieren
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onClick={onRemove}>
                <Trash2Icon aria-hidden /> Entfernen
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </header>
      <div className="min-h-0 flex-1">
        <PanelBody
          panel={panel}
          metric={metric}
          range={range}
          generation={generation}
        />
      </div>
      {editing && (
        <button
          type="button"
          aria-label={`Größe von ${title} ändern (Pfeiltasten)`}
          title="Ziehen, um die Größe zu ändern"
          onPointerDown={startResize}
          onKeyDown={resizeByKey}
          className="absolute right-1 bottom-1 hidden size-5 cursor-se-resize touch-none items-end justify-end rounded text-muted-foreground hover:text-foreground focus-visible:text-foreground md:flex"
        >
          <svg viewBox="0 0 10 10" className="size-3" aria-hidden>
            <path
              d="M9 1 1 9M9 5 5 9"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </svg>
        </button>
      )}
    </section>
  )
}
