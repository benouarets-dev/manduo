import { LayoutDashboardIcon } from "lucide-react"
import type { Metadata } from "next"

import { PageHeader } from "@/components/page-header"
import { getPortalMe } from "@/lib/portal"

import { PortalWork } from "./portal-work"

export const metadata: Metadata = { title: "Meine Vorgänge" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  return (
    <>
      <PageHeader icon={LayoutDashboardIcon} title="Meine Vorgänge" />
      <PortalWork me={me} />
    </>
  )
}
