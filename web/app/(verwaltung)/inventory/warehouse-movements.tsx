import { ArrowLeftRightIcon, ArrowRightIcon, XIcon } from "lucide-react"

import {
  InventoryMovementDialog,
  type MovementKind,
} from "@/components/sales/inventory-dialogs"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import type { Article, InventoryMovement, Warehouse } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatQuantity } from "@/lib/money"

import { FilterTags } from "./filter-tags"

export const movementKinds = {
  in: ["Wareneingang", "success"],
  out: ["Warenausgang", "destructive"],
  transfer: ["Umlagerung", "outline"],
  adjustment: ["Korrektur", "secondary"],
} as const satisfies Record<MovementKind, readonly [string, string]>

export function WarehouseMovements({
  articles,
  warehouses,
  movements,
  selectedWarehouse,
  selectedKind,
  search,
  canBook,
  filterHref,
}: {
  articles: Article[]
  warehouses: Warehouse[]
  movements: InventoryMovement[]
  selectedWarehouse: string
  selectedKind: string
  search: string
  canBook: boolean
  filterHref: (kind: string) => string
}) {
  const filtered = Boolean(search || selectedWarehouse || selectedKind)
  return (
    <Sheet defaultOpen={Boolean(selectedKind)}>
      <SheetTrigger render={<Button type="button" />}>
        <ArrowLeftRightIcon aria-hidden />
        Warenbewegungen
      </SheetTrigger>
      <SheetContent
        className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-md"
        showCloseButton={false}
      >
        <SheetHeader className="border-b px-6 pt-5 pr-14 pb-4">
          <SheetTitle>Warenbewegungen</SheetTitle>
          <SheetDescription>
            Ein- und Ausgänge, Umlagerungen und Korrekturen.
          </SheetDescription>
        </SheetHeader>
        <SheetClose
          aria-label="Warenbewegungen schließen"
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="absolute top-4 right-4"
            />
          }
        >
          <XIcon aria-hidden />
        </SheetClose>

        <div className="flex shrink-0 flex-col items-start gap-3 border-b px-6 py-4">
          {canBook && (
            <InventoryMovementDialog
              articles={articles}
              warehouses={warehouses}
              initialWarehouseId={selectedWarehouse || undefined}
              triggerLabel="Warenbewegung buchen"
              triggerVariant="default"
            />
          )}
          <FilterTags
            label="Warenbewegungen filtern"
            active={selectedKind}
            items={[
              { value: "", label: "Alle Vorgänge", href: filterHref("") },
              ...Object.entries(movementKinds).map(([value, [label]]) => ({
                value,
                label,
                href: filterHref(value),
              })),
            ]}
          />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-6">
          {movements.length ? (
            <ul aria-label="Gebuchte Warenbewegungen" className="divide-y">
              {movements.map((movement) => (
                <MovementEntry key={movement.id} movement={movement} />
              ))}
            </ul>
          ) : (
            <p className="py-8 text-center text-muted-foreground">
              {filtered
                ? "Keine passenden Bewegungen gefunden."
                : "Noch keine Warenbewegungen gebucht."}
            </p>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}

function MovementEntry({ movement }: { movement: InventoryMovement }) {
  const [label, variant] = movementKinds[movement.kind as MovementKind] ?? [
    movement.kind,
    "outline",
  ]
  const sign =
    movement.kind === "out"
      ? "−"
      : movement.kind === "in" ||
          (movement.kind === "adjustment" && movement.quantityMilli > 0)
        ? "+"
        : ""

  return (
    <li className="flex flex-col gap-1.5 py-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="font-medium wrap-anywhere">{movement.articleName}</p>
          <p className="font-mono text-xs text-muted-foreground">
            {movement.articleNumber}
          </p>
        </div>
        <span className="font-mono font-medium whitespace-nowrap tabular-nums">
          {sign}
          {formatQuantity(movement.quantityMilli)}{" "}
          {movement.articleUnit || "Stk"}
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
        <Badge variant={variant}>{label}</Badge>
        <span>{movement.warehouseName}</span>
        {movement.targetWarehouseName && (
          <>
            <ArrowRightIcon aria-label="nach" className="size-3" />
            <span>{movement.targetWarehouseName}</span>
          </>
        )}
      </div>
      {(movement.reference || movement.note) && (
        <div className="text-xs wrap-anywhere text-muted-foreground">
          {movement.reference && (
            <p className="font-mono">{movement.reference}</p>
          )}
          {movement.note && <p>{movement.note}</p>}
        </div>
      )}
      <p className="text-xs text-muted-foreground">
        <time dateTime={movement.createdAt}>
          {formatDateTime(movement.createdAt)}
        </time>
        {movement.createdBy && <> · {movement.createdBy}</>}
      </p>
    </li>
  )
}
