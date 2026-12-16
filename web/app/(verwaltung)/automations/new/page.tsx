import { WorkflowIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { FlowEditor } from "@/components/automations/flow-editor"
import { emptyDefinition, templates } from "@/components/automations/model"
import { PageHeader } from "@/components/page-header"
import { api, type Me, type Schemas } from "@/lib/api"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "Neuer Flow" }

export default async function Page({
  searchParams,
}: PageProps<"/automations/new">) {
  const [query, me] = await Promise.all([searchParams, api<Me>("/v1/me")])
  if (!canManage(me)) notFound()
  const catalog = await api<Schemas["AutomationCatalog"]>(
    "/v1/automations/catalog"
  )
  const template = templates.find((t) => t.key === query.template)
  return (
    <>
      <PageHeader icon={WorkflowIcon} title="Neuer Flow" />
      {!template && (
        <p className="text-sm text-muted-foreground">
          Oder starte mit einer Vorlage:{" "}
          {templates.map((t, i) => (
            <span key={t.key}>
              {i > 0 && " · "}
              <Link
                href={`/automations/new?template=${t.key}`}
                className="text-kumo-link underline-offset-4 hover:underline"
              >
                {t.name}
              </Link>
            </span>
          ))}
        </p>
      )}
      <FlowEditor
        key={template?.key ?? "empty"}
        flow={null}
        catalog={catalog}
        apiOrigin={
          process.env.MANDUO_PUBLIC_API_URL ?? process.env.MANDUO_API_URL ?? ""
        }
        initial={{
          name: template?.name ?? "",
          description: template?.description ?? "",
          definition: structuredClone(
            template?.definition ?? emptyDefinition()
          ),
        }}
      />
    </>
  )
}
