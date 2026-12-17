import { ListIcon } from "lucide-react"
import type { Metadata } from "next"

import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
import { OrderList } from "@/components/sales/order-list"
import { api, type OrderPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"

export const metadata: Metadata = { title: "Aufträge" }

const orderViews: ViewDef[] = [
  {
    id: "default-status",
    name: "Nach Status",
    layout: "board",
    config: { groupBy: "status" },
  },
  {
    id: "default-accepted",
    name: "Nach Annahme",
    layout: "calendar",
    config: { dateField: "accepted" },
  },
]

export default async function Page({ searchParams }: PageProps<"/orders">) {
  const [page, db] = await Promise.all([
    api<OrderPage>(`/v1/orders?${pageQuery(await searchParams, "orders")}`),
    loadDatabase("orders"),
  ])
  return (
    <OrderList
      page={page}
      staff
      description="Angenommene Angebote, von der Beauftragung bis zum Abschluss."
      database={(list) => (
        <ObjectDatabase
          object="orders"
          records={db.records}
          total={db.total}
          properties={db.properties}
          defaults={orderViews}
          views={db.views}
          lead={{
            id: "list",
            name: "Liste",
            icon: <ListIcon />,
            content: list,
          }}
        />
      )}
    />
  )
}
