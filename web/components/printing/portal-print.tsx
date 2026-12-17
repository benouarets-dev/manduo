"use client"

import { CalculatorIcon, CoinsIcon, PrinterIcon, StoreIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { DataTable } from "@/components/data-table"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { OptionSelect } from "@/components/ui/option-select"
import { Switch } from "@/components/ui/switch"
import type { PrintCreditAccount, PrintJob, PrintQuote } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

import { quotePortalPrint } from "./portal-actions"
import { NewPrintJob, PortalJobs } from "./portal-jobs"

const ledgerKinds: Record<string, string> = {
  purchase: "Aufladung",
  job: "Druckauftrag",
  refund: "Erstattung",
  adjustment: "Korrektur",
}

const orderStatus: Record<
  string,
  { label: string; variant: "outline" | "success" | "warning" }
> = {
  payment: { label: "Wartet auf Zahlung", variant: "warning" },
  credited: { label: "Gutgeschrieben", variant: "success" },
  cancelled: { label: "Storniert", variant: "outline" },
}

const services: [string, string][] = [
  ["", "Normaler Brief"],
  ["einschreiben_einwurf", "Einschreiben Einwurf"],
  ["einschreiben", "Einschreiben"],
  ["einschreiben_rueckschein", "Einschreiben Rückschein"],
]

/** Druckguthaben unter Abrechnung: Kontostand, Kontoauszug und Aufladungen. */
export function PortalCreditAccount({
  account,
  canBuy,
}: {
  account: PrintCreditAccount
  canBuy: boolean
}) {
  const pending = account.orders.filter((o) => o.status === "payment")
  return (
    <div className="space-y-8">
      <PageHeader
        icon={CoinsIcon}
        title="Guthaben"
        info="Druckguthaben für den Druckservice. Aufladen kannst du es auf dem Marktplatz; gutgeschrieben wird nach Zahlungseingang."
      >
        {canBuy && (
          <Button
            nativeButton={false}
            render={<Link href="/marketplace?kind=print_credit" />}
          >
            <StoreIcon aria-hidden /> Guthaben aufladen
          </Button>
        )}
      </PageHeader>

      <div className="rounded-xl border bg-card p-5 sm:max-w-sm">
        <p className="text-sm text-muted-foreground">
          Verfügbares Druckguthaben
        </p>
        <p className="mt-2 text-3xl font-semibold tabular-nums">
          {formatCents(account.balanceCents)}
        </p>
        {pending.length > 0 && (
          <p className="mt-2 text-xs text-muted-foreground">
            {formatCents(pending.reduce((sum, o) => sum + o.creditCents, 0))}{" "}
            werden nach Zahlungseingang gutgeschrieben.
          </p>
        )}
      </div>

      <section className="space-y-3">
        <h2 className="text-base font-semibold">Kontoauszug</h2>
        <DataTable
          columns={["Datum", "Art", "Buchung", "Betrag", "Stand"]}
          numericColumns={[3, 4]}
          empty="Noch keine Buchungen."
          rows={account.ledger.map((e) => [
            formatDateTime(e.createdAt),
            ledgerKinds[e.kind] ?? e.kind,
            [e.reference, e.note].filter(Boolean).join(" · "),
            <span
              key="a"
              className={
                e.amountCents > 0
                  ? "text-foreground dark:text-muted-foreground"
                  : undefined
              }
            >
              {e.amountCents > 0 ? "+" : ""}
              {formatCents(e.amountCents)}
            </span>,
            formatCents(e.balanceAfterCents),
          ])}
        />
      </section>

      {account.orders.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-base font-semibold">Aufladungen</h2>
          <DataTable
            columns={["Datum", "Paket", "Rechnung", "Guthaben", "Status"]}
            numericColumns={[3]}
            empty="Noch keine Aufladungen."
            rows={account.orders.map((o) => [
              formatDate(o.createdAt.slice(0, 10)),
              o.name,
              o.invoiceNumber || "–",
              formatCents(o.creditCents),
              <Badge key="s" variant={orderStatus[o.status]?.variant}>
                {orderStatus[o.status]?.label ?? o.status}
              </Badge>,
            ])}
          />
        </section>
      )}
    </div>
  )
}

/** Druckservice im Kundenportal: Preisrechner und (bald) Druckaufträge. */
export function PortalPrint({
  balanceCents,
  jobs,
  canOrder,
}: {
  balanceCents: number
  jobs: PrintJob[]
  canOrder: boolean
}) {
  return (
    <div className="space-y-8">
      <PageHeader
        icon={PrinterIcon}
        title="Druckservice"
        info="Wir drucken, kuvertieren und versenden deine Briefe. Bezahlt wird mit Druckguthaben."
      >
        {canOrder && <NewPrintJob balanceCents={balanceCents} />}
      </PageHeader>
      <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <div className="rounded-xl border bg-card p-5">
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <CoinsIcon className="size-4" aria-hidden /> Druckguthaben
          </p>
          <p className="mt-2 text-3xl font-semibold tabular-nums">
            {formatCents(balanceCents)}
          </p>
          <Link
            href="/billing/credit"
            className="mt-1.5 inline-flex min-h-6 items-center text-sm underline underline-offset-4"
          >
            Kontoauszug unter Abrechnung
          </Link>
        </div>
        <PortalCalculator balance={balanceCents} />
      </div>
      <section className="space-y-3">
        <h2 className="text-base font-semibold">Meine Briefe</h2>
        <p className="text-sm text-muted-foreground">
          Stornieren kannst du, solange ein Brief noch nicht gedruckt wird; der
          Betrag wird dann deinem Guthaben gutgeschrieben.
        </p>
        <PortalJobs jobs={jobs} canCancel={canOrder} />
      </section>
    </div>
  )
}

function PortalCalculator({ balance }: { balance: number }) {
  const [pages, setPages] = React.useState(1)
  const [duplex, setDuplex] = React.useState(false)
  const [color, setColor] = React.useState(false)
  const [service, setService] = React.useState("")
  const [quote, setQuote] = React.useState<PrintQuote | null>(null)
  const [error, setError] = React.useState("")

  async function calculate() {
    const res = await quotePortalPrint({ pages, duplex, color, service })
    if (res.ok) {
      setQuote(res.data)
      setError("")
    } else {
      setQuote(null)
      setError(res.error)
    }
  }

  return (
    <div className="rounded-xl border bg-card p-5">
      <p className="flex items-center gap-2 text-sm font-medium">
        <CalculatorIcon className="size-4" aria-hidden /> Was kostet mein Brief?
      </p>
      <div className="mt-4 grid gap-4 sm:grid-cols-[100px_1fr_auto_auto] sm:items-end">
        <div className="space-y-1.5">
          <Label htmlFor="portal-pages">Seiten</Label>
          <Input
            id="portal-pages"
            type="number"
            min={1}
            max={2000}
            value={pages}
            onChange={(e) => setPages(Number(e.target.value))}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="portal-service">Versand</Label>
          <OptionSelect
            id="portal-service"
            className="w-full"
            value={service}
            onValueChange={setService}
          >
            {services.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </OptionSelect>
        </div>
        <div className="flex items-center gap-2 pb-2">
          <Switch
            id="portal-duplex"
            checked={duplex}
            onCheckedChange={setDuplex}
          />
          <Label htmlFor="portal-duplex">Beidseitig</Label>
        </div>
        <div className="flex items-center gap-2 pb-2">
          <Switch
            id="portal-color"
            checked={color}
            onCheckedChange={setColor}
          />
          <Label htmlFor="portal-color">Farbe</Label>
        </div>
      </div>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 text-sm">
          {error && <p className="text-destructive">{error}</p>}
          {quote && (
            <>
              <p className="font-semibold">
                {quote.invoiceName} · {formatCents(quote.totalCents)}
              </p>
              <p className="text-muted-foreground">{quote.invoiceText}</p>
              {quote.totalCents > balance && (
                <p className="text-foreground dark:text-muted-foreground">
                  Dein Guthaben reicht dafür noch nicht.
                </p>
              )}
            </>
          )}
        </div>
        <Button variant="outline" onClick={calculate}>
          Preis berechnen
        </Button>
      </div>
    </div>
  )
}
