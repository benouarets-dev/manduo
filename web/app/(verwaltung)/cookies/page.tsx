import {
  BarChart3Icon,
  CookieIcon,
  DownloadIcon,
  ShieldCheckIcon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { CookieBannerEditor } from "@/components/analytics/cookie-banner-editor"
import { DataTable } from "@/components/data-table"
import { GuideSidebar } from "@/components/guide-sidebar"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type AnalyticsConsentRecord,
  type AnalyticsSite,
  type AnalyticsSummary,
  type Me,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "DSGVO & Cookies" }

const decisionMeta: Record<
  AnalyticsConsentRecord["decision"],
  { label: string; variant: "success" | "secondary" | "warning" }
> = {
  accept_all: { label: "Alle akzeptiert", variant: "success" },
  reject_all: { label: "Nur notwendige", variant: "secondary" },
  custom: { label: "Individuell", variant: "warning" },
}

export default async function Page({ searchParams }: PageProps<"/cookies">) {
  const query = await searchParams
  const [me, sitesRes] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: AnalyticsSite[] }>("/v1/analytics/sites"),
  ])
  const writable = canManage(me)
  const sites = sitesRes.items

  const rawSiteId = typeof query.site === "string" ? query.site : ""
  const activeSite = sites.find((s) => s.id === rawSiteId) ?? sites[0] ?? null
  const tabs = ["banner", "log"]
  const tab = tabs.find((t) => t === query.tab) ?? "banner"

  const [summary, consentsRes] = activeSite
    ? await Promise.all([
        api<AnalyticsSummary>(
          `/v1/analytics/sites/${encodeURIComponent(activeSite.id)}/summary?days=30`
        ),
        api<{ items: AnalyticsConsentRecord[] }>(
          `/v1/analytics/sites/${encodeURIComponent(activeSite.id)}/consents`
        ),
      ])
    : [null, { items: [] }]

  const consentPct = (part: number, total: number) =>
    total > 0 ? `${Math.round((part / total) * 100)} %` : "–"

  return (
    <>
      <PageHeader
        icon={CookieIcon}
        title="DSGVO &amp; Cookie-Banner"
        info="Konfiguriere dein Website-Cookie-Banner mit Live-Vorschau und dokumentiere alle Einwilligungen revisionssicher nach Art. 7 Abs. 1 DSGVO."
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/analytics" />}
        >
          <BarChart3Icon aria-hidden className="size-4" />
          Zu Analytics
        </Button>
        {activeSite && (
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <a
                href={`/analytics/consents/${encodeURIComponent(activeSite.id)}/csv`}
              />
            }
          >
            <DownloadIcon aria-hidden className="size-4" />
            Consents als CSV
          </Button>
        )}
        {activeSite && (
          <GuideSidebar
            title="Cookie-Banner einbinden"
            description="Das SDK lädt das Banner und meldet die Einwilligungen an Manduo. Der Footer-Link öffnet die Cookie-Einstellungen."
            defaultOpen={query.tab === "embed"}
            code={`import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "${me.tenantSlug}",
})

const consent = await manduo.initAnalytics("${activeSite.siteKey}")

// Widerruf / Änderung jederzeit über deinen Footer-Link ermöglichen (Art. 7 Abs. 3 DSGVO):
document.querySelector("#cookie-einstellungen")?.addEventListener("click", (e) => {
  e.preventDefault()
  consent.showBanner()
})`}
          />
        )}
      </PageHeader>

      {activeSite && (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card px-4 py-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-medium text-muted-foreground">
              Website:
            </span>
            {sites.map((s) => (
              <Link
                key={s.id}
                href={`/cookies?tab=${encodeURIComponent(tab)}&site=${encodeURIComponent(s.id)}`}
                className={`rounded-md border px-2.5 py-1 text-xs font-medium transition-colors ${
                  s.id === activeSite.id
                    ? "border-primary bg-primary text-primary-foreground"
                    : "hover:bg-muted"
                }`}
              >
                {s.name} ({s.domain})
              </Link>
            ))}
          </div>
          <span className="font-mono text-xs text-muted-foreground">
            Banner-Version: v{activeSite.bannerVersion}
          </span>
        </div>
      )}

      {!activeSite || !summary ? (
        <div className="rounded-lg border border-dashed p-10 text-center text-sm text-muted-foreground">
          Noch keine Website konfiguriert. Lege unter{" "}
          <Link href="/analytics" className="font-medium underline">
            Website → Analytics
          </Link>{" "}
          zuerst deine Website an.
        </div>
      ) : (
        <>
          <div className="mb-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-xl border bg-card p-4">
              <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <ShieldCheckIcon aria-hidden className="size-3.5" />
                Einwilligungen (30 Tage)
              </div>
              <div className="mt-1 text-2xl font-semibold tabular-nums">
                {summary.consents.total}
              </div>
            </div>
            <div className="rounded-xl border bg-card p-4">
              <div className="text-xs text-muted-foreground">
                Analytics Opt-In
              </div>
              <div className="mt-1 text-2xl font-semibold tabular-nums">
                {consentPct(
                  summary.consents.analyticsOptIn,
                  summary.consents.total
                )}
              </div>
            </div>
            <div className="rounded-xl border bg-card p-4">
              <div className="text-xs text-muted-foreground">
                Session-Replay Opt-In
              </div>
              <div className="mt-1 text-2xl font-semibold tabular-nums">
                {consentPct(
                  summary.consents.replayOptIn,
                  summary.consents.total
                )}
              </div>
            </div>
            <div className="rounded-xl border bg-card p-4">
              <div className="text-xs text-muted-foreground">
                Marketing Opt-In
              </div>
              <div className="mt-1 text-2xl font-semibold tabular-nums">
                {consentPct(
                  summary.consents.marketingOptIn,
                  summary.consents.total
                )}
              </div>
            </div>
          </div>

          <UrlTabs defaultValue={tab}>
            <TabsList>
              <TabsTrigger value="banner">
                <CookieIcon aria-hidden className="size-4" />
                Cookie-Banner &amp; Vorschau
              </TabsTrigger>
              <TabsTrigger value="log">
                <ShieldCheckIcon aria-hidden className="size-4" />
                Consent-Protokoll ({consentsRes.items.length})
              </TabsTrigger>
            </TabsList>

            <TabsContent value="banner" className="w-full pt-4">
              <SettingsSection
                title={`Cookie-Banner konfigurieren (${activeSite.domain})`}
                description="Jede Speicherung erhöht automatisch die Banner-Version (Nachweispflicht) und aktualisiert den ETag im SDK-Cache."
              >
                <CookieBannerEditor site={activeSite} writable={writable} />
              </SettingsSection>
            </TabsContent>

            <TabsContent value="log" className="w-full pt-4">
              <SettingsSection
                title="Revisionssicheres DSGVO-Consent-Protokoll"
                description="Jede Besucher-Entscheidung wird mit eindeutiger Consent-ID, Banner-Version, gewählten Kategorien und Quell-URL in Manduo protokolliert."
                action={
                  <Button
                    variant="outline"
                    size="sm"
                    nativeButton={false}
                    render={
                      <a
                        href={`/analytics/consents/${encodeURIComponent(activeSite.id)}/csv`}
                      />
                    }
                  >
                    <DownloadIcon aria-hidden className="size-4" />
                    Als CSV exportieren
                  </Button>
                }
              >
                <DataTable
                  columns={[
                    "Zeitpunkt",
                    "Consent-ID",
                    "Entscheidung",
                    "Kategorien",
                    "Version",
                    "Quell-URL",
                  ]}
                  empty="Noch keine Einwilligungen protokolliert."
                  rows={consentsRes.items.map((c) => {
                    const meta = decisionMeta[c.decision] ?? {
                      label: c.decision,
                      variant: "secondary" as const,
                    }
                    return [
                      formatDateTime(c.createdAt),
                      <code key="id" className="font-mono text-xs">
                        {c.consentId}
                      </code>,
                      <Badge key="dec" variant={meta.variant}>
                        {meta.label}
                      </Badge>,
                      <div key="cat" className="flex flex-wrap gap-1">
                        <Badge variant="outline">Notwendig</Badge>
                        {c.analytics && (
                          <Badge variant="secondary">Analytics</Badge>
                        )}
                        {c.replay && <Badge variant="secondary">Replay</Badge>}
                        {c.marketing && (
                          <Badge variant="secondary">Marketing</Badge>
                        )}
                      </div>,
                      `v${c.bannerVersion}`,
                      <span
                        key="url"
                        className="block max-w-[240px] truncate font-mono text-xs text-muted-foreground"
                      >
                        {c.sourceUrl || "–"}
                      </span>,
                    ]
                  })}
                />
              </SettingsSection>
            </TabsContent>
          </UrlTabs>
        </>
      )}
    </>
  )
}
