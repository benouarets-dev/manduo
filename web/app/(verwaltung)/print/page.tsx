import { PrinterIcon } from "lucide-react"
import type { Metadata } from "next"

import { PageHeader } from "@/components/page-header"
import Link from "next/link"

import {
  PostageRatesEditor,
  PrintCalculator,
  PrintPricingSettings,
} from "@/components/printing/print-admin"
import { TabLinks } from "@/components/ui/tabs"
import { PrintGateways } from "@/components/printing/print-gateways"
import { PrintJobs } from "@/components/printing/print-jobs"
import {
  api,
  type ArticlePage,
  type Me,
  type PrintGateway,
  type PrintJob,
  type PrintSettings,
} from "@/lib/api"
import { canManage, canTrack } from "@/lib/roles"
import { notFound } from "next/navigation"

export const metadata: Metadata = { title: "Druckservice" }

const tabs = [
  ["jobs", "Aufträge"],
  ["pricing", "Preise & Umschläge"],
  ["postage", "Porto"],
  ["calculator", "Preisrechner"],
  ["gateways", "Gateways"],
] as const

export default async function Page({ searchParams }: PageProps<"/print">) {
  const params = await searchParams
  const me = await api<Me>("/v1/me")
  if (!canTrack(me)) notFound()
  // Die Warteschlange sehen alle Mitarbeiter, Preise und Porto nur Admins.
  const manage = canManage(me)
  const visibleTabs = tabs.filter(([id]) => manage || id === "jobs")
  const tab = visibleTabs.some(([id]) => id === params.tab)
    ? (params.tab as string)
    : "jobs"
  const [settings, articles, jobs] = await Promise.all([
    manage ? api<PrintSettings>("/v1/print/settings") : Promise.resolve(null),
    manage ? api<ArticlePage>("/v1/articles?limit=200") : Promise.resolve(null),
    api<{ items: PrintJob[] }>("/v1/print/jobs"),
  ])
  const gateways =
    manage && tab === "gateways"
      ? await api<{ items: PrintGateway[] }>("/v1/print/gateways")
      : null
  const today = new Date().toISOString().slice(0, 10)
  const services = (settings?.postageRates ?? [])
    .filter((r) => r.kind === "service" && r.validFrom <= today)
    .filter((r, i, all) => all.findIndex((o) => o.code === r.code) === i)

  return (
    <>
      <PageHeader
        icon={PrinterIcon}
        title="Druckservice"
        info="Kunden geben im Portal Briefe auf und zahlen mit Guthaben vom Marktplatz. Manduo stellt aus Druck, Papier, Umschlag und Porto das Paket zusammen."
      />
      <p className="mt-4 text-sm text-muted-foreground">
        Guthabenpakete für den Marktplatz legst du unter{" "}
        <Link
          href="/packages?service=Druckservice"
          className="font-medium text-foreground underline underline-offset-4"
        >
          Pakete
        </Link>{" "}
        an.
      </p>
      <div className="mt-4 space-y-6">
        <TabLinks
          label="Druckservice"
          items={visibleTabs.map(([id, label]) => ({
            href: id === "jobs" ? "/print" : `/print?tab=${id}`,
            label,
            active: tab === id,
          }))}
        />
        {tab === "jobs" && (
          <PrintJobs
            jobs={jobs.items}
            filter={typeof params.status === "string" ? params.status : ""}
          />
        )}
        {tab === "pricing" && settings && articles && (
          <PrintPricingSettings
            key={JSON.stringify(settings)}
            settings={settings}
            articles={articles.items}
          />
        )}
        {tab === "postage" && settings && (
          <PostageRatesEditor
            key={JSON.stringify(settings.postageRates)}
            rates={settings.postageRates}
            isDefault={settings.defaultPostage}
          />
        )}
        {tab === "calculator" && <PrintCalculator services={services} />}
        {tab === "gateways" && gateways && (
          <PrintGateways
            gateways={gateways.items}
            apiOrigin={
              process.env.MANDUO_PUBLIC_API_URL ??
              process.env.MANDUO_API_URL ??
              ""
            }
          />
        )}
      </div>
    </>
  )
}
