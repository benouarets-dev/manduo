"use client"

import { PackageIcon } from "lucide-react"
import Link from "next/link"

import {
  PositionSidebarList,
  type PositionDrag,
} from "@/components/documents/position-list"
import {
  formatEUR,
  InventoryArticlePicker,
  StudioField,
  StudioSection,
} from "@/components/documents/studio-controls"
import { Input } from "@/components/ui/input"
import type { Article } from "@/lib/api"
import { parseDecimal } from "@/lib/money"

import type { ParsedQuoteRow, StudioQuoteRow } from "./quote-rows"

/** Sidebar-Tab „Positionen“: Inventar-Auswahl, sortierbare Positionsliste und Angebotsrabatt. */
export function QuoteItemsTab({
  items,
  parsedRows,
  articles,
  onAddArticle,
  drag,
  onEdit,
  onMove,
  onRemove,
  discountId,
  discount,
  onDiscountChange,
  invalidDiscount,
  subtotal,
}: {
  items: StudioQuoteRow[]
  parsedRows: ParsedQuoteRow[]
  articles: Article[]
  onAddArticle: (article: Article) => void
  drag: PositionDrag
  onEdit: (idx: number) => void
  onMove: (fromIdx: number, toIdx: number) => void
  onRemove: (idx: number) => void
  discountId: string
  discount: string
  onDiscountChange: (value: string) => void
  invalidDiscount: boolean
  subtotal: number
}) {
  return (
    <StudioSection
      title={`Positionen (${items.length})`}
      action={
        <Link
          href="/articles"
          className="inline-flex items-center gap-1 text-[11px] text-muted-foreground hover:text-foreground"
        >
          <PackageIcon className="size-3" />
          Inventar
        </Link>
      }
    >
      <InventoryArticlePicker articles={articles} onSelect={onAddArticle} />

      <PositionSidebarList
        positions={items.map((row, idx) => ({
          key: row.rowKey,
          title: parsedRows[idx]?.itemTitle || row.description.split("\n")[0],
          articleNumber: row.articleNumber,
          qtyMilli: Math.max(0, parseDecimal(row.quantity || "0", 3) ?? 0),
          unit: row.unit,
          priceCents: parsedRows[idx]?.priceCents ?? 0,
          discountCents: parsedRows[idx]?.lineDiscount ?? 0,
          lineNet: parsedRows[idx]?.lineNet ?? 0,
          optional: row.optional,
        }))}
        drag={drag}
        onEdit={onEdit}
        onMove={onMove}
        onRemove={onRemove}
        showOptional
        editIncludesDiscount
      />
      <StudioField
        label="Angebotsrabatt netto (€)"
        optional
        htmlFor={discountId}
      >
        <Input
          id={discountId}
          type="text"
          inputMode="decimal"
          value={discount}
          onChange={(event) => onDiscountChange(event.target.value)}
          placeholder="0,00"
          aria-invalid={invalidDiscount}
          aria-describedby={invalidDiscount ? `${discountId}-error` : undefined}
        />
        {invalidDiscount && (
          <p id={`${discountId}-error`} className="text-xs text-destructive">
            Gib einen Betrag zwischen 0 und {formatEUR(subtotal)} ein.
          </p>
        )}
      </StudioField>
    </StudioSection>
  )
}
