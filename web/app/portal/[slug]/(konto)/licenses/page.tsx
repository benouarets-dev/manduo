import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { PortalLicenses } from "@/components/stalwart/portal-licenses"
import { api, type CustomerStalwartOverview, type Schemas } from "@/lib/api"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Lizenzen" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/licenses">) {
  const me = await getPortalMe()
  if (!me || me.contact.role !== "admin") notFound()

  const [overview, market, storage, params] = await Promise.all([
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
      params={params}
    />
  )
}
