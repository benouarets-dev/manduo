import type { Metadata } from "next"

import { OrderList } from "@/components/sales/order-list"
import { api, type OrderPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"

export const metadata: Metadata = { title: "Aufträge" }

export default async function Page({ searchParams }: PageProps<"/orders">) {
  const page = await api<OrderPage>(
    `/v1/orders?${pageQuery(await searchParams, "orders")}`
  )
  return <OrderList page={page} staff />
}
