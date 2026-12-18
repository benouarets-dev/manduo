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

import type { ParsedInvoiceRow, StudioInvoiceRow } from "./invoice-rows"

/** Sidebar-Tab „Positionen“: Inventar-Auswahl, sortierbare Positionsliste und Rechnungsrabatt. */
export function InvoiceItemsTab({
  items,
  parsedRows,
  articles,
  onAddArticle,
  drag,
  onEdit,
  onMove,
  onRemove,
  discountId,
  invoiceDiscount,
  onInvoiceDiscountChange,
  invalidInvoiceDiscount,
  subtotal,
}: {
  items: StudioInvoiceRow[]
  parsedRows: ParsedInvoiceRow[]
  articles: Article[]
  onAddArticle: (article: Article) => void
  drag: PositionDrag
  onEdit: (idx: number) => void
  onMove: (fromIdx: number, toIdx: number) => void
  onRemove: (idx: number) => void
  discountId: string
  invoiceDiscount: string
  onInvoiceDiscountChange: (value: string) => void
  invalidInvoiceDiscount: boolean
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
          title: parsedRows[idx]?.firstLine || row.description.split("\n")[0],
          articleNumber: row.articleNumber,
          qtyMilli: parsedRows[idx]?.qtyMilli ?? 0,
          unit: row.unit,
          priceCents: parsedRows[idx]?.priceCents ?? 0,
          discountCents: parsedRows[idx]?.discountCents ?? 0,
          lineNet: parsedRows[idx]?.lineNet ?? 0,
        }))}
        drag={drag}
        onEdit={onEdit}
        onMove={onMove}
        onRemove={onRemove}
        editIncludesDiscount
      />
      <StudioField
        label="Rechnungsrabatt netto (€)"
        optional
        htmlFor={discountId}
      >
        <Input
          id={discountId}
          type="text"
          inputMode="decimal"
          value={invoiceDiscount}
          onChange={(event) => onInvoiceDiscountChange(event.target.value)}
          placeholder="0,00"
          aria-invalid={invalidInvoiceDiscount}
          aria-describedby={
            invalidInvoiceDiscount ? `${discountId}-error` : undefined
          }
        />
        {invalidInvoiceDiscount && (
          <p id={`${discountId}-error`} className="text-xs text-destructive">
            Gib einen Betrag zwischen 0 und {formatEUR(subtotal)} ein.
          </p>
        )}
      </StudioField>
    </StudioSection>
  )
}
