import { WarehouseIcon } from "lucide-react"
import type { Metadata } from "next"

import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { PageHeader } from "@/components/page-header"
import { WarehouseDialog } from "@/components/sales/inventory-dialogs"
import { Badge } from "@/components/ui/badge"
import { TabLinks } from "@/components/ui/tabs"
import {
  api,
  type ArticlePage,
  type InventoryMovement,
  type Me,
  type StockItem,
  type Warehouse,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatQuantity } from "@/lib/money"
import { listSearch } from "@/lib/paging"
import { canWriteSales, optionalFeature } from "@/lib/roles"

import { FilterTags } from "./filter-tags"
import { WarehouseLocations } from "./warehouse-locations"
import { movementKinds, WarehouseMovements } from "./warehouse-movements"

export const metadata: Metadata = { title: "Lager" }

export default async function Page({ searchParams }: PageProps<"/inventory">) {
  const params = await searchParams
  const isLocations = params.view === "locations"
  const selectedWarehouse =
    typeof params.warehouse === "string" && params.warehouse !== ""
      ? params.warehouse
      : ""
  const selectedKind =
    typeof params.kind === "string" && Object.hasOwn(movementKinds, params.kind)
      ? params.kind
      : ""

  const search = listSearch(params)
  const stockQuery = new URLSearchParams()
  if (selectedWarehouse) stockQuery.set("warehouseId", selectedWarehouse)
  if (search) stockQuery.set("search", search)
  const movParams = new URLSearchParams(stockQuery)
  movParams.set("limit", "100")
  if (selectedKind) movParams.set("kind", selectedKind)

  const [me, allArticlesRes, warehousesRes, stockRes, movementsRes] =
    await Promise.all([
      api<Me>("/v1/me"),
      isLocations
        ? null
        : optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
      optionalFeature(api<{ items: Warehouse[] }>("/v1/warehouses")),
      isLocations
        ? null
        : optionalFeature(
            api<{ items: StockItem[] }>(`/v1/inventory/stock?${stockQuery}`)
          ),
      isLocations
        ? null
        : optionalFeature(
            api<{ items: InventoryMovement[] }>(
              `/v1/inventory/movements?${movParams.toString()}`
            )
          ),
    ])

  const allArticles = allArticlesRes?.items ?? []
  const warehouses = warehousesRes?.items ?? []
  const stockItems = stockRes?.items ?? []
  const movements = movementsRes?.items ?? []
  const canManageInventory = canWriteSales(me)

  function viewHref({
    locations = false,
    warehouse = selectedWarehouse,
    kind = selectedKind,
  }: { locations?: boolean; warehouse?: string; kind?: string } = {}) {
    const query = new URLSearchParams()
    if (locations) query.set("view", "locations")
    if (search) query.set("q", search)
    if (!locations && warehouse) query.set("warehouse", warehouse)
    if (!locations && kind) query.set("kind", kind)
    return query.size ? `/inventory?${query}` : "/inventory"
  }

  return (
    <>
      <PageHeader icon={WarehouseIcon} title="Lager">
        {isLocations ? (
          canManageInventory && (
            <WarehouseDialog suggestedCode={nextWarehouseCode(warehouses)} />
          )
        ) : (
          <WarehouseMovements
            articles={allArticles}
            warehouses={warehouses}
            movements={movements}
            selectedWarehouse={selectedWarehouse}
            selectedKind={selectedKind}
            search={search}
            canBook={canManageInventory}
            filterHref={(kind) => viewHref({ kind })}
          />
        )}
      </PageHeader>

      <TabLinks
        label="Lageransichten"
        items={[
          { href: viewHref(), label: "Inventar", active: !isLocations },
          {
            href: viewHref({ locations: true }),
            label: "Standorte",
            active: isLocations,
          },
        ]}
      />

      {isLocations ? (
        <WarehouseLocations
          warehouses={warehouses}
          search={search}
          canManageInventory={canManageInventory}
        />
      ) : (
        <>
          <div className="flex flex-col gap-3">
            <ListToolbar list="inventory" />
            {(warehouses.length > 0 || selectedWarehouse) && (
              <FilterTags
                label="Bestand nach Standort filtern"
                active={selectedWarehouse}
                items={[
                  {
                    value: "",
                    label: "Alle Standorte",
                    href: viewHref({ warehouse: "" }),
                  },
                  ...warehouses.map(({ id, name }) => ({
                    value: id,
                    label: name,
                    href: viewHref({ warehouse: id }),
                  })),
                ]}
              />
            )}
          </div>
          <InventoryStock
            stockItems={stockItems}
            filtered={Boolean(search || selectedWarehouse)}
          />
        </>
      )}
    </>
  )
}

function InventoryStock({
  stockItems,
  filtered,
}: {
  stockItems: StockItem[]
  filtered: boolean
}) {
  return (
    <DataTable
      columns={["Lager", "Artikelnummer", "Artikel", "Bestand", "Aktualisiert"]}
      empty={
        filtered
          ? "Keine passenden Bestände gefunden."
          : "Noch kein Bestand eingebucht."
      }
      rows={stockItems.map((item) => [
        <span key="wh" className="font-medium">
          {item.warehouseName}
          {item.warehouseCode ? (
            <span className="ml-1.5 font-mono text-xs text-muted-foreground">
              ({item.warehouseCode})
            </span>
          ) : null}
        </span>,
        <span key="num" className="font-mono text-xs text-muted-foreground">
          {item.articleNumber}
        </span>,
        item.articleName,
        <Badge key="qty" variant="outline" className="font-mono">
          {formatQuantity(item.quantityMilli)} {item.articleUnit || "Stk"}
        </Badge>,
        formatDateTime(item.updatedAt),
      ])}
    />
  )
}

function nextWarehouseCode(warehouses: Warehouse[]) {
  const existing = new Set(
    warehouses.map((w) => (w.code ?? "").trim().toUpperCase())
  )
  let number = warehouses.length + 1
  let code = `LG-${String(number).padStart(2, "0")}`
  while (existing.has(code)) {
    number += 1
    code = `LG-${String(number).padStart(2, "0")}`
  }
  return code
}
