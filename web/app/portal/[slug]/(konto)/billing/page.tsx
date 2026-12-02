import type { Metadata } from "next"

import { PortalRecords } from "@/components/billing/portal-records"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Abrechnung" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/billing">) {
  const me = await getPortalMe()
  return me ? <PortalRecords me={me} params={await searchParams} /> : null
}
