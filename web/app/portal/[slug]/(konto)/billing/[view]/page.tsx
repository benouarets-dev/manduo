import { CreditCardIcon } from "lucide-react"
import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { PortalRecords } from "@/components/billing/portal-records"
import { PortalPaymentCard } from "@/components/billing/portal-payment-card"
import { PageHeader } from "@/components/page-header"
import { PortalCreditAccount } from "@/components/printing/portal-print"
import { PortalSubscriptions } from "@/components/billing/portal-subscriptions"
import {
  api,
  type CustomerStalwartOverview,
  type PortalPaymentMethod,
  type PortalCardMethods,
  type PrintCreditAccount,
  type Schemas,
} from "@/lib/api"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"

const titles = {
  subscriptions: "Abonnements",
  quotes: "Angebote",
  invoices: "Rechnungen",
  "payment-method": "Zahlungsmethode",
  credit: "Guthaben",
}

function billingView(view: string): keyof typeof titles {
  if (Object.hasOwn(titles, view)) return view as keyof typeof titles
  notFound()
}

export async function generateMetadata({
  params,
}: PageProps<"/portal/[slug]/billing/[view]">): Promise<Metadata> {
  return { title: titles[billingView((await params).view)] }
}

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/billing/[view]">) {
  const view = billingView((await params).view)
  const me = await getPortalMe()
  if (!me) return null

  if (
    (view === "invoices" || view === "payment-method") &&
    !canSeeInvoices(me)
  ) {
    notFound()
  }
  if (view === "credit") {
    const account = await api<PrintCreditAccount>("/v1/portal/print/credit")
    return (
      <PortalCreditAccount
        account={account}
        canBuy={me.contact.role === "admin"}
      />
    )
  }
  if (view === "quotes" || view === "invoices") {
    return (
      <PortalRecords
        me={me}
        params={await searchParams}
        kind={view === "quotes" ? "quote" : "invoice"}
      />
    )
  }
  if (view === "subscriptions") {
    const admin = me.contact.role === "admin"
    const [overview, marketplace, search] = await Promise.all([
      api<CustomerStalwartOverview>("/v1/portal/stalwart"),
      admin
        ? api<Schemas["PortalMailStorage"]>("/v1/portal/mail-marketplace")
        : undefined,
      searchParams,
    ])
    return (
      <PortalSubscriptions
        overview={overview}
        marketplace={marketplace}
        params={search}
        canViewInvoices={canSeeInvoices(me)}
        canCancel={admin}
        allowSEPA={me.customer.subscriptionSepaAllowed}
      />
    )
  }

  const [method, cards] = await Promise.all([
    api<PortalPaymentMethod>("/v1/portal/payment-method"),
    api<PortalCardMethods>("/v1/portal/payment-card"),
  ])
  const { card, setup } = await searchParams
  return (
    <>
      <PageHeader icon={CreditCardIcon} title={titles[view]} />
      <section className="space-y-2 rounded-xl border bg-card p-4">
        <h2 className="text-sm font-semibold">Hinterlegte Zahlungsmethode</h2>
        <p
          className={method.name ? "text-sm" : "text-sm text-muted-foreground"}
        >
          {method.name ??
            "Für dieses Konto ist keine Zahlungsmethode hinterlegt."}
        </p>
      </section>
      <PortalPaymentCard
        methods={cards}
        canManage={me.contact.role === "admin"}
        confirmation={typeof card === "string" ? card : undefined}
        confirmationId={typeof setup === "string" ? setup : undefined}
      />
      <section className="space-y-2 rounded-xl border bg-card p-4 text-sm">
        <h2 className="font-semibold">Zahlungsregeln</h2>
        <p>
          Einzelrechnungen: standardmäßig SEPA-Überweisung. Wenn verfügbar, ist
          auch Online-Zahlung möglich.
        </p>
        <p>
          {me.customer.subscriptionSepaAllowed
            ? "Abonnements: online oder per SEPA-Überweisung."
            : "Abonnements: ausschließlich online."}
        </p>
      </section>
    </>
  )
}
