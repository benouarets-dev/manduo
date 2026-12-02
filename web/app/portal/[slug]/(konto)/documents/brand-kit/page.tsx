import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { DocumentBreadcrumb } from "@/components/collab/document-breadcrumb"

import { BrandKitView } from "@/components/collab/brand-kit"
import { api, type BrandKit } from "@/lib/api"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Brand-Kit" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/documents/brand-kit">) {
  const [me, query] = await Promise.all([getPortalMe(), searchParams])
  if (!me) return null
  if (!me.customer.brandKitEnabled) notFound()
  const kit = await api<BrandKit>("/v1/portal/brand-kit")
  return (
    <>
      <DocumentBreadcrumb segments={[{ label: "Brand-Kit" }]} />
      <BrandKitView
        kit={kit}
        customer={null}
        canWrite={canOrder(me)}
        archive="/brand-kit/archive"
        tab={typeof query.tab === "string" ? query.tab : undefined}
      />
    </>
  )
}
