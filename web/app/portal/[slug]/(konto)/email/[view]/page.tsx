import type { Metadata } from "next"
import { notFound, redirect } from "next/navigation"

import { PortalMail, portalMailPages } from "@/components/stalwart/portal-mail"
import { api, type CustomerStalwartOverview, type Schemas } from "@/lib/api"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"

function mailView(view: string) {
  if (view === "mailboxes" || view === "domains") return view
  notFound()
}

export async function generateMetadata({
  params,
}: PageProps<"/portal/[slug]/email/[view]">): Promise<Metadata> {
  const { view: current } = await params
  if (current === "billing") return { title: "Abonnements" }
  const view = mailView(current)
  return { title: `E-Mail · ${portalMailPages[view].title}` }
}

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/email/[view]">) {
  const { view: current } = await params
  if (current === "billing") {
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(await searchParams)) {
      if (typeof value === "string") query.set(key, value)
    }
    const suffix = query.toString()
    redirect(
      suffix ? `/billing/subscriptions?${suffix}` : "/billing/subscriptions"
    )
  }
  const view = mailView(current)
  const me = await getPortalMe()
  if (!me) return null
  const [overview, storage, marketplace] = await Promise.all([
    api<CustomerStalwartOverview>("/v1/portal/stalwart"),
    view === "mailboxes"
      ? api<Schemas["PortalMailStorage"]>("/v1/portal/mail-storage")
      : undefined,
    view === "mailboxes" && me.contact.role === "admin"
      ? api<Schemas["PortalMailStorage"]>("/v1/portal/mail-marketplace")
      : undefined,
  ])
  return (
    <PortalMail
      overview={overview}
      view={view}
      params={await searchParams}
      storage={storage}
      marketplace={marketplace}
      admin={me.contact.role === "admin"}
      canSeeBilling={canSeeInvoices(me)}
    />
  )
}
