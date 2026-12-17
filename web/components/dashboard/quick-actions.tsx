"use client"

import {
  ChevronDownIcon,
  LandmarkIcon,
  PercentIcon,
  PlusIcon,
  ReceiptIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"

import { ExpenseStudioDialog } from "@/components/billing/expense-studio-dialog"
import { Button, buttonVariants } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { CostCenter, FinanceDashboard } from "@/lib/api"

/** Schnellaktionen im Kopf der Übersicht: Hauptaktion plus die häufigsten Wege. */
export function QuickActions({
  canBill,
  managed,
  costCenters,
  paymentAccounts,
  vendorSuggestions,
  chartOfAccounts,
  defaultPriceInputMode,
}: {
  canBill: boolean
  managed: boolean
  costCenters: CostCenter[]
  paymentAccounts: FinanceDashboard["bankAccounts"]
  vendorSuggestions: string[]
  chartOfAccounts: "SKR03" | "SKR04"
  defaultPriceInputMode: "net" | "gross"
}) {
  const router = useRouter()
  const [studioOpen, setStudioOpen] = React.useState(false)
  const datev = managed
    ? "/invoices"
    : `/invoices/datev?chart=${chartOfAccounts}`
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="outline" aria-label="Weitere Aktionen" />}
        >
          Mehr
          <ChevronDownIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-56">
          <DropdownMenuItem render={<Link href="/payments?assignment=open" />}>
            <LandmarkIcon aria-hidden />
            Zahlungen zuordnen
          </DropdownMenuItem>
          <DropdownMenuItem render={<Link href={datev} />}>
            <PercentIcon aria-hidden />
            UStVA &amp; DATEV
          </DropdownMenuItem>
          {!canBill && (
            <DropdownMenuItem render={<Link href="/expenses" />}>
              <ReceiptIcon aria-hidden />
              Belege ansehen
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {canBill && (
        <Button variant="outline" onClick={() => setStudioOpen(true)}>
          <ReceiptIcon aria-hidden />
          Ausgabe erfassen
        </Button>
      )}
      <Link href="/invoices?new=1" className={buttonVariants()}>
        <PlusIcon aria-hidden />
        Rechnung schreiben
      </Link>
      {canBill && (
        <ExpenseStudioDialog
          open={studioOpen}
          onOpenChange={setStudioOpen}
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
