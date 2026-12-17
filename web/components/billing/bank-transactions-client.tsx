"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  ArrowLeftRightIcon,
  CheckCircle2Icon,
  EllipsisIcon,
  HandCoinsIcon,
  UndoIcon,
  WalletIcon,
  LandmarkIcon,
  Link2Icon,
  SettingsIcon,
  Trash2Icon,
  UnlinkIcon,
} from "lucide-react"
import Link from "next/link"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  createBankTransaction,
  createBankTransfer,
  deleteBankTransaction,
  matchBankTransaction,
  setBankTransactionKind,
} from "@/components/billing/bank-actions"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { BankHeaderActions } from "@/components/billing/bank-import"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import {
  Carousel,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
} from "@/components/ui/carousel"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { DateInput } from "@/components/ui/date-input"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type {
  BankTransaction,
  Expense,
  Invoice,
  PaymentAccount,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents, parseDecimal } from "@/lib/money"

function todayISO() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
}

const ACCOUNT_TYPE_LABEL: Record<PaymentAccount["accountType"], string> = {
  bank: "Bankkonto",
  online: "Online-Konto",
  mollie: "Mollie",
  stripe: "Stripe",
  clearing: "Verrechnung",
  cash: "Kasse",
}

type BookingKind =
  | "payment_in"
  | "payment_out"
  | "transfer"
  | "cash_withdrawal"
  | "cash_deposit"
  | "private_withdrawal"
  | "private_deposit"

const BOOKING_KIND_LABEL: Record<BookingKind, string> = {
  payment_in: "Zahlungseingang (+)",
  payment_out: "Zahlungsausgang (−)",
  transfer: "Umbuchung zwischen eigenen Konten",
  cash_withdrawal: "Bargeld abheben (Konto → Kasse)",
  cash_deposit: "Bargeld einzahlen (Kasse → Konto)",
  private_withdrawal: "Privatentnahme",
  private_deposit: "Privateinlage",
}

export function BankTransactionsClient({
  accounts,
  transactions,
  invoices,
  expenses,
  canBill,
}: {
  accounts: PaymentAccount[]
  transactions: BankTransaction[]
  invoices: Invoice[]
  expenses: Expense[]
  canBill: boolean
}) {
  const router = useRouter()
  const pathname = usePathname()
  const params = useSearchParams()
  const accountFilter = params.get("account") ?? ""
  const assignmentFilter = params.get("assignment") ?? ""
  const query = params.get("q") ?? ""

  function accountHref(id: string) {
    const next = new URLSearchParams(params)
    if (id) next.set("account", id)
    else next.delete("account")
    return next.size ? `${pathname}?${next}` : pathname
  }

  const [createOpen, setCreateOpen] = React.useState(false)
  const [newAccountId, setNewAccountId] = React.useState(
    accounts.find((a) => a.isDefault)?.id || accounts[0]?.id || ""
  )
  const [newDate, setNewDate] = React.useState(todayISO)
  const [newCounterparty, setNewCounterparty] = React.useState("")
  const [newPurpose, setNewPurpose] = React.useState("")
  const [newKind, setNewKind] = React.useState<BookingKind>("payment_in")
  const [transferFrom, setTransferFrom] = React.useState("")
  const [transferTo, setTransferTo] = React.useState("")
  const [newAmount, setNewAmount] = React.useState("")
  const [saving, setSaving] = React.useState(false)

  // Zuordnungs-Dialog
  const [matchingTx, setMatchingTx] = React.useState<BankTransaction | null>(
    null
  )
  const [matchKind, setMatchKind] = React.useState<"invoice" | "expense">(
    "invoice"
  )
  const [matchTargetId, setMatchTargetId] = React.useState("")

  const totalBalance = accounts.reduce((s, a) => s + a.balanceCents, 0)
  const unmatchedCount = transactions.filter((t) => !t.matched).length
  const scorePct =
    transactions.length === 0
      ? 100
      : Math.round(
          ((transactions.length - unmatchedCount) / transactions.length) * 100
        )

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    return transactions.filter((t) => {
      if (accountFilter && t.paymentAccountId !== accountFilter) return false
      if (assignmentFilter === "open" && t.matched) return false
      if (assignmentFilter === "matched" && !t.matched) return false
      if (!q) return true
      return [t.counterparty, t.purpose, t.paymentAccountName].some((value) =>
        value?.toLowerCase().includes(q)
      )
    })
  }, [transactions, accountFilter, assignmentFilter, query])

  const cashAccount = accounts.find((a) => a.accountType === "cash")
  const bankAccount =
    accounts.find((a) => a.accountType === "bank" && a.isDefault) ??
    accounts.find((a) => a.accountType === "bank")
  const isTransfer =
    newKind === "transfer" ||
    newKind === "cash_withdrawal" ||
    newKind === "cash_deposit"
  const isPrivate =
    newKind === "private_withdrawal" || newKind === "private_deposit"

  function chooseKind(kind: BookingKind) {
    setNewKind(kind)
    // Bargeld abheben: Bank → Kasse; einzahlen: Kasse → Bank.
    if (kind === "cash_withdrawal") {
      setTransferFrom(bankAccount?.id ?? "")
      setTransferTo(cashAccount?.id ?? "")
    } else if (kind === "cash_deposit") {
      setTransferFrom(cashAccount?.id ?? "")
      setTransferTo(bankAccount?.id ?? "")
    }
  }

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault()
    const absCents = parseDecimal(newAmount || "", 2)
    if (absCents === null || absCents <= 0) {
      toast.error("Bitte einen gültigen Betrag angeben.")
      return
    }
    setSaving(true)
    try {
      const res = isTransfer
        ? await createBankTransfer({
            fromAccountId: transferFrom,
            toAccountId: transferTo,
            bookingDate: newDate || todayISO(),
            amountCents: absCents,
            purpose:
              newPurpose.trim() ||
              (newKind === "cash_withdrawal"
                ? "Bargeldabhebung"
                : newKind === "cash_deposit"
                  ? "Bargeldeinzahlung"
                  : "Umbuchung"),
          })
        : await createBankTransaction({
            paymentAccountId: newAccountId,
            bookingDate: newDate || todayISO(),
            counterparty: isPrivate ? "Privat" : newCounterparty.trim(),
            purpose: newPurpose.trim(),
            amountCents:
              newKind === "payment_out" || newKind === "private_withdrawal"
                ? -absCents
                : absCents,
            kind: isPrivate ? newKind : "regular",
          })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(isTransfer ? "Umbuchung erfasst." : "Buchung erfasst.")
      setCreateOpen(false)
      setNewCounterparty("")
      setNewPurpose("")
      setNewAmount("")
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  function openMatchDialog(tx: BankTransaction) {
    setMatchingTx(tx)
    if (tx.amountCents >= 0) {
      setMatchKind("invoice")
      setMatchTargetId(tx.matchedInvoiceId || invoices[0]?.id || "")
    } else {
      setMatchKind("expense")
      setMatchTargetId(tx.matchedExpenseId || expenses[0]?.id || "")
    }
  }

  async function handleMatchSubmit() {
    if (!matchingTx || !matchTargetId) return
    setSaving(true)
    try {
      const res = await matchBankTransaction(
        matchingTx.id,
        matchKind === "invoice"
          ? { invoiceId: matchTargetId, expenseId: null }
          : { invoiceId: null, expenseId: matchTargetId }
      )
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Zahlung erfolgreich zugeordnet.")
      setMatchingTx(null)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function handleUnmatch(tx: BankTransaction) {
    const res = await matchBankTransaction(tx.id, {
      invoiceId: null,
      expenseId: null,
    })
    if (!res.ok) {
      toast.error(res.error)
    } else {
      toast.success("Zuordnung aufgehoben.")
      router.refresh()
    }
  }

  async function handleKind(
    tx: BankTransaction,
    kind: "regular" | "private_deposit" | "private_withdrawal"
  ) {
    const res = await setBankTransactionKind(tx.id, kind)
    if (!res.ok) {
      toast.error(res.error)
      return
    }
    toast.success(
      kind === "regular"
        ? "Wieder als normale Zahlung markiert."
        : kind === "private_deposit"
          ? "Als Privateinlage markiert."
          : "Als Privatentnahme markiert."
    )
    router.refresh()
  }

  async function handleDelete(tx: BankTransaction) {
    const res = await deleteBankTransaction(tx.id)
    if (!res.ok) {
      toast.error(res.error)
    } else {
      toast.success("Transaktion gelöscht.")
      router.refresh()
    }
  }

  return (
    <>
      <PageHeader
        icon={LandmarkIcon}
        title="Zahlungen"
        info="Ordne Bank-Transaktionen deinen Rechnungen und Belegen zu, um deinen Buchhaltungsscore auf 100 % zu bringen."
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/settings?tab=accounting" />}
        >
          <SettingsIcon />
          Konten verwalten
        </Button>
        {canBill && (
          <BankHeaderActions
            accounts={accounts}
            onCreate={() => setCreateOpen(true)}
          />
        )}
      </PageHeader>
      {/* Kontokarten als Karussell; die Gesamtsaldo-Karte steht immer vorn. */}
      <Carousel opts={{ align: "start" }} className="w-full">
        <CarouselContent className="-ml-3">
          <CarouselItem className="basis-full pl-3 sm:basis-1/2 lg:basis-1/4">
            <Link
              href={accountHref("")}
              scroll={false}
              aria-current={accountFilter === "" ? "true" : undefined}
              className={`block h-full rounded-xl border p-4 text-left transition-colors ${
                accountFilter === ""
                  ? "border-primary bg-primary/5"
                  : "bg-card hover:bg-muted/30"
              }`}
            >
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Gesamtsaldo</span>
                <Badge variant="secondary">{scorePct}% verbucht</Badge>
              </div>
              <div className="mt-1.5 text-xl font-bold tabular-nums">
                {formatCents(totalBalance)}
              </div>
            </Link>
          </CarouselItem>
          {accounts.map((acc) => (
            <CarouselItem
              key={acc.id}
              className="basis-full pl-3 sm:basis-1/2 lg:basis-1/4"
            >
              <Link
                href={accountHref(acc.id)}
                scroll={false}
                aria-current={accountFilter === acc.id ? "true" : undefined}
                className={`block h-full rounded-xl border p-4 text-left transition-colors ${
                  accountFilter === acc.id
                    ? "border-primary bg-primary/5"
                    : "bg-card hover:bg-muted/30"
                }`}
              >
                <div className="flex items-center justify-between text-xs text-muted-foreground">
                  <span className="truncate font-medium text-foreground">
                    {acc.name}
                  </span>
                  <Badge variant="outline">
                    {ACCOUNT_TYPE_LABEL[acc.accountType]}
                  </Badge>
                </div>
                <div className="mt-1.5 text-xl font-bold tabular-nums">
                  {formatCents(acc.balanceCents)}
                </div>
              </Link>
            </CarouselItem>
          ))}
        </CarouselContent>
        <CarouselPrevious className="-left-3 bg-background shadow-sm disabled:opacity-0" />
        <CarouselNext className="-right-3 bg-background shadow-sm disabled:opacity-0" />
      </Carousel>

      <ListView label="Bank-Transaktionen">
        <ListToolbar
          list="bankTransactions"
          extraFilters={[
            {
              name: "account",
              label: "Konto",
              options: accounts.map((acc) => [acc.id, acc.name]),
            },
          ]}
        />
        <DataTable
          columns={[
            "Datum",
            "Konto",
            "Gegenpartei & Verwendungszweck",
            "Zuordnung",
            "Betrag",
            "",
          ]}
          numericColumns={[4]}
          empty={
            transactions.length === 0
              ? "Noch keine Bank-Transaktionen vorhanden."
              : assignmentFilter === "open" && unmatchedCount === 0
                ? "Alle Transaktionen sind bereits zugeordnet!"
                : "Keine passenden Transaktionen."
          }
          rowKeys={filtered.map((tx) => tx.id)}
          rows={filtered.map((tx) => [
            <span
              key="date"
              className="flex flex-col whitespace-nowrap text-muted-foreground tabular-nums"
            >
              {formatDate(tx.bookingDate)}
              {tx.bookedAt && (
                <span className="text-xs">
                  {new Date(tx.bookedAt).toLocaleTimeString("de-DE", {
                    hour: "2-digit",
                    minute: "2-digit",
                    timeZone: "Europe/Berlin",
                  })}{" "}
                  Uhr
                </span>
              )}
            </span>,
            tx.paymentAccountName,
            <div key="counterparty">
              <div className="font-medium">{tx.counterparty}</div>
              {tx.purpose && (
                <div className="text-xs text-muted-foreground">
                  {tx.purpose}
                </div>
              )}
            </div>,
            tx.kind === "transfer" ? (
              <Badge key="match" variant="outline" className="gap-1">
                <ArrowLeftRightIcon className="size-3" />
                Umbuchung
                {tx.transferAccountName
                  ? ` ${tx.amountCents < 0 ? "an" : "von"} ${tx.transferAccountName}`
                  : ""}
              </Badge>
            ) : tx.kind === "private_withdrawal" ||
              tx.kind === "private_deposit" ? (
              <Badge key="match" variant="outline">
                {tx.kind === "private_withdrawal"
                  ? "Privatentnahme"
                  : "Privateinlage"}
              </Badge>
            ) : tx.matched ? (
              <Badge
                key="match"
                variant="outline"
                className="gap-1 border-border bg-muted text-foreground dark:text-muted-foreground"
              >
                <CheckCircle2Icon className="size-3" />
                {tx.matchedInvoiceNumber
                  ? `Rechnung ${tx.matchedInvoiceNumber}`
                  : tx.matchedExpenseTitle
                    ? `Beleg: ${tx.matchedExpenseTitle}`
                    : "Zugeordnet"}
              </Badge>
            ) : (
              <Badge key="match" variant="secondary">
                Ohne Beleg
              </Badge>
            ),
            <span
              key="amount"
              className={
                tx.amountCents > 0
                  ? "rounded-md bg-muted px-2 py-0.5 font-semibold text-foreground dark:text-muted-foreground"
                  : "font-semibold"
              }
            >
              {formatCents(tx.amountCents)}
            </span>,
            canBill && (
              <DropdownMenu key="actions">
                <DropdownMenuTrigger
                  render={
                    <Button
                      type="button"
                      size="icon-sm"
                      variant="ghost"
                      aria-label={`Aktionen für ${tx.counterparty}`}
                    />
                  }
                >
                  <EllipsisIcon aria-hidden />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-56">
                  {(!tx.kind || tx.kind === "regular") &&
                    (tx.matched ? (
                      <DropdownMenuItem onClick={() => handleUnmatch(tx)}>
                        <UnlinkIcon aria-hidden /> Zuordnung lösen
                      </DropdownMenuItem>
                    ) : (
                      <DropdownMenuItem onClick={() => openMatchDialog(tx)}>
                        <Link2Icon aria-hidden /> Zuordnen …
                      </DropdownMenuItem>
                    ))}
                  {tx.kind === "private_deposit" ||
                  tx.kind === "private_withdrawal" ? (
                    <DropdownMenuItem onClick={() => handleKind(tx, "regular")}>
                      <UndoIcon aria-hidden /> Als normale Zahlung markieren
                    </DropdownMenuItem>
                  ) : (
                    !tx.matched &&
                    (tx.amountCents > 0 ? (
                      <DropdownMenuItem
                        onClick={() => handleKind(tx, "private_deposit")}
                      >
                        <WalletIcon aria-hidden /> Als Privateinlage markieren
                      </DropdownMenuItem>
                    ) : (
                      <DropdownMenuItem
                        onClick={() => handleKind(tx, "private_withdrawal")}
                      >
                        <HandCoinsIcon aria-hidden /> Als Privatentnahme
                        markieren
                      </DropdownMenuItem>
                    ))
                  )}
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => handleDelete(tx)}
                  >
                    <Trash2Icon aria-hidden /> Löschen
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            ),
          ])}
        />
      </ListView>

      {/* Dialog: Transaktion erfassen */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Buchung erfassen</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleCreate} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Buchungsart</Label>
              <Select
                value={newKind}
                onValueChange={(v) => v && chooseKind(v as BookingKind)}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(BOOKING_KIND_LABEL).map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </FieldScope>

            {isTransfer ? (
              <div className="grid grid-cols-2 gap-3">
                <FieldScope className="space-y-1.5">
                  <Label>Von Konto</Label>
                  <Select
                    value={transferFrom}
                    onValueChange={(v) => v && setTransferFrom(v)}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue placeholder="Konto wählen" />
                    </SelectTrigger>
                    <SelectContent>
                      {accounts.map((acc) => (
                        <SelectItem key={acc.id} value={acc.id}>
                          {acc.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </FieldScope>
                <FieldScope className="space-y-1.5">
                  <Label>Auf Konto</Label>
                  <Select
                    value={transferTo}
                    onValueChange={(v) => v && setTransferTo(v)}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue placeholder="Konto wählen" />
                    </SelectTrigger>
                    <SelectContent>
                      {accounts
                        .filter((acc) => acc.id !== transferFrom)
                        .map((acc) => (
                          <SelectItem key={acc.id} value={acc.id}>
                            {acc.name}
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                </FieldScope>
              </div>
            ) : (
              <FieldScope className="space-y-1.5">
                <Label>Zahlungskonto</Label>
                <Select
                  value={newAccountId}
                  onValueChange={(v) => v && setNewAccountId(v)}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {accounts.map((acc) => (
                      <SelectItem key={acc.id} value={acc.id}>
                        {acc.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </FieldScope>
            )}

            {!isTransfer && !isPrivate && (
              <FieldScope className="space-y-1.5">
                <Label>Empfänger / Auftraggeber</Label>
                <Input
                  required
                  value={newCounterparty}
                  onChange={(e) => setNewCounterparty(e.target.value)}
                  placeholder="z. B. Musterkunde GmbH"
                />
              </FieldScope>
            )}

            <div className="grid grid-cols-3 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="bank-booking-date">Buchungsdatum</Label>
                <DateInput
                  id="bank-booking-date"
                  value={newDate}
                  onValueChange={setNewDate}
                />
              </div>
              <FieldScope className="space-y-1.5">
                <Label>Betrag (EUR)</Label>
                <Input
                  required
                  className="text-right tabular-nums"
                  value={newAmount}
                  onChange={(e) => setNewAmount(e.target.value)}
                  placeholder="150,00"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Verwendungszweck</Label>
                <Input
                  value={newPurpose}
                  onChange={(e) => setNewPurpose(e.target.value)}
                  placeholder={isTransfer ? "Umbuchung" : "z. B. RE-1015"}
                />
              </FieldScope>
            </div>
            {(isTransfer || isPrivate) && (
              <p className="text-xs text-muted-foreground">
                {isTransfer
                  ? "Umbuchungen zwischen eigenen Konten sind weder Einnahme noch Ausgabe und brauchen keinen Beleg."
                  : newKind === "private_withdrawal"
                    ? "Geld, das du für private Zwecke aus dem Betrieb nimmst. Kein Aufwand, kein Beleg nötig."
                    : "Privates Geld, das du in den Betrieb einlegst. Keine Einnahme, kein Beleg nötig."}
              </p>
            )}

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setCreateOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Transaktion zuordnen */}
      <Dialog
        open={Boolean(matchingTx)}
        onOpenChange={(o) => !o && setMatchingTx(null)}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Zahlung zuordnen</DialogTitle>
          </DialogHeader>
          {matchingTx && (
            <div className="space-y-4">
              <div className="rounded-lg bg-muted/50 p-3 text-sm">
                <div className="font-semibold">{matchingTx.counterparty}</div>
                <div className="flex items-center justify-between text-xs text-muted-foreground">
                  <span>{formatDate(matchingTx.bookingDate)}</span>
                  <span className="font-semibold text-foreground tabular-nums">
                    {formatCents(matchingTx.amountCents)}
                  </span>
                </div>
              </div>

              <div className="inline-flex rounded-lg border bg-muted/40 p-0.5 text-xs">
                <button
                  type="button"
                  onClick={() => {
                    setMatchKind("invoice")
                    setMatchTargetId(invoices[0]?.id || "")
                  }}
                  className={`rounded-md px-3 py-1 font-medium ${
                    matchKind === "invoice"
                      ? "bg-background text-foreground shadow-xs"
                      : "text-muted-foreground"
                  }`}
                >
                  Rechnung
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setMatchKind("expense")
                    setMatchTargetId(expenses[0]?.id || "")
                  }}
                  className={`rounded-md px-3 py-1 font-medium ${
                    matchKind === "expense"
                      ? "bg-background text-foreground shadow-xs"
                      : "text-muted-foreground"
                  }`}
                >
                  Beleg / Ausgabe
                </button>
              </div>

              <FieldScope className="space-y-1.5">
                <Label>
                  {matchKind === "invoice"
                    ? "Rechnung auswählen"
                    : "Beleg auswählen"}
                </Label>
                <Select
                  value={matchTargetId}
                  onValueChange={(v) => v && setMatchTargetId(v)}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="Bitte auswählen…" />
                  </SelectTrigger>
                  <SelectContent>
                    {matchKind === "invoice"
                      ? invoices.map((inv) => (
                          <SelectItem key={inv.id} value={inv.id}>
                            {inv.number} · {inv.customer} (
                            {formatCents(inv.grossCents)})
                          </SelectItem>
                        ))
                      : expenses.map((exp) => (
                          <SelectItem key={exp.id} value={exp.id}>
                            {exp.title} · {exp.vendor || exp.category} (
                            {formatCents(exp.grossCents)})
                          </SelectItem>
                        ))}
                  </SelectContent>
                </Select>
              </FieldScope>

              <DialogFooter>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setMatchingTx(null)}
                >
                  Abbrechen
                </Button>
                <Button
                  type="button"
                  disabled={!matchTargetId || saving}
                  onClick={handleMatchSubmit}
                >
                  {saving ? "Ordne zu…" : "Zuordnen"}
                </Button>
              </DialogFooter>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
