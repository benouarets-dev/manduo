import {
  ArrowRightIcon,
  LayoutDashboardIcon,
  LifeBuoyIcon,
  PencilRulerIcon,
  ReceiptTextIcon,
} from "lucide-react"
import Link from "next/link"

import { ListEmpty } from "@/components/data-table"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { DropdownMenuItem } from "@/components/ui/dropdown-menu"
import { SplitButton } from "@/components/ui/split-button"
import {
  api,
  type ExternalQuotePage,
  type InvoicePage,
  type PortalMe,
  type ProjectPage,
  type QuotePage,
  type RequestPage,
  type TicketPage,
} from "@/lib/api"
import { formatAmount } from "@/lib/money"
import { canOrder, canSeeInvoices } from "@/lib/portal"

type Item = { href: string; title: string; status: string }

function WorkList({ items }: { items: Item[] }) {
  return (
    <ul className="divide-y rounded-xl border bg-card">
      {items.map(({ href, title, status }) => (
        <li key={href}>
          <Link
            href={href}
            className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 px-4 py-3 hover:bg-muted/50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring sm:grid-cols-[minmax(0,1fr)_auto_auto]"
          >
            <span className="min-w-0 text-sm font-medium wrap-anywhere">
              {title}
            </span>
            <Badge
              variant="outline"
              className="col-start-1 row-start-2 w-fit sm:col-start-2 sm:row-start-1"
            >
              {status}
            </Badge>
            <ArrowRightIcon
              className="col-start-2 row-span-2 row-start-1 size-4 text-muted-foreground sm:col-start-3 sm:row-span-1"
              aria-hidden
            />
          </Link>
        </li>
      ))}
    </ul>
  )
}

export async function PortalWork({ me }: { me: PortalMe }) {
  const mayOrder = canOrder(me)
  const mayReview = mayOrder || me.contact.approver
  const [requests, tickets, projects, quotes, external, invoices] =
    await Promise.all([
      api<RequestPage>("/v1/portal/requests?status=open,quoted&limit=5"),
      api<TicketPage>(
        "/v1/portal/tickets?status=open,in_progress,waiting&limit=20"
      ),
      api<ProjectPage>("/v1/portal/projects?status=open&limit=5"),
      mayReview && !me.managed
        ? api<QuotePage>("/v1/portal/quotes?status=sent&limit=5")
        : null,
      mayReview && me.managed
        ? api<ExternalQuotePage>(
            "/v1/portal/external-quotes?status=open&limit=5"
          )
        : null,
      canSeeInvoices(me)
        ? api<InvoicePage>(
            "/v1/portal/invoices?status=open,partially_paid&limit=5"
          )
        : null,
    ])
  const action: Item[] = [
    ...(quotes?.items ?? [])
      .filter((quote) => !quote.expired)
      .map((quote) => ({
        href: `/quotes/${quote.id}`,
        title: quote.title,
        status: "Angebot prüfen",
      })),
    ...(external?.items ?? [])
      .filter(
        (quote) => quote.status === "open" && quote.transfer !== "pending"
      )
      .map((quote) => ({
        href: `/billing/quotes?q=${encodeURIComponent(quote.number)}`,
        title: quote.title || quote.number,
        status: "Angebot prüfen",
      })),
    ...tickets.items
      .filter((ticket) => ticket.status === "waiting")
      .map((ticket) => ({
        href: `/tickets/${ticket.id}`,
        title: ticket.subject,
        status: "Antworten",
      })),
    ...(invoices?.items ?? [])
      .filter(
        (invoice) =>
          invoice.type !== "credit_note" && invoice.type !== "cancellation"
      )
      .map((invoice) => ({
        href: `/billing/invoices?q=${encodeURIComponent(invoice.number)}`,
        title: `${invoice.number} · ${invoice.title}`,
        status: `${formatAmount(invoice.grossCents - invoice.paidCents, invoice.currency)} offen`,
      })),
  ]
  const active: Item[] = [
    ...requests.items.map((request) => ({
      href: `/requests/${request.id}`,
      title: request.title,
      status:
        request.status === "quoted"
          ? "Angebot erstellt"
          : "Anfrage eingegangen",
    })),
    ...tickets.items
      .filter((ticket) => ticket.status !== "waiting")
      .slice(0, 5)
      .map((ticket) => ({
        href: `/tickets/${ticket.id}`,
        title: ticket.subject,
        status:
          ticket.status === "in_progress" ? "In Bearbeitung" : "Ticket offen",
      })),
    ...projects.items
      .filter((project) => project.status !== "completed")
      .map((project) => ({
        href: `/projects/${project.id}`,
        title: project.title,
        status: "Projekt ansehen",
      })),
  ]

  return (
    <>
      <PageHeader icon={LayoutDashboardIcon} title="Meine Vorgänge">
        {mayOrder && (
          <SplitButton
            label="Neuer Vorgang"
            menu={
              <>
                <DropdownMenuItem render={<Link href="/requests?new=1" />}>
                  <PencilRulerIcon aria-hidden />
                  Änderung anfragen
                </DropdownMenuItem>
                {canSeeInvoices(me) && (
                  <DropdownMenuItem
                    render={<Link href="/tickets?new=billing" />}
                  >
                    <ReceiptTextIcon aria-hidden />
                    Rechnung klären
                  </DropdownMenuItem>
                )}
              </>
            }
          >
            <Button
              nativeButton={false}
              render={<Link href="/tickets?new=bug" />}
            >
              <LifeBuoyIcon aria-hidden />
              Störung melden
            </Button>
          </SplitButton>
        )}
      </PageHeader>
      <div className="flex flex-col gap-8">
        <SettingsSection title="Jetzt zu erledigen">
          {action.length ? (
            <WorkList items={action} />
          ) : (
            <ListEmpty message="Aktuell steht für dich nichts zur Bearbeitung an." />
          )}
        </SettingsSection>
        <SettingsSection title="Laufende Vorgänge">
          {active.length ? (
            <WorkList items={active} />
          ) : (
            <ListEmpty message="Keine laufenden Vorgänge." />
          )}
        </SettingsSection>
      </div>
    </>
  )
}
