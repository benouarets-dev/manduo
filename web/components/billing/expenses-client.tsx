"use client"

import { NewTabHint } from "@/components/new-tab-hint"
import {
  ArrowDownLeftIcon,
  ArrowUpRightIcon,
  EllipsisIcon,
  FileTextIcon,
  PaperclipIcon,
  PencilIcon,
  PlusIcon,
  ReceiptIcon,
  ScanLineIcon,
  Trash2Icon,
  WalletIcon,
} from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { ExpenseStudioDialog } from "@/components/billing/expense-studio-dialog"
import { deleteExpense, getExpense } from "@/components/dashboard/actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { MetricCard } from "@/components/overview"
import { PageHeader } from "@/components/page-header"
import type { CostCenter, Expense, PaymentAccount } from "@/lib/api"
import { daysFromToday, formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

const STATUS_LABEL: Record<Expense["status"], string> = {
  draft: "Entwurf",
  open: "Offen",
  paid: "Bezahlt",
}

/** Noch zu zahlen: offene Ausgaben (Einnahmebelege und Entwürfe zählen nicht). */
const payable = (e: Expense) =>
  e.voucherType === "expense" && e.status === "open"

function matchesDue(e: Expense, due: string | null) {
  if (!due) return true
  if (!payable(e)) return false
  switch (due) {
    case "overdue":
      return Boolean(e.dueDate) && daysFromToday(e.dueDate!) < 0
    case "week":
      return (
        Boolean(e.dueDate) &&
        daysFromToday(e.dueDate!) >= 0 &&
        daysFromToday(e.dueDate!) <= 7
      )
    case "discount":
      return (
        e.discountRate > 0 &&
        Boolean(e.discountUntil) &&
        daysFromToday(e.discountUntil!) >= 0
      )
    case "dunned":
      return e.dunningLevel > 0
    default:
      return true
  }
}

/** Fälligkeit mit Abstand zu heute; überfällig und bald fällig sind hervorgehoben. */
function DueCell({ expense }: { expense: Expense }) {
  if (!expense.dueDate) {
    return <span className="text-muted-foreground">–</span>
  }
  const open = payable(expense)
  const days = daysFromToday(expense.dueDate)
  const discountDays =
    open && expense.discountRate > 0 && expense.discountUntil
      ? daysFromToday(expense.discountUntil)
      : -1
  return (
    <div className="space-y-0.5">
      <div className="whitespace-nowrap tabular-nums">
        {formatDate(expense.dueDate)}
      </div>
      {open && (
        <div className="flex flex-wrap gap-1">
          {days < 0 ? (
            <Badge variant="destructive">
              {days === -1 ? "1 Tag" : `${-days} Tage`} überfällig
            </Badge>
          ) : days === 0 ? (
            <Badge variant="warning">heute fällig</Badge>
          ) : days <= 7 ? (
            <Badge variant="warning">
              in {days === 1 ? "1 Tag" : `${days} Tagen`}
            </Badge>
          ) : null}
          {expense.dunningLevel > 0 && (
            <Badge variant="outline">{expense.dunningLevel}. Mahnung</Badge>
          )}
        </div>
      )}
      {discountDays >= 0 && (
        <div className="text-xs text-muted-foreground">
          {(expense.discountRate / 100).toLocaleString("de-DE")} % Skonto bis{" "}
          {formatDate(expense.discountUntil!)}
        </div>
      )}
    </div>
  )
}

export function ExpensesClient({
  expenses,
  costCenters,
  paymentAccounts,
  vendorSuggestions,
  canBill,
  chartOfAccounts = "SKR04",
  defaultPriceInputMode = "gross",
}: {
  expenses: Expense[]
  costCenters: CostCenter[]
  paymentAccounts: PaymentAccount[]
  vendorSuggestions: string[]
  canBill: boolean
  chartOfAccounts?: "SKR04" | "SKR03"
  defaultPriceInputMode?: "net" | "gross"
}) {
  const router = useRouter()
  const params = useSearchParams()
  const pathname = usePathname()
  const statusFilter = params.get("status")
  const dueFilter = params.get("due")
  const openId = params.get("open")
  const query = params.get("q") ?? ""
  const [studioOpen, setStudioOpen] = React.useState(false)
  const [editing, setEditing] = React.useState<Expense | null>(null)
  const [busyId, setBusyId] = React.useState<string | null>(null)

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    return expenses.filter((e) => {
      if (statusFilter && e.status !== statusFilter) return false
      if (!matchesDue(e, dueFilter)) return false
      if (!q) return true
      return (
        e.title.toLowerCase().includes(q) ||
        e.vendor.toLowerCase().includes(q) ||
        e.reference.toLowerCase().includes(q) ||
        e.category.toLowerCase().includes(q)
      )
    })
  }, [expenses, statusFilter, dueFilter, query])

  // Aus einer Benachrichtigung („/expenses?open=<id>“) direkt den Beleg öffnen.
  React.useEffect(() => {
    if (!openId) return
    let active = true
    const next = new URLSearchParams(params.toString())
    next.delete("open")
    const clean = next.size ? `${pathname}?${next}` : pathname
    void (async () => {
      const found =
        expenses.find((e) => e.id === openId) ?? (await getExpense(openId))
      if (!active) return
      router.replace(clean, { scroll: false })
      if (!found) {
        toast.error("Der Beleg wurde nicht gefunden.")
        return
      }
      if (canBill) {
        setEditing(found)
        setStudioOpen(true)
      }
    })()
    return () => {
      active = false
    }
  }, [openId, expenses, canBill, params, pathname, router])

  const openPayables = expenses.filter(payable)
  const overdueCount = openPayables.filter(
    (e) => e.dueDate && daysFromToday(e.dueDate) < 0
  ).length

  const totals = filtered.reduce(
    (sum, expense) => {
      if (expense.voucherType === "income") sum.income += expense.grossCents
      else sum.expenses += expense.grossCents
      return sum
    },
    { income: 0, expenses: 0 }
  )

  function openCreate() {
    setEditing(null)
    setStudioOpen(true)
  }

  async function handleDelete(id: string) {
    setBusyId(id)
    try {
      const res = await deleteExpense(id)
      if (res.error) {
        toast.error(res.error)
      } else {
        toast.success("Beleg gelöscht.")
        router.refresh()
      }
    } finally {
      setBusyId(null)
    }
  }

  return (
    <>
      <PageHeader
        icon={ReceiptIcon}
        title="Ausgaben"
        info="Lade Eingangsrechnungen als PDF, ZUGFeRD, XRechnung XML oder Foto hoch. Manduo liest Belegdaten automatisch aus."
      >
        {canBill && (
          <Button type="button" data-shortcut="new" onClick={openCreate}>
            <ScanLineIcon aria-hidden />
            Beleg scannen
          </Button>
        )}
      </PageHeader>
      <section
        className="grid gap-px overflow-hidden rounded-xl border bg-card *:rounded-none *:border-0 *:shadow-[1px_0_0_0_var(--color-border),0_1px_0_0_var(--color-border)] sm:grid-cols-2 lg:grid-cols-4"
        aria-label="Kennzahlen der Belegliste"
      >
        <MetricCard
          label="Offen zu zahlen"
          value={formatCents(
            openPayables.reduce((sum, e) => sum + e.grossCents, 0)
          )}
          href="/expenses?status=open"
          icon={FileTextIcon}
          description={
            overdueCount > 0
              ? `${overdueCount} überfällig`
              : `${openPayables.length} ${openPayables.length === 1 ? "Beleg" : "Belege"}`
          }
        />
        <MetricCard
          label="Einnahmen (brutto)"
          value={formatCents(totals.income)}
          icon={ArrowDownLeftIcon}
        />
        <MetricCard
          label="Ausgaben (brutto)"
          value={formatCents(totals.expenses)}
          icon={ArrowUpRightIcon}
        />
        <MetricCard
          label="Saldo (brutto)"
          value={formatCents(totals.income - totals.expenses)}
          icon={WalletIcon}
        />
      </section>
      <ListView label="Belege">
        <ListToolbar list="expenses" />
        <DataTable
          columns={[
            "Datum",
            "Belegnr.",
            "Lieferant / Bezeichnung",
            "Kategorie",
            "Status",
            "Fällig",
            "Brutto",
            "",
          ]}
          numericColumns={[6]}
          empty={
            expenses.length
              ? "Keine passenden Belege."
              : "Noch keine Belege erfasst."
          }
          emptyAction={
            canBill &&
            expenses.length === 0 && (
              <Button size="sm" variant="outline" onClick={openCreate}>
                <PlusIcon />
                Ersten Beleg hochladen &amp; scannen
              </Button>
            )
          }
          rowKeys={filtered.map((exp) => exp.id)}
          rows={filtered.map((exp) => [
            <span
              key="date"
              className="whitespace-nowrap text-muted-foreground tabular-nums"
            >
              {formatDate(exp.expenseDate)}
            </span>,
            <span key="ref" className="font-mono text-xs">
              {exp.reference || "–"}
            </span>,
            <div key="title" className="flex items-center gap-2">
              <div className="min-w-0">
                <div className="truncate font-medium">{exp.title}</div>
                <div className="truncate text-xs text-muted-foreground">
                  {[exp.vendor, exp.costCenterName]
                    .filter(Boolean)
                    .join(" · ") || "–"}
                </div>
              </div>
            </div>,
            <span key="category" className="text-muted-foreground">
              {exp.category}
            </span>,
            <Badge
              key="status"
              variant={
                exp.status === "paid"
                  ? "secondary"
                  : exp.status === "draft"
                    ? "outline"
                    : "default"
              }
            >
              {STATUS_LABEL[exp.status]}
            </Badge>,
            <DueCell key="due" expense={exp} />,
            <span
              key="gross"
              className={`font-semibold ${
                exp.voucherType === "income"
                  ? "text-foreground dark:text-muted-foreground"
                  : ""
              }`}
            >
              {exp.voucherType === "income" ? "+" : "−"}
              {formatCents(exp.grossCents)}
            </span>,
            <React.Fragment key="actions">
              {(canBill || exp.hasReceipt) && (
                <DropdownMenu>
                  <DropdownMenuTrigger
                    render={
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Aktionen für ${exp.title}`}
                        disabled={busyId === exp.id}
                      />
                    }
                  >
                    <EllipsisIcon aria-hidden />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-48">
                    {exp.hasReceipt && (
                      <DropdownMenuLinkItem
                        render={
                          <a
                            href={`/expenses/${encodeURIComponent(exp.id)}/receipt`}
                            target="_blank"
                            rel="noreferrer"
                          />
                        }
                      >
                        <PaperclipIcon aria-hidden /> Beleg öffnen
                        <NewTabHint />
                      </DropdownMenuLinkItem>
                    )}
                    {canBill && (
                      <>
                        <DropdownMenuItem
                          onClick={() => {
                            setEditing(exp)
                            setStudioOpen(true)
                          }}
                        >
                          <PencilIcon aria-hidden /> Bearbeiten
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          variant="destructive"
                          onClick={() => handleDelete(exp.id)}
                        >
                          <Trash2Icon aria-hidden /> Löschen
                        </DropdownMenuItem>
                      </>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </React.Fragment>,
          ])}
        />
      </ListView>
      {canBill && (
        <ExpenseStudioDialog
          open={studioOpen}
          onOpenChange={setStudioOpen}
          expense={editing}
          costCenters={costCenters}
          paymentAccounts={paymentAccounts}
          vendorSuggestions={vendorSuggestions}
          chartOfAccounts={chartOfAccounts}
          defaultPriceInputMode={defaultPriceInputMode}
          onSaved={() => router.refresh()}
        />
      )}
    </>
  )
}
