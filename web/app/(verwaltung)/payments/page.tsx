import type { Metadata } from "next"
import { redirect } from "next/navigation"

import { BankTransactionsClient } from "@/components/billing/bank-transactions-client"
import {
  api,
  type BankTransaction,
  type Expense,
  type InvoicePage,
  type Me,
  type PaymentAccount,
} from "@/lib/api"
import { canBill, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Zahlungen" }

export default async function Page({ searchParams }: PageProps<"/payments">) {
  const query = await searchParams
  // Ältere Links filtern noch über ?unmatched=1.
  if (query.unmatched === "1" || query.unmatched === "true") {
    redirect("/payments?assignment=open")
  }

  const [me, accounts, transactions, invoices, expenses] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: PaymentAccount[] }>("/v1/payment-accounts"),
    api<{ items: BankTransaction[] }>("/v1/bank-transactions?limit=200"),
    optionalFeature(api<InvoicePage>("/v1/invoices?limit=100")),
    optionalFeature(api<{ items: Expense[] }>("/v1/expenses?limit=100")),
  ])

  return (
    <BankTransactionsClient
      accounts={accounts.items}
      transactions={transactions.items}
      invoices={invoices?.items ?? []}
      expenses={expenses?.items ?? []}
      canBill={canBill(me)}
    />
  )
}
