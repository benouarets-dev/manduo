"use client"

import {
  ArrowDownLeftIcon,
  ArrowLeftRightIcon,
  ArrowUpRightIcon,
  ChevronDownIcon,
  SlidersHorizontalIcon,
} from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  InventoryMovementDialog,
  type MovementKind,
} from "@/components/sales/inventory-dialogs"
import type { Article, Warehouse } from "@/lib/api"

/**
 * Buchungsaktionen für Wareneingang, Warenausgang, Umlagerung und Bestandskorrektur.
 */
export function WarehouseActionsGroup({
  articles,
  warehouses,
  selectedWarehouseId,
}: {
  articles: Article[]
  warehouses: Warehouse[]
  selectedWarehouseId?: string
}) {
  const [movementKind, setMovementKind] = React.useState<MovementKind | null>(
    null
  )
  const [movementKey, setMovementKey] = React.useState(0)

  const activeArticles = articles.filter((a) => !a.archivedAt)
  const activeWarehouses = warehouses.filter((w) => !w.archivedAt)
  const canBook = activeWarehouses.length > 0 && activeArticles.length > 0

  const openMovement = (kind: MovementKind) => {
    setMovementKind(kind)
    setMovementKey((k) => k + 1)
  }

  return (
    <>
      <ButtonGroup aria-label="Warenbewegungen buchen">
        <Button
          type="button"
          disabled={!canBook}
          onClick={() => openMovement("in")}
        >
          <ArrowDownLeftIcon aria-hidden />
          Wareneingang
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                size="icon"
                className="w-8 border-l! border-primary-foreground/20"
                aria-label="Weitere Warenbewegungen"
              >
                <ChevronDownIcon aria-hidden />
              </Button>
            }
          />
          <DropdownMenuContent align="end">
            <DropdownMenuItem
              disabled={!canBook}
              onClick={() => openMovement("in")}
            >
              <ArrowDownLeftIcon aria-hidden />
              Wareneingang buchen
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled={!canBook}
              onClick={() => openMovement("out")}
            >
              <ArrowUpRightIcon aria-hidden />
              Warenausgang buchen
            </DropdownMenuItem>
            {activeWarehouses.length >= 2 && (
              <DropdownMenuItem
                disabled={!canBook}
                onClick={() => openMovement("transfer")}
              >
                <ArrowLeftRightIcon aria-hidden />
                Umlagerung buchen
              </DropdownMenuItem>
            )}
            <DropdownMenuItem
              disabled={!canBook}
              onClick={() => openMovement("adjustment")}
            >
              <SlidersHorizontalIcon aria-hidden />
              Bestandskorrektur (Inventur)
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>

      {movementKind && (
        <InventoryMovementDialog
          key={`wh-move-${movementKind}-${movementKey}`}
          articles={articles}
          warehouses={warehouses}
          initialKind={movementKind}
          initialWarehouseId={selectedWarehouseId || undefined}
          open={true}
          onOpenChange={(next) => {
            if (!next) setMovementKind(null)
          }}
          hideTrigger
        />
      )}
    </>
  )
}
