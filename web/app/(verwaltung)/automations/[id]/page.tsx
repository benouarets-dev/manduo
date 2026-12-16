import { WorkflowIcon } from "lucide-react"
import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { FlowActions } from "@/components/automations/flow-actions"
import { FlowEditor } from "@/components/automations/flow-editor"
import {
  describeTrigger,
  emptyDefinition,
  type Definition,
} from "@/components/automations/model"
import { RunsPanel } from "@/components/automations/runs-panel"
import { PageHeader } from "@/components/page-header"
import { api, ApiError, type Me, type Schemas } from "@/lib/api"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "Flow" }

const samples: Record<string, unknown> = {
  manual: { customerId: "" },
  webhook: { body: { customerId: "", subject: "Test", text: "Hallo" } },
  schedule: {},
}

export default async function Page({ params }: PageProps<"/automations/[id]">) {
  const [{ id }, me] = await Promise.all([params, api<Me>("/v1/me")])
  if (!canManage(me)) notFound()
  let flow: Schemas["Automation"]
  try {
    flow = await api<Schemas["Automation"]>(
      `/v1/automations/${encodeURIComponent(id)}`
    )
  } catch (error) {
    if (error instanceof ApiError && [400, 404].includes(error.problem.status))
      notFound()
    throw error
  }
  const [catalog, runs] = await Promise.all([
    api<Schemas["AutomationCatalog"]>("/v1/automations/catalog"),
    api<{ items: Schemas["AutomationRun"][] }>(
      `/v1/automations/${encodeURIComponent(id)}/runs`
    ),
  ])
  const definition = (flow.definition ?? emptyDefinition()) as Definition
  const apiOrigin =
    process.env.MANDUO_PUBLIC_API_URL ?? process.env.MANDUO_API_URL ?? ""
  const sample =
    definition.trigger.type === "event"
      ? { objectType: "", objectId: "" }
      : (samples[definition.trigger.type] ?? {})

  return (
    <>
      <PageHeader
        icon={WorkflowIcon}
        title={flow.name}
        description={`${describeTrigger(definition, catalog)} · Version ${flow.version} · handelt als ${flow.ownerName || "unbekannt"}`}
        info="Läufe handeln mit den Rechten der Person, die den Flow zuletzt gespeichert oder aktiviert hat. Laufende Läufe behalten die Fassung, mit der sie gestartet sind."
      >
        <FlowActions
          flow={flow}
          apiOrigin={apiOrigin}
          sample={JSON.stringify(sample, null, 2)}
        />
      </PageHeader>
      <FlowEditor
        key={flow.version}
        flow={flow}
        catalog={catalog}
        apiOrigin={apiOrigin}
        initial={{
          name: flow.name,
          description: flow.description,
          definition,
        }}
      />
      <RunsPanel flow={flow.id} runs={runs.items} />
    </>
  )
}
