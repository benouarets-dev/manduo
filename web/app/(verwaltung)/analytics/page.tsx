import {
  ActivityIcon,
  BarChart3Icon,
  Code2Icon,
  CookieIcon,
  EyeIcon,
  FilterIcon,
  PlayCircleIcon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import {
  createAnalyticsFunnel,
  deleteAnalyticsFunnel,
  deleteAnalyticsSite,
  saveAnalyticsSite,
} from "@/components/analytics/actions"
import { ReplayPlayer } from "@/components/analytics/replay-player"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { CheckboxField, TextAreaField, TextField } from "@/components/field"
import { GuideSidebar } from "@/components/guide-sidebar"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type AnalyticsFunnel,
  type AnalyticsReplaySummary,
  type AnalyticsSite,
  type AnalyticsSummary,
  type Me,
} from "@/lib/api"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "Analytics" }

function MetricBreakdownCard({
  title,
  items,
  empty,
}: {
  title: string
  items: { label: string; count: number }[]
  empty: string
}) {
  const max = items.reduce((m, it) => Math.max(m, it.count), 1)
  return (
    <div className="rounded-xl border bg-card p-4">
      <h3 className="mb-3 text-sm font-semibold">{title}</h3>
      {items.length === 0 ? (
        <p className="text-xs text-muted-foreground">{empty}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map((item) => (
            <li key={item.label} className="flex flex-col gap-1">
              <div className="flex items-center justify-between gap-2 text-xs">
                <span className="truncate font-medium">{item.label}</span>
                <span className="font-mono text-muted-foreground tabular-nums">
                  {item.count}
                </span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                <div
                  className="h-full rounded-full bg-primary"
                  style={{
                    width: `${Math.max(4, Math.round((item.count / max) * 100))}%`,
                  }}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

export default async function Page({ searchParams }: PageProps<"/analytics">) {
  const query = await searchParams
  const [me, sitesRes] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: AnalyticsSite[] }>("/v1/analytics/sites"),
  ])
  const writable = canManage(me)
  const sites = sitesRes.items

  const rawSiteId = typeof query.site === "string" ? query.site : ""
  const activeSite = sites.find((s) => s.id === rawSiteId) ?? sites[0] ?? null
  const rawDays = typeof query.days === "string" ? Number(query.days) : 30
  const days = [7, 30, 90].includes(rawDays) ? rawDays : 30

  const tabs = ["overview", "funnels", "replays", "websites"]
  const tab = tabs.find((t) => t === query.tab) ?? "overview"

  const [summary, funnelsRes, replaysRes] = activeSite
    ? await Promise.all([
        api<AnalyticsSummary>(
          `/v1/analytics/sites/${encodeURIComponent(activeSite.id)}/summary?days=${days}`
        ),
        api<{ items: AnalyticsFunnel[] }>(
          `/v1/analytics/sites/${encodeURIComponent(activeSite.id)}/funnels?days=${days}`
        ),
        api<{ items: AnalyticsReplaySummary[] }>(
          `/v1/analytics/sites/${encodeURIComponent(activeSite.id)}/replays`
        ),
      ])
    : [null, { items: [] }, { items: [] }]

  const maxDailyViews =
    summary?.daily.reduce((m, d) => Math.max(m, d.pageviews), 1) ?? 1

  const siteUrl = (nextSite: string, nextDays: number, nextTab = tab) =>
    `/analytics?tab=${encodeURIComponent(nextTab)}&site=${encodeURIComponent(nextSite)}&days=${nextDays}`

  return (
    <>
      <PageHeader
        icon={BarChart3Icon}
        title="Web-Analytics"
        info="Datenschutzfreundliche Reichweitenmessung im Umami-Stil mit Conversion-Funnels und maskierten Session Replays ohne Drittanbieter."
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/cookies" />}
        >
          <CookieIcon aria-hidden className="size-4" />
          DSGVO &amp; Cookies
        </Button>
        {writable && (
          <CreateDialog
            trigger="Website anlegen"
            title="Neue Website für Analytics anlegen"
            action={saveAnalyticsSite.bind(null, null)}
            submit="Anlegen"
          >
            <div className="grid gap-4 md:grid-cols-2">
              <TextField
                name="name"
                label="Bezeichnung"
                placeholder="z. B. Firmenwebsite"
                maxLength={120}
                required
              />
              <TextField
                name="domain"
                label="Domain"
                placeholder="z. B. benouarets.digital"
                maxLength={160}
                required
              />
            </div>
            <div className="grid gap-3 pt-1">
              <CheckboxField
                name="cookielessDefault"
                label="Cookieless-Standardmodus (anonymer Tages-Hash ohne Cookie)"
                defaultChecked
              />
              <CheckboxField
                name="respectDnt"
                label="Do-Not-Track (DNT) des Browsers respektieren"
                defaultChecked
              />
              <CheckboxField
                name="bannerEnabled"
                label="DSGVO-Cookie-Banner über @manduo/sdk ausspielen"
                defaultChecked
              />
              <CheckboxField
                name="replayEnabled"
                label="Session Replays nach Einwilligung aufzeichnen"
              />
              <CheckboxField
                name="replayMaskInputs"
                label="Formular-Eingaben in Session Replays automatisch maskieren"
                defaultChecked
              />
            </div>
            <TextField
              name="replaySampleRate"
              label="Replay-Sample-Rate (%)"
              type="number"
              defaultValue="25"
            />
          </CreateDialog>
        )}
        {activeSite && (
          <GuideSidebar
            title="Analytics einbinden"
            description="Ein SDK-Aufruf richtet Tracking, Funnels, Cookie-Banner und maskierte Session Replays ein."
            code={`import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "${me.tenantSlug}",
})

const analytics = await manduo.initAnalytics("${activeSite.siteKey}")
analytics.trackEvent("cta_click", { location: "hero" })`}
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
                href={siteUrl(s.id, days)}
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
          <div className="flex items-center gap-1.5">
            {[7, 30, 90].map((d) => (
              <Link
                key={d}
                href={siteUrl(activeSite.id, d)}
                className={`rounded-md border px-2.5 py-1 text-xs font-medium tabular-nums transition-colors ${
                  days === d
                    ? "border-primary bg-primary/10 text-primary"
                    : "text-muted-foreground hover:bg-muted"
                }`}
              >
                {d} Tage
              </Link>
            ))}
          </div>
        </div>
      )}

      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="overview">
            <ActivityIcon aria-hidden className="size-4" />
            Übersicht
          </TabsTrigger>
          <TabsTrigger value="funnels">
            <FilterIcon aria-hidden className="size-4" />
            Funnels ({funnelsRes.items.length})
          </TabsTrigger>
          <TabsTrigger value="replays">
            <PlayCircleIcon aria-hidden className="size-4" />
            Session Replays ({replaysRes.items.length})
          </TabsTrigger>
          <TabsTrigger value="websites">
            <Code2Icon aria-hidden className="size-4" />
            Websites ({sites.length})
          </TabsTrigger>
        </TabsList>

        <TabsContent value="overview" className="w-full pt-4">
          {!activeSite || !summary ? (
            <div className="rounded-lg border border-dashed p-10 text-center text-sm text-muted-foreground">
              Lege zuerst oben rechts deine erste Website an, um Seitenaufrufe,
              Events, Conversion-Funnels und Session Replays auszuwerten.
            </div>
          ) : (
            <div className="flex flex-col gap-6">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="success" className="gap-1.5">
                    <span className="size-2 rounded-full bg-emerald-500" />
                    {summary.activeVisitors5m} aktiv (letzte 5 Min.)
                  </Badge>
                  {activeSite.cookielessDefault && (
                    <Badge variant="outline">Cookieless</Badge>
                  )}
                  {activeSite.respectDnt && (
                    <Badge variant="outline">DNT respektiert</Badge>
                  )}
                  {activeSite.replayEnabled && (
                    <Badge variant="secondary">
                      Replays ({activeSite.replaySampleRate} %)
                    </Badge>
                  )}
                </div>
                <span className="text-xs text-muted-foreground">
                  Zeitraum: letzte {summary.days} Tage · Keine Speicherung von
                  Roh-IPs
                </span>
              </div>

              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                <div className="rounded-xl border bg-card p-4">
                  <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                    <EyeIcon aria-hidden className="size-3.5" />
                    Seitenaufrufe
                  </div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums">
                    {summary.pageviews}
                  </div>
                </div>
                <div className="rounded-xl border bg-card p-4">
                  <div className="text-xs text-muted-foreground">Besucher</div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums">
                    {summary.visitors}
                  </div>
                </div>
                <div className="rounded-xl border bg-card p-4">
                  <div className="text-xs text-muted-foreground">
                    Absprungrate
                  </div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums">
                    {summary.bounceRatePercent} %
                  </div>
                </div>
                <div className="rounded-xl border bg-card p-4">
                  <div className="text-xs text-muted-foreground">
                    Ø Verweildauer
                  </div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums">
                    {summary.avgDurationSec} s
                  </div>
                </div>
                <div className="rounded-xl border bg-card p-4">
                  <div className="text-xs text-muted-foreground">
                    Custom Events
                  </div>
                  <div className="mt-1 text-2xl font-semibold tabular-nums">
                    {summary.customEvents}
                  </div>
                </div>
              </div>

              <div className="rounded-xl border bg-card p-5">
                <div className="mb-4 flex items-center justify-between">
                  <h3 className="text-sm font-semibold">
                    Tagesverlauf (Seitenaufrufe &amp; Besucher)
                  </h3>
                  <span className="text-xs text-muted-foreground">
                    {summary.daily.length} aktive Tage
                  </span>
                </div>
                {summary.daily.length === 0 ? (
                  <p className="py-6 text-center text-xs text-muted-foreground">
                    Im gewählten Zeitraum wurden noch keine Aufrufe erfasst.
                  </p>
                ) : (
                  <div className="flex h-40 items-end gap-1.5 overflow-x-auto pt-4">
                    {summary.daily.map((point) => {
                      const heightPct = Math.max(
                        6,
                        Math.round((point.pageviews / maxDailyViews) * 100)
                      )
                      return (
                        <div
                          key={point.date}
                          className="group flex min-w-[28px] flex-1 flex-col items-center gap-1.5"
                          title={`${point.date}: ${point.pageviews} Aufrufe, ${point.visitors} Besucher`}
                        >
                          <span className="font-mono text-[10px] text-muted-foreground tabular-nums">
                            {point.pageviews}
                          </span>
                          <div className="flex h-24 w-full items-end rounded-t bg-muted/40">
                            <div
                              className="w-full rounded-t bg-primary transition-all group-hover:bg-primary/80"
                              style={{ height: `${heightPct}%` }}
                            />
                          </div>
                          <span className="font-mono text-[10px] text-muted-foreground">
                            {point.date.slice(5)}
                          </span>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>

              <div className="grid gap-4 md:grid-cols-2">
                <MetricBreakdownCard
                  title="Top Seiten"
                  items={summary.topPages}
                  empty="Noch keine Seitenaufrufe."
                />
                <MetricBreakdownCard
                  title="Referrer / Quellen"
                  items={summary.topReferrers}
                  empty="Noch keine Referrer erfasst."
                />
                <MetricBreakdownCard
                  title="Custom Events"
                  items={summary.topEvents}
                  empty="Noch keine benutzerdefinierten Events."
                />
                <MetricBreakdownCard
                  title="UTM-Kampagnen"
                  items={summary.topCampaigns}
                  empty="Noch keine UTM-Kampagnen."
                />
              </div>

              <div className="grid gap-4 md:grid-cols-3">
                <MetricBreakdownCard
                  title="Geräte"
                  items={summary.devices}
                  empty="Keine Daten."
                />
                <MetricBreakdownCard
                  title="Browser"
                  items={summary.browsers}
                  empty="Keine Daten."
                />
                <MetricBreakdownCard
                  title="Betriebssysteme"
                  items={summary.operatingSystems}
                  empty="Keine Daten."
                />
              </div>
            </div>
          )}
        </TabsContent>

        <TabsContent value="funnels" className="w-full pt-4">
          {!activeSite ? (
            <p className="text-sm text-muted-foreground">
              Bitte zuerst eine Website anlegen.
            </p>
          ) : (
            <SettingsSection
              title={`Conversion-Funnels (${days} Tage)`}
              description="Misst den chronologischen Besucherfluss über Seitenaufrufe (path) und Custom Events (event) inklusive Drop-off je Schritt."
              action={
                writable ? (
                  <CreateDialog
                    compact
                    trigger="Funnel anlegen"
                    title="Neuer Conversion-Funnel"
                    action={createAnalyticsFunnel.bind(null, activeSite.id)}
                    submit="Funnel speichern"
                  >
                    <TextField
                      name="name"
                      label="Bezeichnung"
                      placeholder="z. B. Website → Anfrage"
                      required
                    />
                    <TextAreaField
                      name="stepsText"
                      label="Schritte (eine Zeile je Schritt: Label | path oder event | Wert)"
                      defaultValue={
                        "Startseite | path | /\nLeistungen | path | /leistungen\nAnfrage gesendet | event | form_submitted"
                      }
                    />
                  </CreateDialog>
                ) : undefined
              }
            >
              {funnelsRes.items.length === 0 ? (
                <div className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
                  Noch keine Conversion-Funnels angelegt. Erstelle oben rechts
                  deinen ersten Funnel (z. B. Startseite → Preise → Anfrage).
                </div>
              ) : (
                <div className="flex flex-col gap-4">
                  {funnelsRes.items.map((funnel) => (
                    <div
                      key={funnel.id}
                      className="rounded-xl border bg-card p-5"
                    >
                      <div className="mb-4 flex items-center justify-between gap-2">
                        <div>
                          <h3 className="text-sm font-semibold">
                            {funnel.name}
                          </h3>
                          <p className="text-xs text-muted-foreground">
                            {funnel.steps.length} Schritte · letzte{" "}
                            {funnel.days} Tage
                          </p>
                        </div>
                        {writable && (
                          <ActionForm
                            action={deleteAnalyticsFunnel.bind(
                              null,
                              activeSite.id,
                              funnel.id
                            )}
                            submit="Löschen"
                            variant="destructive"
                            size="sm"
                            confirm="Funnel wirklich löschen?"
                          />
                        )}
                      </div>
                      <ol className="flex flex-col gap-3">
                        {funnel.steps.map((step, idx) => (
                          <li
                            key={`${idx}-${step.matchValue}`}
                            className="flex flex-col gap-1.5"
                          >
                            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                              <div className="flex items-center gap-2">
                                <span className="flex size-5 items-center justify-center rounded-full bg-muted font-mono text-[11px] font-semibold">
                                  {idx + 1}
                                </span>
                                <span className="font-medium">
                                  {step.label}
                                </span>
                                <code className="rounded bg-muted/60 px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                                  {step.matchType}: {step.matchValue}
                                </code>
                              </div>
                              <div className="flex items-center gap-2 font-mono tabular-nums">
                                <span className="font-semibold">
                                  {step.visitors} Besucher
                                </span>
                                <Badge variant="secondary">
                                  {step.conversionFromStartPercent} % gesamt
                                </Badge>
                                {idx > 0 && step.dropOffPercent > 0 && (
                                  <Badge variant="outline">
                                    −{step.dropOffPercent} % Abbruch
                                  </Badge>
                                )}
                              </div>
                            </div>
                            <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted">
                              <div
                                className="h-full rounded-full bg-primary transition-all"
                                style={{
                                  width: `${Math.max(
                                    step.visitors > 0 ? 4 : 0,
                                    step.conversionFromStartPercent
                                  )}%`,
                                }}
                              />
                            </div>
                          </li>
                        ))}
                      </ol>
                    </div>
                  ))}
                </div>
              )}
            </SettingsSection>
          )}
        </TabsContent>

        <TabsContent value="replays" className="w-full pt-4">
          {!activeSite ? (
            <p className="text-sm text-muted-foreground">
              Bitte zuerst eine Website anlegen.
            </p>
          ) : (
            <ReplayPlayer siteId={activeSite.id} replays={replaysRes.items} />
          )}
        </TabsContent>

        <TabsContent value="websites" className="w-full pt-4">
          <div className="flex flex-col gap-6">
            <SettingsSection
              title="Konfigurierte Websites"
              description="Jede Website erhält einen eigenen Site-Key für das @manduo/sdk. Cookie-Banner und Consents verwaltest du unter Website → DSGVO & Cookies."
            >
              <DataTable
                columns={[
                  "Website",
                  "Site-Key",
                  "Datenschutz & Modi",
                  "Banner",
                  "",
                ]}
                empty="Noch keine Websites angelegt."
                rows={sites.map((s) => [
                  <div key="n" className="flex flex-col">
                    <span className="font-medium">{s.name}</span>
                    <span className="text-xs text-muted-foreground">
                      {s.domain}
                    </span>
                  </div>,
                  <code key="k" className="font-mono text-xs">
                    {s.siteKey}
                  </code>,
                  <div key="m" className="flex flex-wrap gap-1">
                    {s.cookielessDefault && (
                      <Badge variant="outline">Cookieless</Badge>
                    )}
                    {s.respectDnt && <Badge variant="outline">DNT</Badge>}
                    {s.replayEnabled && (
                      <Badge variant="secondary">
                        Replay {s.replaySampleRate}%
                      </Badge>
                    )}
                  </div>,
                  <Link
                    key="b"
                    href={`/cookies?site=${encodeURIComponent(s.id)}`}
                    className="text-xs underline-offset-4 hover:underline"
                  >
                    {s.bannerEnabled ? `Aktiv (v${s.bannerVersion})` : "Aus"}
                  </Link>,
                  writable ? (
                    <ActionForm
                      key="del"
                      action={deleteAnalyticsSite.bind(null, s.id)}
                      submit="Löschen"
                      variant="destructive"
                      size="sm"
                      confirm="Website inklusive aller Analytics-Events, Consents und Replays wirklich löschen?"
                    />
                  ) : null,
                ])}
              />
            </SettingsSection>
          </div>
        </TabsContent>
      </UrlTabs>
    </>
  )
}
