import type { Metadata } from "next"

import type { Session } from "@/components/assistant/actions"
import { FinanceDashboardView } from "@/components/dashboard/finance-dashboard"
import { KpiStrip } from "@/components/dashboard/kpi-strip"
import { QuickActions } from "@/components/dashboard/quick-actions"
import { TodoList, type Todo } from "@/components/dashboard/todo-list"
import type { OnboardingState } from "@/components/onboarding-actions"
import { OnboardingButton } from "@/components/onboarding-card"
import {
  api,
  type CostCenter,
  type CustomerPage,
  type FinanceDashboard,
  type InvoicePage,
  type Me,
  type TaxSettings,
  type TicketPage,
} from "@/lib/api"
import { formatCents } from "@/lib/money"
import { canBill, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Übersicht" }

const zone = "Europe/Berlin"
const today = new Intl.DateTimeFormat("de-DE", {
  weekday: "long",
  day: "numeric",
  month: "long",
  timeZone: zone,
})
const hourOf = new Intl.DateTimeFormat("de-DE", {
  hour: "numeric",
  hourCycle: "h23",
  timeZone: zone,
})

function greeting(now: Date) {
  const hour = Number(hourOf.format(now))
  if (hour < 11) return "Guten Morgen"
  if (hour < 18) return "Guten Tag"
  return "Guten Abend"
}

const count = (n: number, one: string, many: string) =>
  n === 1 ? `1 ${one}` : `${n} ${many}`

/** Seiten zählen nur ihre Treffer; Fehler oder fehlende Rechte zählen als 0. */
async function total(path: string) {
  const page = await optionalFeature(api<InvoicePage | TicketPage>(path))
  return page?.total ?? 0
}

export default async function Page({ searchParams }: PageProps<"/overview">) {
  const query = await searchParams
  const params = new URLSearchParams()
  const rawYear = typeof query.year === "string" ? query.year.trim() : ""
  if (/^\d{4}$/.test(rawYear)) params.set("year", rawYear)
  const rawPeriod = typeof query.period === "string" ? query.period.trim() : ""
  params.set("period", rawPeriod === "year" ? "year" : "12m")
  const rawRange =
    typeof query.widgetRange === "string" ? query.widgetRange.trim() : ""
  params.set("widgetRange", rawRange === "year" ? "year" : "3m")

  const [
    me,
    recent,
    onboarding,
    finance,
    costCenters,
    tax,
    drafts,
    ticketsDue,
    ticketsNew,
    sessions,
  ] = await Promise.all([
    api<Me>("/v1/me"),
    api<CustomerPage>("/v1/customers?limit=50"),
    api<OnboardingState>("/v1/onboarding"),
    optionalFeature(
      api<FinanceDashboard>(`/v1/dashboard/finance?${params.toString()}`)
    ),
    optionalFeature(api<{ items: CostCenter[] }>("/v1/cost-centers")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    total("/v1/invoices?status=draft&limit=1"),
    total("/v1/tickets?queue=due&limit=1"),
    total("/v1/tickets?queue=new&limit=1"),
    // Der Assistent ist ein Add-on; ohne ihn (oder im Testmodus) gibt es nichts zu zeigen.
    api<{ items: Session[] }>("/v1/assistant/sessions").catch(() => null),
  ])

  const chartOfAccounts =
    tax?.profile?.chartOfAccounts === "SKR03" ? "SKR03" : "SKR04"
  const priceInputMode =
    tax?.profile?.priceInputMode === "net" ? "net" : "gross"
  const now = new Date()
  const firstName = me.user.trim().split(/\s+/)[0] ?? ""

  const todos: Todo[] = []
  for (const s of sessions?.items ?? []) {
    if (s.status !== "waiting_input" && s.status !== "waiting_approval") {
      continue
    }
    todos.push({
      id: `assistant-${s.id}`,
      label: s.title,
      detail:
        s.status === "waiting_input"
          ? "KI-Assistent hat eine Frage"
          : "KI-Assistent braucht deine Freigabe",
      href: `/assistant/${s.id}`,
      tone: "warning",
    })
  }
  if (finance && finance.overdueCount > 0) {
    todos.unshift({
      id: "overdue",
      label: count(
        finance.overdueCount,
        "überfällige Rechnung",
        "überfällige Rechnungen"
      ),
      detail: "Zahlungserinnerung senden",
      href: "/invoices",
      figure: formatCents(finance.overdueGrossCents),
      tone: "danger",
    })
  }
  if (ticketsDue > 0) {
    todos.push({
      id: "tickets-due",
      label:
        count(ticketsDue, "Ticket wartet", "Tickets warten") + " auf Antwort",
      detail: "Erstantwort heute fällig oder überfällig",
      href: "/tickets?queue=due",
      figure: String(ticketsDue),
      tone: "warning",
    })
  }
  if (drafts > 0) {
    todos.push({
      id: "drafts",
      label: count(drafts, "Rechnungsentwurf", "Rechnungsentwürfe"),
      detail: "Prüfen und festsetzen",
      href: "/invoices/inbox",
      figure: String(drafts),
      tone: "info",
    })
  }
  if (ticketsNew > 0) {
    todos.push({
      id: "tickets-new",
      label: count(ticketsNew, "neues Ticket", "neue Tickets"),
      detail: "Noch niemandem zugewiesen",
      href: "/tickets?queue=new",
      figure: String(ticketsNew),
      tone: "neutral",
    })
  }

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
        <div className="min-w-0">
          <h1 className="text-[28px] leading-tight font-bold tracking-tight text-balance">
            {greeting(now)}
            {firstName && `, ${firstName}`}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {today.format(now)} · {me.tenant}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <OnboardingButton
            state={onboarding}
            canDismiss={me.role === "owner" || me.role === "admin"}
          />
          {finance && (
            <QuickActions
              canBill={canBill(me)}
              managed={me.managed}
              costCenters={costCenters?.items ?? []}
              paymentAccounts={finance.bankAccounts}
              vendorSuggestions={recent.items
                .map((c) => c.name)
                .filter((n): n is string => Boolean(n))}
              chartOfAccounts={chartOfAccounts}
              defaultPriceInputMode={priceInputMode}
            />
          )}
        </div>
      </div>
      {finance ? (
        <>
          <KpiStrip dashboard={finance} now={now} />
          <FinanceDashboardView
            dashboard={finance}
            todo={<TodoList items={todos} className="flex-1" />}
          />
        </>
      ) : (
        <TodoList items={todos} />
      )}
    </>
  )
}
