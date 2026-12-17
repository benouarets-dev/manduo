import type { Metadata } from "next"

import { ReportingWorkspace } from "@/components/reporting/reporting-workspace"
import {
  api,
  type Me,
  type ReportingDashboard,
  type ReportingMetric,
  type ReportingRange,
} from "@/lib/api"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "Auswertungen" }

export default async function Page({ searchParams }: PageProps<"/reporting">) {
  const { dashboard } = await searchParams
  const [me, dashboards, catalogue] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: ReportingDashboard[] }>("/v1/reporting/dashboards"),
    api<{ items: ReportingMetric[]; ranges: ReportingRange[] }>(
      "/v1/reporting/metrics"
    ),
  ])
  return (
    <ReportingWorkspace
      dashboards={dashboards.items}
      selectedId={typeof dashboard === "string" ? dashboard : null}
      metrics={catalogue.items}
      ranges={catalogue.ranges}
      canEdit={canTrack(me)}
    />
  )
}
