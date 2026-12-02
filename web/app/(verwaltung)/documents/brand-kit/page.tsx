import type { Metadata } from "next"
import Link from "next/link"

import { DocumentWorkspace } from "@/components/collab/document-workspace"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { api, type CustomerPage, type Me } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "Brand-Kit" }

export default async function Page({
  searchParams,
}: PageProps<"/documents/brand-kit">) {
  const params = await searchParams
  const query = new URLSearchParams(pageQuery(params, "customers"))
  query.set("brandKit", "true")
  const [me, page] = await Promise.all([
    api<Me>("/v1/me"),
    api<CustomerPage>(`/v1/customers?${query}`),
  ])

  return (
    <DocumentWorkspace
      brandKit
      canWrite={canTrack(me)}
      defaultOpenBrandKit={params.create === "1"}
    >
      <ListView>
      <ListToolbar list="customers" />
      <DataTable
        columns={["Kunde", "Nummer", "Ort"]}
        empty="Keine Brand-Kits gefunden."
        rows={page.items.map(({ id, displayName, number, city }) => [
          <Link
            key={id}
            href={`/documents/brand-kit/${id}`}
            className="font-medium text-kumo-link hover:underline"
          >
            {displayName}
          </Link>,
          number || "–",
          city || "–",
        ])}
      />
      <Pager total={page.total} />
      </ListView>
    </DocumentWorkspace>
  )
}
