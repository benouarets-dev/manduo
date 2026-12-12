import { InboxIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextAreaField, TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import { Pager } from "@/components/pager"
import { PageHeader } from "@/components/page-header"
import { createRequest } from "@/components/sales/actions"
import { RequestStatus } from "@/components/sales/status"
import { api, type RequestPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { formatDateTime } from "@/lib/dates"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Anfragen" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/requests">) {
  const me = await getPortalMe()
  if (!me) return null
  const params = await searchParams
  const page = await api<RequestPage>(
    `/v1/portal/requests?${pageQuery(params, "requests")}`
  )
  return (
    <>
      <PageHeader
        icon={InboxIcon}
        title="Anfragen"
        description={`Frage ein Angebot bei ${me.tenant} an.`}
      >
        {canOrder(me) && (
          <CreateDialog
            key={String(params.new === "1")}
            defaultOpen={params.new === "1"}
            trigger="Neue Anfrage"
            title={params.new === "1" ? "Änderung anfragen" : "Neue Anfrage"}
            description="Beschreibe, was geändert werden soll. Daraus kann dein Dienstleister ein Angebot erstellen."
            action={createRequest}
            submit="Anfragen"
          >
            <IdempotencyKey />
            <TextField name="title" label="Titel" required />
            <TextAreaField name="description" label="Beschreibung" />
          </CreateDialog>
        )}
      </PageHeader>
      <ListView>
        <ListToolbar list="requests" />
        <DataTable
          columns={["Anfrage", "Von", "Gestellt am", "Status"]}
          empty="Noch keine Anfragen."
          rows={page.items.map((request) => [
            <span key="t" className="flex max-w-xl flex-col gap-0.5">
              <Link
                href={`/requests/${request.id}`}
                className="font-medium text-kumo-link hover:underline"
              >
                {request.title}
              </Link>
              <span className="text-sm whitespace-pre-wrap text-muted-foreground">
                {request.description}
              </span>
            </span>,
            request.contact,
            formatDateTime(request.createdAt),
            <RequestStatus key="s" status={request.status} />,
          ])}
        />
        <Pager total={page.total} />
      </ListView>
    </>
  )
}
