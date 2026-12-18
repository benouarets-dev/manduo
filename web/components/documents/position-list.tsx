"use client"

import {
  ArrowDownIcon,
  ArrowUpIcon,
  GripVerticalIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react"
import * as React from "react"

import {
  formatDocumentQty,
  formatEUR,
  InventoryArticlePicker,
  PaperPositionDiscount,
} from "@/components/documents/studio-controls"
import { Badge } from "@/components/ui/badge"
import type { Article } from "@/lib/api"

/** Stabiler Schlüssel je Position (bleibt beim Umsortieren an der Zeile). */
export function makeRowKey(seed?: string): string {
  return `${seed ?? "row"}-${Math.random().toString(36).slice(2, 9)}`
}

/** Ziehen-zum-Umsortieren-Zustand, gemeinsam für Seitenleiste und Papier. */
export type PositionDrag = {
  dragIndex: number | null
  isDragTarget: (idx: number) => boolean
  handlers: (idx: number) => {
    onDragStart: (e: React.DragEvent) => void
    onDragOver: (e: React.DragEvent) => void
    onDrop: (e: React.DragEvent) => void
    onDragEnd: () => void
  }
}

export function usePositionDrag(
  moveRow: (fromIdx: number, toIdx: number) => void
): PositionDrag {
  const [dragIndex, setDragIndex] = React.useState<number | null>(null)
  const [dragOverIndex, setDragOverIndex] = React.useState<number | null>(null)
  return {
    dragIndex,
    isDragTarget: (idx) =>
      dragOverIndex === idx && dragIndex !== null && dragIndex !== idx,
    handlers: (idx) => ({
      onDragStart: (e) => {
        setDragIndex(idx)
        e.dataTransfer.effectAllowed = "move"
        e.dataTransfer.setData("text/plain", String(idx))
      },
      onDragOver: (e) => {
        e.preventDefault()
        e.dataTransfer.dropEffect = "move"
        if (dragOverIndex !== idx) setDragOverIndex(idx)
      },
      onDrop: (e) => {
        e.preventDefault()
        if (dragIndex !== null && dragIndex !== idx) {
          moveRow(dragIndex, idx)
        }
        setDragIndex(null)
        setDragOverIndex(null)
      },
      onDragEnd: () => {
        setDragIndex(null)
        setDragOverIndex(null)
      },
    }),
  }
}

export type SidebarPosition = {
  key: string
  title: string
  articleNumber?: string
  qtyMilli: number
  unit: string
  priceCents: number
  /** Positionsrabatt; nur angezeigt, wenn gesetzt und > 0. */
  discountCents?: number
  lineNet: number
  optional?: boolean
}

/**
 * Positionsliste der Studio-Seitenleiste: Ziehen zum Umsortieren,
 * Klick/Stift zum Bearbeiten, Pfeile zum Verschieben und Entfernen.
 */
export function PositionSidebarList({
  positions,
  drag,
  onEdit,
  onMove,
  onRemove,
  showOptional = false,
  editIncludesDiscount = false,
}: {
  positions: SidebarPosition[]
  drag: PositionDrag
  onEdit: (idx: number) => void
  onMove: (fromIdx: number, toIdx: number) => void
  onRemove: (idx: number) => void
  /** Angebot: Titelzeile mit „Optional“-Badge und durchgestrichenem Betrag. */
  showOptional?: boolean
  /** Rechnung: Bearbeiten-Knopf nennt den Rabatt mit. */
  editIncludesDiscount?: boolean
}) {
  if (positions.length === 0) return null
  return (
    <div className="flex flex-col gap-2 pt-1">
      {positions.map((row, idx) => {
        const isDragTarget = drag.isDragTarget(idx)
        const title = `${idx + 1}. ${row.title}`
        return (
          // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
          <div
            key={row.key}
            draggable
            {...drag.handlers(idx)}
            onClick={() => onEdit(idx)}
            className={`group flex cursor-pointer flex-col gap-1.5 rounded-lg border bg-muted/20 p-2.5 text-xs transition-all hover:border-primary/50 hover:bg-muted/40 ${
              isDragTarget ? "border-primary ring-2 ring-primary/30" : ""
            } ${drag.dragIndex === idx ? "opacity-50" : ""}`}
          >
            <div className="flex items-start justify-between gap-1.5">
              <div className="flex min-w-0 items-start gap-1.5">
                {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile */}
                <span
                  title="Ziehen zum Umsortieren"
                  onClick={(e) => e.stopPropagation()}
                  className="mt-0.5 cursor-grab text-muted-foreground/70 hover:text-foreground active:cursor-grabbing pointer-coarse:hidden"
                >
                  <GripVerticalIcon className="size-3.5" />
                </span>
                <div className="min-w-0">
                  {showOptional ? (
                    <div className="flex items-center gap-1.5">
                      <span className="truncate font-semibold">{title}</span>
                      {row.optional && (
                        <Badge
                          variant="outline"
                          className="shrink-0"
                        >
                          Optional
                        </Badge>
                      )}
                    </div>
                  ) : (
                    <div className="truncate font-semibold">{title}</div>
                  )}
                  {row.articleNumber && (
                    <div className="font-mono text-xs text-muted-foreground">
                      Art.-Nr. {row.articleNumber}
                    </div>
                  )}
                </div>
              </div>
              {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile */}
              <div
                className="flex shrink-0 items-center gap-0.5"
                onClick={(e) => e.stopPropagation()}
              >
                <button
                  type="button"
                  onClick={() => onEdit(idx)}
                  aria-label={
                    editIncludesDiscount
                      ? `Position ${idx + 1} und Rabatt bearbeiten`
                      : `Position ${idx + 1} bearbeiten`
                  }
                  title={
                    editIncludesDiscount
                      ? "Position und Rabatt bearbeiten"
                      : undefined
                  }
                  className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                  <PencilIcon className="size-3" />
                </button>
                <button
                  type="button"
                  disabled={idx === 0}
                  onClick={() => onMove(idx, idx - 1)}
                  aria-label={`Position ${idx + 1} nach oben`}
                  className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                >
                  <ArrowUpIcon className="size-3" />
                </button>
                <button
                  type="button"
                  disabled={idx === positions.length - 1}
                  onClick={() => onMove(idx, idx + 1)}
                  aria-label={`Position ${idx + 1} nach unten`}
                  className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                >
                  <ArrowDownIcon className="size-3" />
                </button>
                <button
                  type="button"
                  onClick={() => onRemove(idx)}
                  aria-label={`Position ${idx + 1} entfernen`}
                  className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                >
                  <Trash2Icon className="size-3.5" />
                </button>
              </div>
            </div>
            <div className="flex items-center justify-between pl-5 text-xs text-muted-foreground tabular-nums">
              <span className="truncate">
                {formatDocumentQty(row.qtyMilli, row.unit)} ×{" "}
                {formatEUR(row.priceCents)}
                {(row.discountCents ?? 0) > 0 && (
                  <span className="ml-1.5 text-foreground dark:text-muted-foreground">
                    (−{formatEUR(row.discountCents ?? 0)})
                  </span>
                )}
              </span>
              <span
                className={`shrink-0 font-mono font-medium ${
                  row.optional
                    ? "text-muted-foreground line-through"
                    : "text-foreground"
                }`}
              >
                {formatEUR(row.lineNet)}
              </span>
            </div>
          </div>
        )
      })}
    </div>
  )
}

/**
 * DIN-5008-Positionstabelle auf dem A4-Papier: Kopfzeile, Leerhinweis
 * und das beim Überfahren eingeblendete Inventar-Auswahlfeld.
 */
export function PaperPositionTable({
  className,
  showEmptyHint,
  showArticlePicker,
  articles,
  onAddArticle,
  children,
}: {
  className: string
  showEmptyHint: boolean
  showArticlePicker: boolean
  articles: Article[]
  onAddArticle: (article: Article) => void
  children: React.ReactNode
}) {
  return (
    <div className={`group/table relative ${className}`}>
      <div className="grid grid-cols-[1fr_92px_94px_98px] gap-2 border-b border-slate-700 pb-1.5 text-[11.5px] text-slate-900">
        <span>Beschreibung</span>
        <span className="text-right">Menge</span>
        <span className="text-right">Einzelpreis</span>
        <span className="text-right">Gesamtpreis</span>
      </div>

      <div className="border-b border-slate-700 py-1.5">
        {showEmptyHint ? (
          <div className="py-6 text-center text-[11.5px] text-slate-500">
            Noch keine Positionen – wähle links Artikel aus dem Inventar.
          </div>
        ) : (
          children
        )}
      </div>

      {showArticlePicker && (
        <div className="no-print pointer-events-none absolute -top-7 right-0 z-10 opacity-0 transition-opacity group-hover/table:opacity-100 focus-within:opacity-100">
          <div className="pointer-events-auto">
            <InventoryArticlePicker
              articles={articles}
              onSelect={onAddArticle}
              triggerLabel="Artikel aus Inventar"
              compact
            />
          </div>
        </div>
      )}
    </div>
  )
}

/**
 * Eine Positionszeile auf dem A4-Papier: Klick öffnet die Bearbeitung,
 * Entfernen-Knopf und (optional) Ziehgriff erscheinen beim Überfahren.
 */
export function PaperPositionRow({
  idx,
  title,
  description,
  qtyMilli,
  unit,
  priceCents,
  lineNet,
  discountCents,
  discountBasisPoints,
  optional = false,
  quantityNoWrap = false,
  drag,
  onEdit,
  onRemove,
}: {
  idx: number
  title: string
  description: string
  qtyMilli: number
  unit: string
  priceCents: number
  lineNet: number
  discountCents: number
  discountBasisPoints?: number
  /** Angebot: „Optional · separat“ und durchgestrichener Gesamtpreis. */
  optional?: boolean
  quantityNoWrap?: boolean
  /** Ohne Angabe ist die Zeile auf dem Papier nicht ziehbar. */
  drag?: PositionDrag
  onEdit: (idx: number) => void
  onRemove: (idx: number) => void
}) {
  const baseClass =
    "group/row relative -mx-1 grid cursor-pointer grid-cols-[26px_1fr_92px_94px_98px] items-start gap-x-2 rounded px-1 py-2.5 text-[11.5px] leading-[1.45] text-slate-900 transition-colors hover:bg-muted/70"
  return (
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
    <div
      {...(drag ? { draggable: true, ...drag.handlers(idx) } : {})}
      onClick={() => onEdit(idx)}
      title="Klicken zum Bearbeiten"
      className={
        drag
          ? `${baseClass} ${
              drag.isDragTarget(idx) ? "border-t-2 border-border" : ""
            } ${drag.dragIndex === idx ? "opacity-45" : ""}`
          : baseClass
      }
    >
      {drag && (
        // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
        <span
          title="Ziehen zum Umsortieren"
          onClick={(e) => e.stopPropagation()}
          // eslint-disable-next-line manduo/hover-reveal-focus -- reiner Ziehgriff, nicht fokussierbar; Sortieren per Knopf
          className="no-print absolute top-2.5 -left-6 cursor-grab rounded p-0.5 text-slate-400 opacity-0 transition-opacity group-hover/row:opacity-100 hover:text-slate-700 active:cursor-grabbing"
        >
          <GripVerticalIcon className="size-3.5" />
        </span>
      )}
      <span className="font-bold tabular-nums">{idx + 1}.</span>
      <div className="min-w-0">
        <div className="font-bold text-slate-900">{title}</div>
        {optional && (
          <div className="mt-1 text-[10.5px] text-slate-500 italic">
            Optional · separat
          </div>
        )}
      </div>
      <div
        className={
          quantityNoWrap
            ? "text-right whitespace-nowrap tabular-nums"
            : "text-right tabular-nums"
        }
      >
        {formatDocumentQty(qtyMilli, unit)}
      </div>
      <div className="text-right tabular-nums">{formatEUR(priceCents)}</div>
      <div
        className={`text-right tabular-nums ${optional ? "text-slate-500" : ""}`}
      >
        <div className={optional ? "line-through" : undefined}>
          {formatEUR(lineNet)}
        </div>
      </div>
      {discountCents > 0 && (
        <PaperPositionDiscount
          cents={discountCents}
          basisPoints={discountBasisPoints}
        />
      )}
      {description && (
        <div className="col-start-2 col-end-6 mt-1 min-w-0 text-[11px] leading-[1.45] wrap-anywhere whitespace-pre-wrap text-slate-600">
          {description}
        </div>
      )}
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation()
          onRemove(idx)
        }}
        aria-label={`Position ${idx + 1} entfernen`}
        className="no-print absolute top-1.5 -right-7 grid size-6 place-items-center rounded text-slate-500 opacity-0 transition-opacity group-hover/row:opacity-100 hover:bg-destructive-tint hover:text-destructive focus-visible:opacity-100 pointer-coarse:opacity-100"
      >
        <Trash2Icon className="size-3.5" />
      </button>
    </div>
  )
}
