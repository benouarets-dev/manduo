import type { Metadata } from "next"

import { PortalPrint } from "@/components/printing/portal-print"
import { api, type PrintCreditAccount, type PrintJob } from "@/lib/api"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Druckservice" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  const [account, jobs] = await Promise.all([
    api<PrintCreditAccount>("/v1/portal/print/credit"),
    api<{ items: PrintJob[] }>("/v1/portal/print/jobs"),
  ])
  return (
    <PortalPrint
      balanceCents={account.balanceCents}
      jobs={jobs.items}
      canOrder={canOrder(me)}
    />
  )
}
