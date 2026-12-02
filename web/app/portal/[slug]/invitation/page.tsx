import type { Metadata } from "next"

import { AcceptForm } from "./accept-form"
import { PortalCard } from "@/components/portal-card"
import { getPortal, load } from "@/lib/api"
import { devEnabled } from "@/lib/auth/env"

export const metadata: Metadata = {
  title: "Einladung",
  referrer: "same-origin",
}

export default async function Page({
  params,
}: PageProps<"/portal/[slug]/invitation">) {
  const portal = await load(getPortal((await params).slug))
  const organizationRequired = !!portal.organizationId
  const form = await invitationForm(organizationRequired)
  return (
    <PortalCard
      title={portal.name}
      description="Du wurdest in dieses Portal eingeladen."
    >
      {form}
    </PortalCard>
  )
}

async function invitationForm(organizationRequired: boolean) {
  if (process.env.NODE_ENV === "development" && devEnabled()) {
    const { DevAcceptForm } = await import("./dev-accept-form")
    return <DevAcceptForm />
  }
  return <AcceptForm organizationRequired={organizationRequired} />
}
