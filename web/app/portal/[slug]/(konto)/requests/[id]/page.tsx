import { InboxIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"
import type { ReactNode } from "react"

import { InvoiceStatus } from "@/components/billing/invoice-list"
import { PageHeader } from "@/components/page-header"
import { QuoteStatus, RequestStatus } from "@/components/sales/status"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import {
  api,
  type InvoicePage,
  type OrderPage,
  type Project,
  type QuotePage,
  type Request,
} from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatAmount, formatCents } from "@/lib/money"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Anfrage" }

const linkStyle = "font-medium text-kumo-link hover:underline"

type RequestEvent = {
  key: string
  date: string
  label: string
  href?: string
  detail?: string
  status?: ReactNode
}

export default async function Page({
  params,
}: {
  params: Promise<{ slug: string; id: string }>
}) {
  const { id } = await params
  if (!/^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/i.test(id)) notFound()
  const me = await getPortalMe()
  if (!me) return null
  const request = await optionalFeature(
    api<Request>(`/v1/portal/requests/${id}`)
  )
  if (!request) notFound()

  const query = `request=${id}&limit=100`
  const [quotes, orders, invoices] = await Promise.all([
    api<QuotePage>(`/v1/portal/quotes?${query}`),
    api<OrderPage>(`/v1/portal/orders?${query}`),
    canSeeInvoices(me)
      ? api<InvoicePage>(`/v1/portal/invoices?${query}`)
      : null,
  ])
  const projects = await Promise.all(
    orders.items.flatMap(({ projectId }) =>
      projectId
        ? [optionalFeature(api<Project>(`/v1/portal/projects/${projectId}`))]
        : []
    )
  )
  const events: RequestEvent[] = [
    {
      key: request.id,
      date: request.createdAt,
      label: "Anfrage eingereicht",
    },
    ...quotes.items.map((quote) => ({
      key: quote.id,
      date: quote.sentAt || quote.createdAt,
      label: `Angebot · ${quote.title}`,
      href: `/quotes/${quote.id}`,
      detail: formatCents(quote.totals.grossCents),
      status: <QuoteStatus quote={quote} />,
    })),
    ...orders.items.map((order) => ({
      key: order.id,
      date: order.acceptedAt,
      label: `Auftrag · ${order.number}`,
      href: `/orders?q=${encodeURIComponent(order.number)}`,
      status: (
        <Badge variant="outline">
          {
            {
              active: "Angenommen",
              completed: "Abgeschlossen",
              cancelled: "Storniert",
              withdrawn: "Widerrufen",
            }[order.status]
          }
        </Badge>
      ),
    })),
    ...projects.flatMap((project) =>
      project
        ? [
            {
              key: project.id,
              date: project.createdAt,
              label: `Projekt · ${project.title}`,
              href: `/projects/${project.id}`,
              status: (
                <Badge variant="outline">
                  {project.status === "completed" ? "Abgeschlossen" : "Offen"}
                </Badge>
              ),
            },
          ]
        : []
    ),
    ...(invoices?.items ?? []).map((invoice) => ({
      key: invoice.id,
      date: invoice.date,
      label: `Rechnung · ${invoice.number}`,
      href: `/billing/invoices?q=${encodeURIComponent(invoice.number)}`,
      detail: formatAmount(invoice.grossCents, invoice.currency),
      status: <InvoiceStatus invoice={invoice} />,
    })),
  ]
  events.sort((a, b) => Date.parse(a.date) - Date.parse(b.date))

  return (
    <>
      <PageHeader icon={InboxIcon} title={request.title}>
        <RequestStatus status={request.status} />
      </PageHeader>
      <Link href="/requests" className={linkStyle}>
        Alle Anfragen
      </Link>
      {request.description && (
        <p className="whitespace-pre-wrap">{request.description}</p>
      )}
      <SettingsSection title="Verlauf">
        <ol className="ml-2 space-y-4 border-l pl-5">
          {events.map(({ key, date, label, href, detail, status }) => (
            <li
              key={key}
              className="relative space-y-1 before:absolute before:top-2 before:-left-6 before:size-2 before:rounded-full before:bg-muted-foreground"
            >
              <time
                dateTime={date}
                className="block text-xs text-muted-foreground"
              >
                {date.length === 10 ? formatDate(date) : formatDateTime(date)}
              </time>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                {href ? (
                  <Link href={href} className={linkStyle}>
                    {label}
                  </Link>
                ) : (
                  <span>{label}</span>
                )}
                {status}
                {detail && (
                  <span className="text-muted-foreground">{detail}</span>
                )}
              </div>
            </li>
          ))}
        </ol>
      </SettingsSection>
    </>
  )
}
