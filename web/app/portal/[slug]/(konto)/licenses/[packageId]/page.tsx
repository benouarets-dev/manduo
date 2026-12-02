import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { PortalLicenses } from "@/components/stalwart/portal-licenses"
import { api, type CustomerStalwartOverview, type Schemas } from "@/lib/api"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Lizenzzuweisungen" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/licenses/[packageId]">) {
  const me = await getPortalMe()
  if (me?.contact.role !== "admin") notFound()

  const [{ packageId }, overview, market, storage, search] = await Promise.all([
    params,
    api<CustomerStalwartOverview>("/v1/portal/stalwart"),
    api<Schemas["PortalMailStorage"]>("/v1/portal/mail-marketplace"),
    api<Schemas["PortalMailStorage"]>("/v1/portal/mail-storage"),
    searchParams,
  ])

  return (
    <PortalLicenses
      overview={overview}
      market={market}
      storage={storage}
      canViewInvoices={canSeeInvoices(me)}
      params={search}
      packageId={packageId}
    />
  )
}
