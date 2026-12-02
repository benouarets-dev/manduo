import type { Metadata } from "next"

import { DocumentWorkspace } from "@/components/collab/document-workspace"
import { BrandKitView } from "@/components/collab/brand-kit"
import { api, load, type BrandKit, type Customer, type Me } from "@/lib/api"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "Brand-Kit" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/documents/brand-kit/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/customers/${encodeURIComponent(id)}`
  const [me, customer, kit] = await load(
    Promise.all([
      api<Me>("/v1/me"),
      api<Customer>(path),
      api<BrandKit>(`${path}/brand-kit`),
    ])
  )
  return (
    <DocumentWorkspace
      brandKit
      customerName={customer.displayName}
      canWrite={canTrack(me)}
      archive={kit.items.length > 0 ? `/brand-kit/${id}/archive` : undefined}
    >
      <BrandKitView
        kit={kit}
        customer={id}
        canWrite={canTrack(me) && customer.archivedAt === null}
        tab={typeof query.tab === "string" ? query.tab : undefined}
      />
    </DocumentWorkspace>
  )
}
