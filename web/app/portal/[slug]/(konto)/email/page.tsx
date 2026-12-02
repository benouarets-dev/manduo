import type { Metadata } from "next"

import { PortalMail } from "@/components/stalwart/portal-mail"
import { api, type CustomerStalwartOverview } from "@/lib/api"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "E-Mail" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  const overview = await api<CustomerStalwartOverview>("/v1/portal/stalwart")
  return (
    <PortalMail
      overview={overview}
      view="overview"
      params={{}}
      admin={me.contact.role === "admin"}
    />
  )
}
