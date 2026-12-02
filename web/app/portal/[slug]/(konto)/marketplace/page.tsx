import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { MailMarketplace } from "@/components/stalwart/portal-mail-marketplace"
import { api, type PrintCreditOffer, type Schemas } from "@/lib/api"
import { getPortalMe } from "@/lib/portal"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Marktplatz" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me || me.contact.role !== "admin") notFound()
  const [marketplace, credit] = await Promise.all([
    api<Schemas["PortalMailStorage"]>("/v1/portal/mail-marketplace"),
    optionalFeature(
      api<{ items: PrintCreditOffer[] }>("/v1/portal/print/credit/offers")
    ),
  ])
  return (
    <MailMarketplace
      cartScope={`${me.tenant}:${me.customer.id}:${me.contact.id}`}
      marketplace={marketplace}
      creditOffers={credit?.items ?? []}
    />
  )
}
