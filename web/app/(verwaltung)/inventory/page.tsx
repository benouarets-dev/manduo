import { ArrowRightIcon, Trash2Icon, WarehouseIcon } from "lucide-react"
import type { Metadata } from "next"

import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { PageHeader } from "@/components/page-header"
import { deleteWarehouse } from "@/components/sales/article-actions"
import { WarehouseDialog } from "@/components/sales/inventory-dialogs"
import { WarehouseActionsGroup } from "@/components/sales/warehouse-actions-group"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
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

export const metadata: Metadata = { title: "Lager" }

const movementKindLabels = {
  in: ["Wareneingang", "success"],
  out: ["Warenausgang", "destructive"],
  transfer: ["Umlagerung", "outline"],
  adjustment: ["Korrektur", "secondary"],
} as const

export default async function Page({ searchParams }: PageProps<"/inventory">) {
  const params = await searchParams
  const selectedWarehouse =
    typeof params.warehouse === "string" && params.warehouse !== ""
      ? params.warehouse
      : ""
  const selectedKind =
    typeof params.kind === "string" &&
    ["in", "out", "transfer", "adjustment"].includes(params.kind)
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
      optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
      optionalFeature(api<{ items: Warehouse[] }>("/v1/warehouses")),
      optionalFeature(
        api<{ items: StockItem[] }>(`/v1/inventory/stock?${stockQuery}`)
      ),
      optionalFeature(
        api<{ items: InventoryMovement[] }>(
          `/v1/inventory/movements?${movParams.toString()}`
        )
      ),
    ])

  const allArticles = allArticlesRes?.items ?? []
  const warehouses = warehousesRes?.items ?? []
  const matchingWarehouses = search
    ? warehouses.filter((w) =>
        [w.name, w.code, w.location, w.description]
          .join(" ")
          .toLowerCase()
          .includes(search.toLowerCase())
      )
    : warehouses
  const stockItems = stockRes?.items ?? []
  const movements = movementsRes?.items ?? []
  const canManageInventory = canWriteSales(me)

  return (
    <>
      <PageHeader icon={WarehouseIcon} title="Lager">
        {canManageInventory && (
          <WarehouseActionsGroup
            articles={allArticles}
            warehouses={warehouses}
            selectedWarehouseId={selectedWarehouse || undefined}
          />
        )}
      </PageHeader>

      <ListToolbar
        list="inventory"
        extraFilters={[
          ...(warehouses.length > 1
            ? [
                {
                  name: "warehouse",
                  label: "Lager",
                  options: warehouses.map((w): [string, string] => [
                    w.id,
                    w.name,
                  ]),
                },
              ]
            : []),
          {
            name: "kind",
            label: "Vorgang",
            options: Object.entries(movementKindLabels).map(
              ([kind, [label]]): [string, string] => [kind, label]
            ),
          },
        ]}
      />
      <div className="flex flex-col gap-8">
        <SettingsSection
          title={`Lager & Standorte (${matchingWarehouses.length})`}
          description="Verwalte mehrere Lager, Regale, Büros oder Servicefahrzeuge."
        >
          <DataTable
            columns={[
              "Lager",
              "Kürzel",
              "Standort",
              "Artikel",
              "Gesamtbestand",
              ...(canManageInventory ? ["Aktionen"] : []),
            ]}
            empty={
              search
                ? "Keine passenden Lager-Standorte gefunden."
                : "Noch keine Lager-Standorte angelegt. Lege dein erstes Lager (z. B. Hauptlager) an, um Warenein- und Warenausgänge zu buchen."
            }
            rows={matchingWarehouses.map((w) => [
              <div key="name" className="flex flex-col gap-0.5">
                <span className="flex items-center gap-2 font-medium">
                  {w.name}
                  {w.isDefault && <Badge variant="secondary">Standard</Badge>}
                </span>
                {w.description && (
                  <span className="text-xs text-muted-foreground">
                    {w.description}
                  </span>
                )}
              </div>,
              w.code ? (
                <span key="code" className="font-mono text-xs">
                  {w.code}
                </span>
              ) : (
                "–"
              ),
              w.location || "–",
              <Badge key="count" variant="outline" className="tabular-nums">
                {w.articleCount}
              </Badge>,
              <span key="qty" className="font-mono text-xs tabular-nums">
                {formatQuantity(w.totalStockMilli)}
              </span>,
              ...(canManageInventory
                ? [
                    <div
                      key="actions"
                      className="flex items-center justify-end gap-1"
                    >
                      <WarehouseDialog warehouse={w} />
                      <ActionForm
                        action={deleteWarehouse.bind(null, w.id)}
                        submit="Lager löschen"
                        icon={<Trash2Icon />}
                        confirm={`Lager „${w.name}“ löschen? Dies ist nur möglich, wenn kein Bestand und keine Buchungen vorhanden sind.`}
                      />
                    </div>,
                  ]
                : []),
            ])}
          />
        </SettingsSection>

        <SettingsSection
          title="Bestand je Lager-Standort"
          description="Aktuelle Lagerbestände aufgeteilt nach Standort."
        >
          <DataTable
            columns={[
              "Lager",
              "Artikelnummer",
              "Artikel",
              "Bestand",
              "Aktualisiert",
            ]}
            empty={
              search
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
              <span
                key="num"
                className="font-mono text-xs text-muted-foreground"
              >
                {item.articleNumber}
              </span>,
              item.articleName,
              <Badge key="qty" variant="outline" className="font-mono">
                {formatQuantity(item.quantityMilli)} {item.articleUnit || "Stk"}
              </Badge>,
              formatDateTime(item.updatedAt),
            ])}
          />
        </SettingsSection>

        <SettingsSection
          title={`Warenbewegungen (${movements.length})`}
          description="Chronologische Übersicht aller Warenein-, Warenausgänge, Umlagerungen und Bestandskorrekturen."
        >
          <DataTable
            columns={[
              "Zeitpunkt",
              "Vorgang",
              "Artikel",
              "Lager",
              "Menge",
              "Beleg / Notiz",
              "Person",
            ]}
            empty={
              search
                ? "Keine passenden Bewegungen gefunden."
                : "Noch keine Warenbewegungen gebucht."
            }
            rows={movements.map((m) => {
              const [label, variant] = movementKindLabels[
                m.kind as keyof typeof movementKindLabels
              ] ?? [m.kind, "outline"]
              const signedQty =
                m.kind === "in"
                  ? `+${formatQuantity(m.quantityMilli)}`
                  : m.kind === "out"
                    ? `−${formatQuantity(m.quantityMilli)}`
                    : m.kind === "adjustment" && m.quantityMilli > 0
                      ? `+${formatQuantity(m.quantityMilli)}`
                      : formatQuantity(m.quantityMilli)
              return [
                formatDateTime(m.createdAt),
                <Badge key="kind" variant={variant}>
                  {label}
                </Badge>,
                <div key="art" className="flex flex-col">
                  <span className="font-medium">{m.articleName}</span>
                  <span className="font-mono text-xs text-muted-foreground">
                    {m.articleNumber}
                  </span>
                </div>,
                <span key="wh" className="inline-flex items-center gap-1.5">
                  <span>{m.warehouseName}</span>
                  {m.targetWarehouseName && (
                    <>
                      <ArrowRightIcon className="size-3 text-muted-foreground" />
                      <span>{m.targetWarehouseName}</span>
                    </>
                  )}
                </span>,
                <span
                  key="qty"
                  className="font-mono text-xs font-medium whitespace-nowrap tabular-nums"
                >
                  {signedQty} {m.articleUnit || "Stk"}
                </span>,
                <div key="ref" className="flex max-w-xs flex-col">
                  {m.reference && (
                    <span className="font-mono text-xs">{m.reference}</span>
                  )}
                  {m.note && (
                    <span className="text-xs text-muted-foreground">
                      {m.note}
                    </span>
                  )}
                  {!m.reference && !m.note && (
                    <span className="text-muted-foreground">–</span>
                  )}
                </div>,
                m.createdBy,
              ]
            })}
          />
        </SettingsSection>
      </div>
    </>
  )
}
