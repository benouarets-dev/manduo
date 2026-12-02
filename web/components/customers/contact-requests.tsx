import { ChevronDownIcon } from "lucide-react"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { closeRequest, createQuote } from "@/components/sales/actions"
import { QuoteDialog } from "@/components/sales/quote-dialog"
import { RequestStatus } from "@/components/sales/status"
import {
  api,
  type ArticlePage,
  type Branding,
  type Me,
  type Members,
  type NumberRange,
  type RequestPage,
  type TaxSettings,
  type TextTemplate,
} from "@/lib/api"
import { pageQuery, type Params } from "@/lib/paging"
import { defaultValidUntil, formatDateTime } from "@/lib/dates"
import { optionalFeature } from "@/lib/roles"

const requestPage = "requests"

export async function ContactRequests({
  me,
  params,
}: {
  me: Me
  params: Params
}) {
  const [
    page,
    articles,
    members,
    taxSettings,
    branding,
    textTemplates,
    numberRanges,
  ] = await Promise.all([
    api<RequestPage>(
      `/v1/requests?${pageQuery(params, "requests", requestPage)}`
    ),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<{ items: TextTemplate[] }>("/v1/text-templates")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
  ])
  const showRequests = Object.keys(params).some(
    (key) => key === requestPage || key.startsWith(`${requestPage}_`)
  )

  return (
    <details open={showRequests} className="group rounded-xl border bg-card">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-4 py-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
        <ChevronDownIcon
          aria-hidden
          className="size-4 -rotate-90 transition-transform group-open:rotate-0"
        />
        Eingegangene Anfragen ({page.total})
      </summary>
      <div className="flex flex-col gap-3 px-4 pb-4">
        <ListView>
        <ListToolbar list="requests" param={requestPage} />
        <DataTable
          columns={["Anfrage", "Kontakt", "Von", "Eingang", "Status", ""]}
          empty="Noch keine Anfragen."
          rows={page.items.map((request) => [
            <span key="t" className="flex max-w-md flex-col gap-0.5">
              <span className="font-medium">{request.title}</span>
              <span className="text-sm whitespace-pre-wrap text-muted-foreground">
                {request.description}
              </span>
            </span>,
            <Link
              key="c"
              href={`/customers/${request.customerId}`}
              className="text-kumo-link hover:underline"
            >
              {request.customer}
            </Link>,
            request.contact,
            formatDateTime(request.createdAt),
            <RequestStatus key="s" status={request.status} />,
            request.status === "open" && (
              <div key={request.id} className="flex justify-end gap-2">
                {!me.managed && (
                  <QuoteDialog
                    nextQuoteNumber={
                      numberRanges?.items.find(
                        (range) => range.kind === "quote"
                      )?.preview
                    }
                    action={createQuote}
                    request={request}
                    articles={articles?.items ?? []}
                    members={members?.items ?? []}
                    templates={textTemplates?.items ?? []}
                    branding={branding ?? null}
                    ourRef={me.externalRef}
                    validUntil={defaultValidUntil()}
                    taxSettings={taxSettings ?? null}
                  />
                )}
                <ActionForm
                  action={closeRequest.bind(null, request.id)}
                  submit="Schließen"
                  variant="ghost"
                  size="sm"
                  confirm="Die Anfrage wird ohne Angebot geschlossen."
                />
              </div>
            ),
          ])}
        />
        <Pager total={page.total} param={requestPage} />
        </ListView>
      </div>
    </details>
  )
}
