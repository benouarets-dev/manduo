import {
  ArrowRightLeftIcon,
  CalendarDaysIcon,
  CreditCardIcon,
  FilesIcon,
  LandmarkIcon,
  MailIcon,
  PlugIcon,
  RefreshCwIcon,
  SendIcon,
} from "lucide-react"
import type { Metadata } from "next"

import {
  disconnect,
  migrateSevdeskToManduo,
  syncNow,
  type SevdeskCutoverStatus,
} from "./actions"
import { ConnectDialog } from "./connect-dialog"
import { SyncRunsDialog } from "./sync-runs-dialog"
import { PluginCatalog } from "@/components/crm/plugin-catalog"
import { ActionForm } from "@/components/action-form"
import { AutoRefresh } from "@/components/auto-refresh"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { DateField, TextField } from "@/components/field"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import type { PaymentProviderList } from "@/components/settings/actions"
import {
  DocuSealActions,
  DocuSealSection,
} from "@/components/settings/docuseal-section"
import {
  OutlookPersonalItem,
  OutlookSharedItem,
} from "@/components/settings/outlook-section"
import {
  OutlookMailPersonalItem,
  OutlookMailSharedItem,
} from "@/components/settings/outlook-mail-section"
import {
  PaymentProviderActions,
  PaymentProviderPanel,
} from "@/components/settings/payment-provider-panel"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import { StalwartIntegrationSection } from "@/components/stalwart/stalwart-integration-section"
import {
  api,
  type CustomerPage,
  type DocuSealConfig,
  type Impact,
  type Integration,
  type Schemas,
  type OutlookMailOverview,
  type OutlookOverview,
  type StalwartConfig,
  type SyncRunPage,
} from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { pageQuery } from "@/lib/paging"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Integrationen" }

function CalendarIntegrations({
  outlook,
  query,
}: {
  outlook: OutlookOverview
  query: Record<string, string | string[] | undefined>
}) {
  const failure =
    typeof query.outlook_error === "string" ? query.outlook_error : ""
  return (
    <div className="flex flex-col gap-4">
      {failure ? (
        <Alert variant="destructive">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : (
        (query.outlook === "shared" || query.outlook === "personal") && (
          <Alert>
            <AlertDescription>
              {query.outlook === "shared"
                ? "Outlook – Gruppenkalender ist verbunden. Wähle jetzt die Gruppenkalender aus."
                : "Dein Outlook-Kalender ist verbunden."}
            </AlertDescription>
          </Alert>
        )
      )}
      <Accordion defaultValue={[]} multiple={false}>
        <OutlookSharedItem overview={outlook} />
        <OutlookPersonalItem overview={outlook} />
      </Accordion>
    </div>
  )
}

function MailIntegrations({
  mail,
  query,
}: {
  mail: OutlookMailOverview
  query: Record<string, string | string[] | undefined>
}) {
  const connected =
    query.outlook === "mail_shared" || query.outlook === "mail_personal"
  return (
    <div className="flex flex-col gap-4">
      {connected && (
        <Alert>
          <AlertDescription>
            {query.outlook === "mail_shared"
              ? "Outlook – Shared Mailboxes ist verbunden. Weise jetzt den Bereichen ihre Postfächer zu."
              : "Dein Outlook-Postfach ist verbunden."}
          </AlertDescription>
        </Alert>
      )}
      <Accordion
        defaultValue={
          connected
            ? [`outlook-${String(query.outlook).replace("_", "-")}`]
            : []
        }
        multiple={false}
      >
        {(mail.canManage || mail.shared) && (
          <OutlookMailSharedItem overview={mail} />
        )}
        <OutlookMailPersonalItem overview={mail} />
      </Accordion>
    </div>
  )
}

const emailTab = (
  <TabsTrigger value="email">
    <SendIcon className="size-4" />
    E-Mail
  </TabsTrigger>
)

const calendarTab = (
  <TabsTrigger value="calendar">
    <CalendarDaysIcon className="size-4" />
    Kalender
  </TabsTrigger>
)

const labels: [keyof SyncRunPage["items"][number]["stats"], string][] = [
  ["customers", "Kunden neu"],
  ["pushed", "Nach sevDesk übertragen"],
  ["decisions", "Entscheidungen übertragen"],
  ["drafts", "Rechnungsentwürfe"],
  ["refreshed", "Stammdaten geändert"],
  ["archived", "Archiviert"],
  ["numbers", "Kundennummern"],
  ["contacts", "Kontakte neu"],
  ["quotes", "Angebote"],
  ["articles", "Artikel geändert"],
  ["articlesSkipped", "Artikel übersprungen"],
  ["new", "Rechnungen neu"],
  ["updated", "Rechnungen geändert"],
  ["removed", "Rechnungen entfernt"],
  ["documents", "PDF-Dateien"],
  ["skipped", "Übersprungen"],
]

export default async function Page({
  searchParams,
}: PageProps<"/integrations">) {
  const query = await searchParams
  const [outlook, mail] = await Promise.all([
    api<OutlookOverview>("/v1/integrations/outlook"),
    api<OutlookMailOverview>("/v1/integrations/outlook/mail"),
  ])
  // Ohne Verwaltungsrechte nur den eigenen Kalender verbinden; die übrigen Integrationen sind Admins vorbehalten.
  if (!outlook.canManage) {
    return (
      <>
        <PageHeader
          icon={PlugIcon}
          title="Integrationen"
          info="Verbinde deinen persönlichen Outlook-Kalender für die Terminbuchung und dein Postfach für den E-Mail-Versand."
        />
        <UrlTabs defaultValue={query.tab === "email" ? "email" : "calendar"}>
          <TabsList>
            {calendarTab}
            {emailTab}
          </TabsList>
          <TabsContent value="calendar" className="w-full pt-4">
            <CalendarIntegrations outlook={outlook} query={query} />
          </TabsContent>
          <TabsContent value="email" className="w-full pt-4">
            <MailIntegrations mail={mail} query={query} />
          </TabsContent>
        </UrlTabs>
      </>
    )
  }
  const [
    sevdesk,
    impact,
    runs,
    cutover,
    paymentProviders,
    docuseal,
    customers,
    stalwartConfig,
    catalog,
  ] = await Promise.all([
    api<Integration>("/v1/integrations/sevdesk"),
    api<Impact>("/v1/integrations/sevdesk/impact"),
    api<SyncRunPage>(
      `/v1/integrations/sevdesk/runs?${pageQuery(query, "runs")}`
    ),
    optionalFeature(
      api<SevdeskCutoverStatus>("/v1/integrations/sevdesk/cutover")
    ),
    optionalFeature(api<PaymentProviderList>("/v1/payment-providers")),
    optionalFeature(api<DocuSealConfig>("/v1/integrations/docuseal")),
    optionalFeature(api<CustomerPage>("/v1/customers?limit=100")),
    optionalFeature(api<StalwartConfig>("/v1/integrations/stalwart")),
    api<Schemas["CRMCatalog"]>("/v1/crm"),
  ])

  // Je Anfrage auf dem Server gerendert.
  // eslint-disable-next-line react-hooks/purity
  const now = Date.now()
  const queued =
    sevdesk.connected &&
    sevdesk.nextRunAt !== null &&
    Date.parse(sevdesk.nextRunAt) <= now
  const pending = sevdesk.running || queued
  const watchingSetup = sevdesk.wipePending && sevdesk.nextRunAt !== null

  const sevdeskBadge = sevdesk.disabled ? (
    <Badge variant="secondary">Deaktiviert</Badge>
  ) : !sevdesk.connected ? (
    <Badge variant="outline">Nicht verbunden</Badge>
  ) : sevdesk.running ? (
    <Badge variant="default">Sync läuft</Badge>
  ) : queued ? (
    <Badge variant="default">Sync eingeplant</Badge>
  ) : sevdesk.error ? (
    <Badge variant="destructive">Fehler</Badge>
  ) : (
    <Badge variant="success">Verbunden</Badge>
  )

  const providers = paymentProviders?.items ?? []
  const stripeConfig = providers.find((p) => p.provider === "stripe")
  const mollieConfig = providers.find((p) => p.provider === "mollie")

  const plugins = catalog.plugins ?? []
  const active = (key: string) =>
    plugins.some((plugin) => plugin.key === key && plugin.installed)
  const tabs = [
    { key: "accounting", plugin: "sevdesk" },
    { key: "payments", plugin: "payments" },
    { key: "documents", plugin: "docuseal" },
    { key: "calendar", plugin: "outlook" },
    { key: "email", plugin: "outlook" },
    { key: "mail", plugin: "stalwart" },
  ]
  const tab =
    tabs.find(({ key, plugin }) => key === query.tab && active(plugin))?.key ??
    "plugins"
  const today = new Date().toISOString().slice(0, 10)
  const tenantId =
    docuseal?.webhookPath.split("/").filter(Boolean).pop() ?? "{tenantId}"
  const customerOptions = (customers?.items ?? []).map((c) => ({
    id: c.id,
    name: c.displayName || c.name || "Kunde ohne Namen",
  }))

  const blockerCount = cutover
    ? cutover.blockers.pendingInvoiceDrafts +
      cutover.blockers.openInstallmentDrafts +
      cutover.blockers.pendingSevdeskCommands +
      cutover.blockers.pendingExternalDecisions +
      cutover.blockers.unsyncedOnlinePayments
    : 0

  return (
    <>
      {(pending || watchingSetup) && <AutoRefresh seconds={pending ? 3 : 15} />}
      <PageHeader
        icon={PlugIcon}
        title="Integrationen"
        info="Externe Systeme nach Kategorie verwalten oder bestehende Inhalte nach Manduo migrieren."
      />
      <UrlTabs key={tab} defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="plugins">
            <PlugIcon className="size-4" /> Plugins
          </TabsTrigger>
          {active("sevdesk") && (
            <TabsTrigger value="accounting">
              <LandmarkIcon className="size-4" />
              Buchhaltung
            </TabsTrigger>
          )}
          {active("payments") && (
            <TabsTrigger value="payments">
              <CreditCardIcon className="size-4" />
              Online-Zahlungen
            </TabsTrigger>
          )}
          {active("docuseal") && (
            <TabsTrigger value="documents">
              <FilesIcon className="size-4" />
              Dokumentenverwaltung
            </TabsTrigger>
          )}
          {active("outlook") && (
            <>
              {calendarTab}
              {emailTab}
            </>
          )}
          {active("stalwart") && (
            <TabsTrigger value="mail">
              <MailIcon className="size-4" />
              Managed Services
            </TabsTrigger>
          )}
        </TabsList>
        <TabsContent value="plugins" className="w-full pt-4">
          <PluginCatalog plugins={plugins} />
        </TabsContent>

        <TabsContent value="accounting" className="w-full pt-4">
          <Accordion defaultValue={[]} multiple={false}>
            <AccordionItem value="sevdesk">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
                <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
                  <span>sevDesk</span>
                  {sevdeskBadge}
                </AccordionTrigger>
                <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
                  {sevdesk.connected && !sevdesk.disabled && (
                    <ActionForm
                      action={syncNow}
                      submit={
                        <>
                          <RefreshCwIcon /> Jetzt synchronisieren
                        </>
                      }
                      variant="outline"
                      size="sm"
                    />
                  )}
                  <SyncRunsDialog total={runs.total}>
                    <ListView>
                      <ListToolbar list="runs" />
                      <DataTable
                        columns={["Beginn", "Ergebnis", "Änderungen"]}
                        empty="Noch kein Sync."
                        rows={runs.items.map((run) => [
                          formatDateTime(run.startedAt),
                          <Badge
                            key="r"
                            variant={run.error ? "destructive" : "success"}
                          >
                            {run.error ? "Fehler" : "Erfolgreich"}
                          </Badge>,
                          run.error ??
                            (labels
                              .filter(([key]) => (run.stats[key] ?? 0) > 0)
                              .map(
                                ([key, label]) => `${label}: ${run.stats[key]}`
                              )
                              .join(" · ") ||
                              "Keine Änderungen"),
                        ])}
                      />
                      <Pager total={runs.total} />
                    </ListView>
                  </SyncRunsDialog>
                  {!sevdesk.disabled && (
                    <>
                      <CreateDialog
                        compact
                        trigger="Migrieren"
                        title="Inhalte aus sevDesk nach Manduo migrieren"
                        description={
                          sevdesk.connected
                            ? "Übernimmt die Führung vollständig zurück nach Manduo. Alle synchronisierten Kunden, Artikel, Angebote, Rechnungen und PDFs bleiben erhalten; ab dem Stichtag erzeugt Manduo eigene Rechnungen mit neuem Nummernkreis."
                            : "Importiert bestehende Kunden, Kontakte, Artikel, Angebote, Rechnungen und PDFs einmalig aus sevDesk nach Manduo – ohne sevDesk dauerhaft zu verbinden und ohne bestehende Manduo-Daten zu löschen. Der API-Token wird nicht gespeichert."
                        }
                        action={migrateSevdeskToManduo}
                        submit="Migration starten"
                      >
                        {sevdesk.connected && cutover && !cutover.ready && (
                          <Alert variant="destructive">
                            <AlertTitle>
                              {blockerCount} offene Blocker vor der Migration
                            </AlertTitle>
                            <AlertDescription>
                              Bitte zuerst alle offenen Entwürfe, ausstehenden
                              sevDesk-Aufträge, Angebotsentscheidungen und
                              Online-Zahlungsrückmeldungen abschließen.
                            </AlertDescription>
                          </Alert>
                        )}
                        {!sevdesk.connected && (
                          <TextField
                            name="token"
                            label="Einmaliger sevDesk API-Token (wird nicht gespeichert)"
                            type="password"
                            autoComplete="off"
                            required
                          />
                        )}
                        <DateField
                          name="cutoverDate"
                          label="Stichtag"
                          defaultValue={today}
                          required
                        />
                        <TextField
                          name="numberPrefix"
                          label="Manduo-Nummernkreis-Präfix"
                          defaultValue={cutover?.invoicePrefix || "RE"}
                          placeholder="z. B. MRE"
                          maxLength={8}
                          hint="Verhindert Nummernüberschneidungen mit importierten sevDesk-Rechnungen."
                          required
                        />
                      </CreateDialog>
                      <ConnectDialog
                        impact={sevdesk.connected ? undefined : impact}
                      />
                      {sevdesk.connected && (
                        <ActionForm
                          action={disconnect}
                          submit="Trennen"
                          variant="destructive"
                          size="sm"
                          confirm="Der Token wird gelöscht und der Sync endet. Übernommene Daten bleiben erhalten und werden wieder in Manduo geführt. Beim erneuten Einrichten werden sie gelöscht."
                        />
                      )}
                    </>
                  )}
                </div>
              </div>
              <AccordionContent>
                <div className="flex flex-col gap-4 px-2">
                  {sevdesk.disabled && (
                    <Alert>
                      <AlertTitle>sevDesk ist derzeit deaktiviert</AlertTitle>
                      <AlertDescription>
                        Abgleich und Übertragung ruhen; Rechnungen, Kunden und
                        Zahlungen werden in Manduo gepflegt. Eine gespeicherte
                        Verbindung bleibt erhalten und lässt sich später wieder
                        einschalten.
                      </AlertDescription>
                    </Alert>
                  )}
                  {sevdesk.error && (
                    <Alert variant="destructive">
                      <AlertTitle>Letzter Sync fehlgeschlagen</AlertTitle>
                      <AlertDescription>{sevdesk.error}</AlertDescription>
                    </Alert>
                  )}
                  {sevdesk.wipePending && (
                    <Alert variant={sevdesk.error ? "destructive" : "default"}>
                      <AlertTitle>
                        {sevdesk.running
                          ? "Einrichtung läuft"
                          : sevdesk.error
                            ? "Einrichtung unterbrochen"
                            : "Erster sevDesk-Abgleich eingeplant"}
                      </AlertTitle>
                      <AlertDescription>
                        Sobald sevDesk alle Daten geliefert hat, wird die
                        bestätigte Einrichtung abgeschlossen. Bis dahin bleiben
                        die bisherigen Daten erhalten.
                      </AlertDescription>
                    </Alert>
                  )}
                  {sevdesk.pushError && (
                    <Alert variant="destructive">
                      <AlertTitle>
                        {sevdesk.failed} Übertragungen nach sevDesk
                        fehlgeschlagen
                      </AlertTitle>
                      <AlertDescription>{sevdesk.pushError}</AlertDescription>
                    </Alert>
                  )}

                  <SettingsCard>
                    <SettingsRow label="Führendes System">
                      <span className="inline-flex items-center gap-2 text-sm">
                        <ArrowRightLeftIcon
                          aria-hidden
                          className="size-4 text-muted-foreground"
                        />
                        <Badge
                          variant={
                            cutover?.currentMaster === "sevdesk"
                              ? "default"
                              : "success"
                          }
                        >
                          {cutover?.currentMaster === "sevdesk"
                            ? "sevDesk"
                            : "Manduo (nativ)"}
                        </Badge>
                      </span>
                    </SettingsRow>
                    <SettingsRow label="Letzter erfolgreicher Sync">
                      <span className="text-sm text-muted-foreground">
                        {sevdesk.lastSuccessAt
                          ? formatDateTime(sevdesk.lastSuccessAt)
                          : "–"}
                      </span>
                    </SettingsRow>
                    <SettingsRow label="Ausstehende Übertragungen">
                      <span className="text-sm text-muted-foreground">
                        {sevdesk.pending + sevdesk.failed}
                      </span>
                    </SettingsRow>
                    <SettingsRow label="Nächster Sync">
                      <span className="text-sm text-muted-foreground">
                        {sevdesk.nextRunAt
                          ? formatDateTime(sevdesk.nextRunAt)
                          : "–"}
                      </span>
                    </SettingsRow>
                    {cutover && (
                      <SettingsRow label="Migrationsstatus (Stichtagswechsel)">
                        <span className="text-sm text-muted-foreground">
                          {cutover.ready
                            ? `Bereit (${cutover.openOriginInvoices} offene Belege im Ursprungssystem bleiben erhalten)`
                            : `${blockerCount} offene Blocker (Entwürfe/Aufträge/Zahlungen)`}
                        </span>
                      </SettingsRow>
                    )}
                  </SettingsCard>

                  {cutover && cutover.history.length > 0 && (
                    <SettingsSection title="Migrations- & Stichtagsverlauf">
                      <DataTable
                        columns={[
                          "Stichtag",
                          "Wechsel",
                          "Nummernkreis",
                          "Ausgeführt",
                        ]}
                        empty="Noch kein Stichtagswechsel."
                        rows={cutover.history.map((h) => [
                          formatDate(h.cutoverDate),
                          `${h.fromMaster} → ${h.toMaster}`,
                          <code key="p" className="font-mono text-xs">
                            {h.numberPrefix}
                          </code>,
                          formatDateTime(h.executedAt),
                        ])}
                      />
                    </SettingsSection>
                  )}
                </div>
              </AccordionContent>
            </AccordionItem>
          </Accordion>
        </TabsContent>

        <TabsContent value="payments" className="w-full pt-4">
          <Accordion defaultValue={[]} multiple={false}>
            <AccordionItem value="stripe">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
                <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
                  <span>Stripe</span>
                  <Badge variant={stripeConfig?.active ? "success" : "outline"}>
                    {stripeConfig?.active ? "Verbunden" : "Nicht verbunden"}
                  </Badge>
                </AccordionTrigger>
                <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
                  <PaymentProviderActions
                    provider="stripe"
                    config={stripeConfig}
                  />
                </div>
              </div>
              <AccordionContent>
                <div className="px-2">
                  <PaymentProviderPanel
                    provider="stripe"
                    config={stripeConfig}
                    tenantId={tenantId}
                  />
                </div>
              </AccordionContent>
            </AccordionItem>

            <AccordionItem value="mollie">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
                <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
                  <span>Mollie</span>
                  <Badge variant={mollieConfig?.active ? "success" : "outline"}>
                    {mollieConfig?.active ? "Verbunden" : "Nicht verbunden"}
                  </Badge>
                </AccordionTrigger>
                <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
                  <PaymentProviderActions
                    provider="mollie"
                    config={mollieConfig}
                  />
                </div>
              </div>
              <AccordionContent>
                <div className="px-2">
                  <PaymentProviderPanel
                    provider="mollie"
                    config={mollieConfig}
                    tenantId={tenantId}
                  />
                </div>
              </AccordionContent>
            </AccordionItem>
          </Accordion>
        </TabsContent>

        <TabsContent value="documents" className="w-full pt-4">
          {docuseal && (
            <Accordion defaultValue={[]} multiple={false}>
              {docuseal && (
                <AccordionItem value="docuseal">
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
                    <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
                      <span>DocuSeal</span>
                      {!docuseal.connected ? (
                        <Badge variant="outline">
                          Nicht verbunden (Manduo nativ aktiv)
                        </Badge>
                      ) : docuseal.lastTestError ? (
                        <Badge variant="destructive">Fehler</Badge>
                      ) : (
                        <Badge variant="success">Verbunden</Badge>
                      )}
                    </AccordionTrigger>
                    <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
                      <DocuSealActions
                        config={docuseal}
                        customers={customerOptions}
                      />
                    </div>
                  </div>
                  <AccordionContent>
                    <div className="px-2">
                      <DocuSealSection config={docuseal} />
                    </div>
                  </AccordionContent>
                </AccordionItem>
              )}
            </Accordion>
          )}
        </TabsContent>
        <TabsContent value="calendar" className="w-full pt-4">
          <CalendarIntegrations outlook={outlook} query={query} />
        </TabsContent>
        <TabsContent value="email" className="w-full pt-4">
          <MailIntegrations mail={mail} query={query} />
        </TabsContent>
        <TabsContent value="mail" className="w-full pt-4">
          {stalwartConfig && (
            <StalwartIntegrationSection config={stalwartConfig} />
          )}
        </TabsContent>
      </UrlTabs>
    </>
  )
}
