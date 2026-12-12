import { Trash2Icon } from "lucide-react"

import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { deleteWarehouse } from "@/components/sales/article-actions"
import { WarehouseDialog } from "@/components/sales/inventory-dialogs"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import type { Warehouse } from "@/lib/api"
import { formatQuantity } from "@/lib/money"

export function WarehouseLocations({
  warehouses,
  search,
  canManageInventory,
}: {
  warehouses: Warehouse[]
  search: string
  canManageInventory: boolean
}) {
  const keyword = search.toLowerCase()
  const matchingWarehouses = keyword
    ? warehouses.filter((w) =>
        [w.name, w.code, w.location, w.description]
          .join(" ")
          .toLowerCase()
          .includes(keyword)
      )
    : warehouses

  return (
    <>
      <ListToolbar list="warehouseLocations" />
      <SettingsSection
        title={`Standorte (${matchingWarehouses.length})`}
        description="Verwalte mehrere Lager, Regale, Büros oder Servicefahrzeuge."
      >
        <DataTable
          columns={[
            "Name",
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
    </>
  )
}
