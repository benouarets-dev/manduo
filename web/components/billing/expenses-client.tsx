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
import { useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { ExpenseStudioDialog } from "@/components/billing/expense-studio-dialog"
import { deleteExpense } from "@/components/dashboard/actions"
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
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

const STATUS_LABEL: Record<Expense["status"], string> = {
  draft: "Entwurf",
  open: "Offen",
  paid: "Bezahlt",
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
  const statusFilter = params.get("status")
  const query = params.get("q") ?? ""
  const [studioOpen, setStudioOpen] = React.useState(false)
  const [editing, setEditing] = React.useState<Expense | null>(null)
  const [busyId, setBusyId] = React.useState<string | null>(null)

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    return expenses.filter((e) => {
      if (statusFilter && e.status !== statusFilter) return false
      if (!q) return true
      return (
        e.title.toLowerCase().includes(q) ||
        e.vendor.toLowerCase().includes(q) ||
        e.reference.toLowerCase().includes(q) ||
        e.category.toLowerCase().includes(q)
      )
    })
  }, [expenses, statusFilter, query])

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
          label="Belege"
          value={filtered.length}
          icon={FileTextIcon}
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
            "Brutto",
            "",
          ]}
          numericColumns={[5]}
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
