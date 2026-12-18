"use client"

import { ChevronRightIcon, PlusIcon, Trash2Icon } from "lucide-react"
import type * as React from "react"

import { InfoHint } from "@/components/info-hint"
import { Button } from "@/components/ui/button"
import { Input, inputVariants } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { formatCents } from "@/lib/money"
import type { SKRChart } from "@/lib/skr-categories"
import { cn } from "@/lib/utils"

import {
  makeKey,
  type computeExpenseTotals,
  type DraftItem,
} from "./expense-helpers"

/** Buchhaltungs-Positionen mit Kategorie, Betrag, Steuersatz sowie Gesamtbox. */
export function ExpenseBookingItems({
  items,
  setItems,
  chartOfAccounts,
  amountMode,
  onPickCategory,
  computed,
}: {
  items: DraftItem[]
  setItems: React.Dispatch<React.SetStateAction<DraftItem[]>>
  chartOfAccounts: SKRChart
  amountMode: "net" | "gross"
  onPickCategory: (rowKey: string) => void
  computed: ReturnType<typeof computeExpenseTotals>
}) {
  return (
    <div className="mt-8">
      <div className="mb-3 flex items-center justify-between">
        <div className="flex items-center gap-1.5">
          <h3 className="text-sm font-semibold">Buchhaltung</h3>
          <InfoHint
            title="Buchungspositionen"
            content="Teile gemischte Belege (z. B. 19 % und 7 % Umsatzsteuer) auf mehrere Positionen auf. Die Summen werden automatisch berechnet."
          />
        </div>
        <Button
          type="button"
          variant="outline"
          onClick={() =>
            setItems((prev) => [
              ...prev,
              {
                key: makeKey(),
                category: "Bürobedarf",
                accountCode: chartOfAccounts === "SKR03" ? "4930" : "6815",
                description: "",
                amount: "",
                taxRate: "1900",
              },
            ])
          }
        >
          <PlusIcon className="size-4" />
          Position hinzufügen
        </Button>
      </div>

      <div className="space-y-3">
        {items.map((row, idx) => (
          <div key={row.key} className="rounded-xl border bg-muted/20 p-3.5">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.6fr_1fr_115px_auto]">
              <div className="space-y-1.5">
                <Label className="text-xs text-muted-foreground">
                  Kategorie ({chartOfAccounts})
                </Label>
                <button
                  type="button"
                  onClick={() => onPickCategory(row.key)}
                  className={cn(
                    inputVariants({ size: "base" }),
                    "flex w-full cursor-pointer items-center justify-between gap-2 text-left"
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2 truncate">
                    {row.accountCode && (
                      <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                        {row.accountCode}
                      </span>
                    )}
                    <span className="truncate">{row.category}</span>
                  </span>
                  <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" />
                </button>
              </div>

              <div className="space-y-1.5">
                <Label className="text-xs text-muted-foreground">
                  Betrag EUR ({amountMode === "gross" ? "Brutto" : "Netto"})
                </Label>
                <Input
                  className="text-right tabular-nums"
                  value={row.amount}
                  onChange={(e) =>
                    setItems((prev) =>
                      prev.map((it) =>
                        it.key === row.key
                          ? { ...it, amount: e.target.value }
                          : it
                      )
                    )
                  }
                  placeholder="0,00"
                />
              </div>

              <div className="space-y-1.5">
                <Label className="text-xs text-muted-foreground">
                  Umsatzsteuer
                </Label>
                <Select
                  value={row.taxRate}
                  onValueChange={(v) => {
                    if (!v) return
                    setItems((prev) =>
                      prev.map((it) =>
                        it.key === row.key ? { ...it, taxRate: v } : it
                      )
                    )
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="1900">19 %</SelectItem>
                    <SelectItem value="700">7 %</SelectItem>
                    <SelectItem value="0">0 %</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              <div className="flex items-end">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  disabled={items.length <= 1}
                  aria-label={`Position ${idx + 1} entfernen`}
                  onClick={() =>
                    setItems((prev) => prev.filter((it) => it.key !== row.key))
                  }
                >
                  <Trash2Icon className="size-4 text-muted-foreground" />
                </Button>
              </div>
            </div>

            <div className="mt-2.5">
              <Input
                value={row.description}
                onChange={(e) =>
                  setItems((prev) =>
                    prev.map((it) =>
                      it.key === row.key
                        ? { ...it, description: e.target.value }
                        : it
                    )
                  )
                }
                placeholder="Positionsbeschreibung (optional)"
              />
            </div>
          </div>
        ))}
      </div>

      {/* Gesamtbox */}
      <div className="mt-4 rounded-xl border bg-muted/30 px-4 py-3">
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>Netto gesamt</span>
          <span className="tabular-nums">{formatCents(computed.totalNet)}</span>
        </div>
        <div className="mt-1 flex items-center justify-between text-xs text-muted-foreground">
          <span>Umsatzsteuer</span>
          <span className="tabular-nums">{formatCents(computed.totalTax)}</span>
        </div>
        <div className="mt-2 flex items-center justify-between border-t pt-2 text-base font-semibold">
          <span className="flex items-center gap-1.5">
            Gesamt
            <InfoHint
              title="Belegsumme"
              content="Bruttogesamtbetrag inklusive aller ausgewiesenen Umsatzsteuersätze."
            />
          </span>
          <span className="tabular-nums">
            {formatCents(computed.totalGross)}
          </span>
        </div>
      </div>
    </div>
  )
}
