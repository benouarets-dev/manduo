"use client"

import { DetailSheet } from "@/components/detail-sheet"
import { Detail, SidebarCard } from "@/components/detail-panel"
import {
  AlertCircleIcon,
  BadgePercentIcon,
  BarChart3Icon,
  CalendarClockIcon,
  CreditCardIcon,
  FileTextIcon,
  GlobeIcon,
  HashIcon,
  LandmarkIcon,
  MailIcon,
  MapPinIcon,
  PencilIcon,
  PercentIcon,
  PhoneIcon,
  PlusIcon,
  TagIcon,
  TextIcon,
  Trash2Icon,
  TrendingUpIcon,
  UserRoundIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { Bar, BarChart, CartesianGrid, Tooltip, XAxis, YAxis } from "recharts"
import { toast } from "sonner"

import {
  deleteCustomerPrice,
  saveCustomerCRM,
  upsertCustomerPrice,
} from "@/components/customers/crm-actions"
import { CustomerActivity } from "@/components/customers/customer-activity"
import { CustomerEditDialog } from "@/components/customers/customer-edit-dialog"
import { InfoHint } from "@/components/info-hint"
import { DataTable } from "@/components/data-table"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ChartContainer, type ChartConfig } from "@/components/ui/chart"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import type {
  Article,
  ContactPage,
  CRMAddress,
  CRMProfile,
  Customer,
  CustomerAnalytics,
  CustomerPrice,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents, parseDecimal } from "@/lib/money"

const customerChartConfig: ChartConfig = {
  revenue: { label: "Umsatz", color: "#4338ca" },
  paid: { label: "Bezahlt", color: "#10b981" },
}

const CUSTOMER_TYPE_LABEL: Record<CRMProfile["customerType"], string> = {
  customer: "Kunde",
  supplier: "Lieferant",
  both: "Kunde & Lieferant",
  lead: "Interessent",
}

const CHANNEL_LABEL: Record<string, string> = {
  work: "Arbeit",
  private: "Privat",
  mobile: "Mobil",
  fax: "Fax",
  billing: "Rechnungsadresse",
  autobox: "Autobox",
  newsletter: "Newsletter",
  shop: "Shop",
  other: "Sonstiges",
}

const ADDRESS_KIND_LABEL: Record<CRMAddress["kind"], string> = {
  work: "Arbeit",
  private: "Privat",
  billing: "Rechnungsanschrift",
  shipping: "Lieferanschrift",
  pickup: "Abholanschrift",
}

function formatAxisEuro(euros: number): string {
  const abs = Math.abs(euros)
  const sign = euros < 0 ? "−" : ""
  if (abs >= 1_000) {
    const k = abs / 1_000
    return `${sign}${Number.isInteger(k) ? k : k.toFixed(1).replace(".", ",")}k €`
  }
  return `${sign}${Math.round(abs)} €`
}

export function CustomerWorkspace({
  customer,
  profile,
  prices,
  analytics,
  articles,
  initialTab,
  readOnly,
  canWriteSales,
  canWriteNotes,
  contacts,
  linkedRecordsSlot,
  propertiesSlot,
  contactsSlot,
  documentsSlot,
  paymentMethodSlot,
  addressesSlot,
  rateSlot,
  gdprSlot,
  stalwartSlot,
  subscriptionCount = 0,
}: {
  customer: Customer
  profile: CRMProfile
  prices: CustomerPrice[]
  analytics: CustomerAnalytics
  articles: Article[]
  initialTab: string
  readOnly: boolean
  canWriteSales: boolean
  canWriteNotes: boolean
  contacts: ContactPage
  linkedRecordsSlot?: React.ReactNode
  /** Eigene Felder (offenes Datenmodell) im Detail-Panel. */
  propertiesSlot?: React.ReactNode
  contactsSlot: React.ReactNode
  documentsSlot: React.ReactNode
  paymentMethodSlot?: React.ReactNode
  addressesSlot: React.ReactNode
  rateSlot?: React.ReactNode
  gdprSlot?: React.ReactNode
  stalwartSlot?: React.ReactNode
  subscriptionCount?: number
}) {
  const router = useRouter()
  const [editOpen, setEditOpen] = React.useState(false)
  const [basis, setBasis] = React.useState<"net" | "gross">("net")
  // Inline Tag-Eingabe in der rechten Kontakt-Sidebar
  const [addingTag, setAddingTag] = React.useState(false)
  const [newTag, setNewTag] = React.useState("")

  // Kundenpreis-Dialog
  const [priceDialogOpen, setPriceDialogOpen] = React.useState(false)
  const [priceArticleId, setPriceArticleId] = React.useState(
    articles[0]?.id || ""
  )
  const [priceAmount, setPriceAmount] = React.useState("")
  const [priceNote, setPriceNote] = React.useState("")
  const [savingPrice, setSavingPrice] = React.useState(false)

  const isNet = basis === "net"
  const totalRevenue = isNet
    ? analytics.totalRevenueNetCents
    : analytics.totalRevenueGrossCents
  const yearRevenue = isNet
    ? analytics.yearRevenueNetCents
    : analytics.yearRevenueGrossCents

  const chartData = React.useMemo(
    () =>
      analytics.months.map((m) => ({
        label: m.label,
        revenue: (isNet ? m.revenueNetCents : m.revenueGrossCents) / 100,
        paid: m.paidGrossCents / 100,
      })),
    [analytics.months, isNet]
  )

  const openInvoices = React.useMemo(
    () => analytics.invoices.filter((i) => i.openCents > 0),
    [analytics.invoices]
  )

  async function updateTags(nextTags: string[]) {
    const res = await saveCustomerCRM(customer.id, {
      profile: { ...profile, tags: nextTags },
    })
    if (!res.ok) {
      toast.error(res.error)
    } else {
      router.refresh()
    }
  }

  async function handleAddTag(e: React.FormEvent) {
    e.preventDefault()
    const clean = newTag.trim()
    if (!clean) return
    if (!profile.tags.some((t) => t.toLowerCase() === clean.toLowerCase())) {
      await updateTags([...profile.tags, clean])
    }
    setNewTag("")
    setAddingTag(false)
  }

  async function handleSavePrice(e: React.FormEvent) {
    e.preventDefault()
    const cents = parseDecimal(priceAmount || "", 2)
    if (!priceArticleId || cents === null || cents < 0) {
      toast.error("Bitte Artikel und gültigen Netto-Kundenpreis angeben.")
      return
    }
    setSavingPrice(true)
    try {
      const res = await upsertCustomerPrice(customer.id, {
        articleId: priceArticleId,
        customPriceCents: cents,
        note: priceNote.trim(),
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Kundenpreis gespeichert.")
      setPriceDialogOpen(false)
      setPriceAmount("")
      setPriceNote("")
      router.refresh()
    } finally {
      setSavingPrice(false)
    }
  }

  return (
    <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="flex min-w-0 flex-col gap-5">
        <div
          aria-label="Finanzübersicht"
          role="group"
          className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border bg-border 2xl:grid-cols-4"
        >
          <div className="min-w-0 bg-card px-4 py-3">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span>Gesamtumsatz ({isNet ? "Netto" : "Brutto"})</span>
              <TrendingUpIcon className="size-4 text-foreground" />
            </div>
            <div className="mt-1.5 text-xl font-semibold tabular-nums">
              {formatCents(totalRevenue)}
            </div>
            <div className="mt-1 text-xs text-muted-foreground tabular-nums">
              {analytics.year}: {formatCents(yearRevenue)} ·{" "}
              {analytics.invoiceCount} Rechnungen
            </div>
          </div>

          <div className="min-w-0 bg-card px-4 py-3">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span>Ausstehende Beträge</span>
              <AlertCircleIcon
                className={`size-4 ${
                  analytics.overdueCount > 0
                    ? "text-destructive"
                    : "text-muted-foreground"
                }`}
              />
            </div>
            <div className="mt-1.5 text-xl font-semibold tabular-nums">
              {formatCents(analytics.openGrossCents)}
            </div>
            <div className="mt-1 flex items-center gap-2 text-xs">
              {analytics.overdueCount > 0 ? (
                <span className="font-medium text-destructive dark:text-destructive">
                  {analytics.overdueCount} fällig (
                  {formatCents(analytics.overdueGrossCents)})
                </span>
              ) : (
                <span className="text-muted-foreground">
                  {analytics.openCount} offene Rechnungen
                </span>
              )}
            </div>
          </div>

          <div className="min-w-0 bg-card px-4 py-3">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span>Bezahlte Summe (Brutto)</span>
              <CreditCardIcon className="size-4 text-foreground" />
            </div>
            <div className="mt-1.5 text-xl font-semibold tabular-nums">
              {formatCents(analytics.paidGrossCents)}
            </div>
            <div className="mt-1 text-xs text-muted-foreground">
              {analytics.avgPaymentDays !== null
                ? `Ø Zahlungsdauer: ${analytics.avgPaymentDays} Tage`
                : "Noch keine abgeschlossenen Zahlungen"}
            </div>
          </div>

          <div className="min-w-0 bg-card px-4 py-3">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span>Angebote &amp; Aufträge</span>
              <FileTextIcon className="size-4 text-muted-foreground" />
            </div>
            <div className="mt-1.5 text-xl font-semibold tabular-nums">
              {analytics.quoteCount + analytics.orderCount}
            </div>
            <div className="mt-1 text-xs text-muted-foreground">
              {analytics.quoteCount} Angebote · {analytics.orderCount} Aufträge
            </div>
          </div>
        </div>

        <UrlTabs
          key={initialTab}
          defaultValue={initialTab}
          className="w-full gap-4"
        >
          <TabsList aria-label="Kontaktdetails">
            <TabsTrigger value="history">Kontakthistorie</TabsTrigger>
            <TabsTrigger value="analyses">Analysen &amp; Umsatz</TabsTrigger>
            <TabsTrigger value="documents">Dokumente</TabsTrigger>
            <TabsTrigger value="customer-prices">
              Kundenpreis ({prices.length})
            </TabsTrigger>
            {stalwartSlot && (
              <TabsTrigger value="subscriptions">
                Abonnements ({subscriptionCount})
              </TabsTrigger>
            )}
            <TabsTrigger value="settings">Einstellungen</TabsTrigger>
          </TabsList>

          <div className="min-w-0 rounded-xl border bg-card p-4 sm:p-5">
            <TabsContent value="history" keepMounted className="space-y-4">
              <CustomerActivity
                customerId={customer.id}
                entries={analytics.timeline}
                notesCursor={analytics.notesCursor}
                contacts={contacts}
                canWrite={canWriteNotes}
              />
            </TabsContent>

            {/* TAB 2: ANALYSEN & UMSATZ */}
            <TabsContent value="analyses" className="space-y-5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <BarChart3Icon className="size-4 text-foreground" />
                  <h3 className="text-sm font-semibold">
                    Umsatzentwicklung {analytics.year}
                  </h3>
                </div>
                <div className="flex items-center gap-2">
                  <Select
                    value={String(analytics.year)}
                    onValueChange={(v) => {
                      if (v) {
                        router.push(
                          `/customers/${customer.id}?tab=analyses&year=${v}`
                        )
                      }
                    }}
                  >
                    <SelectTrigger className="w-36">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {analytics.availableYears.map((y) => (
                        <SelectItem key={y} value={String(y)}>
                          Jahr {y}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>

                  <div className="inline-flex h-9 items-center rounded-lg border bg-muted/40 p-0.5 text-sm">
                    <button
                      type="button"
                      onClick={() => setBasis("net")}
                      className={`h-full rounded-md px-3 font-medium ${
                        isNet
                          ? "bg-background text-foreground shadow-xs"
                          : "text-muted-foreground"
                      }`}
                    >
                      Netto
                    </button>
                    <button
                      type="button"
                      onClick={() => setBasis("gross")}
                      className={`h-full rounded-md px-3 font-medium ${
                        !isNet
                          ? "bg-background text-foreground shadow-xs"
                          : "text-muted-foreground"
                      }`}
                    >
                      Brutto
                    </button>
                  </div>
                </div>
              </div>

              <div className="rounded-xl border p-4">
                <ChartContainer
                  config={customerChartConfig}
                  className="h-[240px] w-full"
                >
                  <BarChart data={chartData} barGap={4}>
                    <CartesianGrid
                      vertical={false}
                      strokeDasharray="3 3"
                      className="stroke-border/60"
                    />
                    <XAxis
                      dataKey="label"
                      tickLine={false}
                      axisLine={false}
                      tick={{ fontSize: 12 }}
                    />
                    <YAxis
                      tickLine={false}
                      axisLine={false}
                      width={56}
                      tick={{ fontSize: 11 }}
                      tickFormatter={formatAxisEuro}
                    />
                    <Tooltip
                      formatter={(value, name) => [
                        formatCents(Math.round(Number(value ?? 0) * 100)),
                        name === "revenue" ? "Umsatz" : "Bezahlt",
                      ]}
                    />
                    <Bar
                      dataKey="revenue"
                      fill="#4338ca"
                      radius={[4, 4, 0, 0]}
                      maxBarSize={26}
                    />
                    <Bar
                      dataKey="paid"
                      fill="#10b981"
                      radius={[4, 4, 0, 0]}
                      maxBarSize={26}
                    />
                  </BarChart>
                </ChartContainer>
              </div>

              {/* Ausstehende Posten & Top-Artikel */}
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <div className="rounded-xl border p-4">
                  <h4 className="text-sm font-semibold">
                    Ausstehende Rechnungen
                  </h4>
                  <div className="mt-3 grid grid-cols-3 gap-2 text-center">
                    <div className="rounded-lg bg-destructive/10 p-2.5">
                      <div className="text-[11px] text-destructive dark:text-destructive">
                        Fällig ({analytics.overdueCount})
                      </div>
                      <div className="mt-0.5 text-sm font-bold tabular-nums">
                        {formatCents(analytics.overdueGrossCents)}
                      </div>
                    </div>
                    <div className="rounded-lg bg-muted p-2.5">
                      <div className="text-[11px] text-foreground dark:text-muted-foreground">
                        Offen ({analytics.openOnlyCount})
                      </div>
                      <div className="mt-0.5 text-sm font-bold tabular-nums">
                        {formatCents(analytics.openOnlyGrossCents)}
                      </div>
                    </div>
                    <div className="rounded-lg bg-muted/60 p-2.5">
                      <div className="text-[11px] text-muted-foreground">
                        Teilbezahlt ({analytics.partialCount})
                      </div>
                      <div className="mt-0.5 text-sm font-bold tabular-nums">
                        {formatCents(analytics.partialGrossCents)}
                      </div>
                    </div>
                  </div>

                  {openInvoices.length === 0 ? (
                    <p className="mt-4 text-center text-xs text-muted-foreground">
                      Keine offenen Rechnungen bei diesem Kunden.
                    </p>
                  ) : (
                    <div className="mt-3 divide-y">
                      {openInvoices.slice(0, 6).map((inv) => (
                        <div
                          key={inv.id}
                          className="flex items-center justify-between gap-2 py-2 text-sm"
                        >
                          <div className="min-w-0">
                            <div className="truncate font-medium">
                              {inv.number} · {inv.title}
                            </div>
                            <div className="text-xs text-muted-foreground">
                              {inv.overdue ? (
                                <span className="font-medium text-destructive dark:text-destructive">
                                  {inv.overdueDays} Tage überfällig
                                </span>
                              ) : inv.dueDate ? (
                                `Fällig am ${formatDate(inv.dueDate)}`
                              ) : (
                                formatDate(inv.date)
                              )}
                            </div>
                          </div>
                          <span className="shrink-0 font-semibold tabular-nums">
                            {formatCents(inv.openCents)}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div className="rounded-xl border p-4">
                  <h4 className="text-sm font-semibold">
                    Meistgekaufte Leistungen &amp; Artikel (Netto)
                  </h4>
                  {analytics.topArticles.length === 0 ? (
                    <p className="mt-6 text-center text-xs text-muted-foreground">
                      Noch keine abgerechneten Positionen vorhanden.
                    </p>
                  ) : (
                    <div className="mt-3 divide-y">
                      {analytics.topArticles.map((art) => (
                        <div
                          key={art.name}
                          className="flex items-center justify-between gap-2 py-2 text-sm"
                        >
                          <div className="min-w-0">
                            <div className="truncate font-medium">
                              {art.name}
                            </div>
                            <div className="text-xs text-muted-foreground">
                              {art.salesCount}{" "}
                              {art.salesCount === 1 ? "Position" : "Positionen"}
                            </div>
                          </div>
                          <span className="shrink-0 font-semibold tabular-nums">
                            {formatCents(art.netCents)}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            </TabsContent>

            <TabsContent value="documents">{documentsSlot}</TabsContent>

            {/* TAB 7: KUNDENPREISE */}
            <TabsContent value="customer-prices" className="space-y-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5 text-sm font-medium">
                  <span>Kundenindividuelle Artikelpreise</span>
                  <InfoHint
                    title="Kundenpreise"
                    content="Hinterlege abweichende Sonderpreise für einzelne Artikel, die speziell für diesen Kunden gelten."
                  />
                </div>
                {!readOnly && canWriteSales && articles.length > 0 && (
                  <Button onClick={() => setPriceDialogOpen(true)}>
                    <PlusIcon className="size-4" />
                    Kundenpreis hinzufügen
                  </Button>
                )}
              </div>

              <DataTable
                columns={[
                  "Artikel",
                  "Standardpreis",
                  "Kundenpreis",
                  "Notiz",
                  "",
                ]}
                numericColumns={[1, 2]}
                empty="Noch keine kundenspezifischen Preise hinterlegt."
                rowKeys={prices.map((cp) => cp.id)}
                rows={prices.map((cp) => [
                  <div key="article">
                    <div className="font-medium">{cp.articleName}</div>
                    <div className="font-mono text-xs text-muted-foreground">
                      {cp.articleNumber} · je {cp.articleUnit}
                    </div>
                  </div>,
                  <span key="standard" className="text-muted-foreground">
                    {formatCents(cp.standardPriceCents)}
                  </span>,
                  <span key="custom" className="font-semibold">
                    {formatCents(cp.customPriceCents)}
                  </span>,
                  <span key="note" className="text-muted-foreground">
                    {cp.note || "–"}
                  </span>,
                  !readOnly && canWriteSales && (
                    <Button
                      key="actions"
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label="Kundenpreis löschen"
                      onClick={async () => {
                        const r = await deleteCustomerPrice(customer.id, cp.id)
                        if (r.ok) {
                          toast.success("Kundenpreis entfernt.")
                          router.refresh()
                        } else {
                          toast.error(r.error)
                        }
                      }}
                    >
                      <Trash2Icon className="size-3.5 text-muted-foreground" />
                    </Button>
                  ),
                ])}
              />
            </TabsContent>

            {stalwartSlot && (
              <TabsContent value="subscriptions">{stalwartSlot}</TabsContent>
            )}

            <TabsContent value="settings" className="space-y-6">
              {contactsSlot}
              {paymentMethodSlot && <div>{paymentMethodSlot}</div>}
              <div>{addressesSlot}</div>
              {rateSlot && <div>{rateSlot}</div>}
              {gdprSlot && <div>{gdprSlot}</div>}
            </TabsContent>
          </div>
        </UrlTabs>
      </div>

      {/* Festes Detail-Panel (Jira-Stil): Stammdaten, eigene Felder, Verknüpfungen. */}
      <DetailSheet breakpoint="lg">
        <aside
          aria-label="Kundendetails"
          className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-4"
        >
          <SidebarCard
            title="Details"
            action={
              !readOnly && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setEditOpen(true)}
                >
                  <PencilIcon className="size-3.5" />
                  Bearbeiten
                </Button>
              )
            }
          >
            <dl aria-label="Stammdaten" className="px-4 pb-2">
              <Detail icon={UserRoundIcon} label="Typ">
                {CUSTOMER_TYPE_LABEL[profile.customerType]}
              </Detail>
              {customer.number && (
                <Detail icon={HashIcon} label="Kunden-Nr.">
                  <span className="font-mono">{customer.number}</span>
                </Detail>
              )}
              {profile.debtorNumber && (
                <Detail icon={HashIcon} label="Debitoren-Nr.">
                  <span className="font-mono">{profile.debtorNumber}</span>
                </Detail>
              )}
              {profile.creditorNumber && (
                <Detail icon={HashIcon} label="Kreditoren-Nr.">
                  <span className="font-mono">{profile.creditorNumber}</span>
                </Detail>
              )}
              {profile.eInvoiceDefault && (
                <Detail icon={FileTextIcon} label="E-Rechnung">
                  <Badge variant="secondary">Standard</Badge>
                </Detail>
              )}
              {profile.emails.length > 0 && (
                <Detail icon={MailIcon} label="E-Mail">
                  <ContactList
                    items={profile.emails.map((em) => ({
                      href: `mailto:${em.value}`,
                      value: em.value,
                      note: CHANNEL_LABEL[em.label] ?? em.label,
                    }))}
                  />
                </Detail>
              )}
              {profile.phones.length > 0 && (
                <Detail icon={PhoneIcon} label="Telefon">
                  <ContactList
                    items={profile.phones.map((ph) => ({
                      href: `tel:${ph.value}`,
                      value: ph.value,
                      note: CHANNEL_LABEL[ph.label] ?? ph.label,
                    }))}
                  />
                </Detail>
              )}
              {profile.websites.length > 0 && (
                <Detail icon={GlobeIcon} label="Webseite">
                  <ContactList
                    external
                    items={profile.websites.map((w) => ({
                      href: /^https?:\/\//i.test(w.value)
                        ? w.value
                        : `https://${w.value}`,
                      value: w.value,
                    }))}
                  />
                </Detail>
              )}
            </dl>

            <PanelBlock icon={TagIcon} title="Tags">
              {!readOnly && !addingTag && (
                <button
                  type="button"
                  onClick={() => setAddingTag(true)}
                  className="-mt-0.5 mb-1.5 inline-flex min-h-6 w-fit items-center gap-1 rounded text-xs text-muted-foreground transition-colors hover:text-foreground"
                >
                  <PlusIcon aria-hidden className="size-3.5" />
                  Tag hinzufügen
                </button>
              )}
              {(profile.tags.length > 0 || addingTag) && (
                <div className="flex flex-wrap gap-1.5">
                  {profile.tags.map((tag) => (
                    <Badge key={tag} variant="secondary" className="gap-1 pr-1">
                      {tag}
                      {!readOnly && (
                        <button
                          type="button"
                          aria-label={`Tag ${tag} entfernen`}
                          onClick={() =>
                            updateTags(profile.tags.filter((t) => t !== tag))
                          }
                          className="rounded hover:bg-muted-foreground/20"
                        >
                          <XIcon className="size-3" />
                        </button>
                      )}
                    </Badge>
                  ))}
                </div>
              )}
              {profile.tags.length === 0 && (readOnly || addingTag) && (
                <span className="text-sm text-muted-foreground">
                  Keine Tags
                </span>
              )}
              {addingTag && (
                <form onSubmit={handleAddTag} className="flex gap-1.5 pt-2">
                  <Input
                    autoFocus
                    value={newTag}
                    onChange={(e) => setNewTag(e.target.value)}
                    placeholder="Tag eingeben…"
                  />
                  <Button type="submit">OK</Button>
                </form>
              )}
            </PanelBlock>

            {profile.addresses.length > 0 && (
              <PanelBlock icon={MapPinIcon} title="Adressen">
                <div className="flex flex-col gap-2.5 text-sm">
                  {profile.addresses.map((a, i) => (
                    <address key={i} className="leading-snug not-italic">
                      <div className="text-xs text-muted-foreground">
                        {ADDRESS_KIND_LABEL[a.kind]}
                      </div>
                      <div>{a.street}</div>
                      <div>
                        {[a.postalCode, a.city].filter(Boolean).join(" ")}{" "}
                        {a.country}
                      </div>
                    </address>
                  ))}
                </div>
              </PanelBlock>
            )}

            {profile.description && (
              <PanelBlock icon={TextIcon} title="Beschreibung">
                <p className="text-sm leading-relaxed whitespace-pre-wrap">
                  {profile.description}
                </p>
              </PanelBlock>
            )}
            {propertiesSlot && (
              <div className="border-t px-2.5 pt-2 pb-2">
                <h3 className="px-1.5 pb-1 text-xs font-medium text-muted-foreground">
                  Weitere Felder
                </h3>
                {propertiesSlot}
              </div>
            )}
          </SidebarCard>

          {(profile.paymentTermDays > 0 ||
            profile.skontoDays > 0 ||
            profile.discountValue > 0 ||
            profile.iban ||
            customer.vatId ||
            profile.taxNumber) && (
            <SidebarCard title="Konditionen & Zahlung">
              <dl className="px-4 pb-2">
                {profile.paymentTermDays > 0 && (
                  <Detail icon={CalendarClockIcon} label="Zahlungsziel">
                    {profile.paymentTermDays} Tage
                  </Detail>
                )}
                {profile.skontoDays > 0 && (
                  <Detail icon={PercentIcon} label="Skonto">
                    {profile.skontoPercent} % bei {profile.skontoDays} Tagen
                  </Detail>
                )}
                {profile.discountValue > 0 && (
                  <Detail icon={BadgePercentIcon} label="Kundenrabatt">
                    {profile.discountValue}{" "}
                    {profile.discountUnit === "euro" ? "€" : "%"}
                  </Detail>
                )}
                {customer.vatId && (
                  <Detail icon={HashIcon} label="USt-IdNr.">
                    <span className="font-mono">{customer.vatId}</span>
                  </Detail>
                )}
                {profile.taxNumber && (
                  <Detail icon={HashIcon} label="Steuernummer">
                    <span className="font-mono">{profile.taxNumber}</span>
                  </Detail>
                )}
                {profile.iban && (
                  <Detail icon={LandmarkIcon} label="IBAN">
                    <span className="font-mono">{profile.iban}</span>
                  </Detail>
                )}
              </dl>
            </SidebarCard>
          )}

          {profile.customFields.length > 0 && (
            <SidebarCard title="Eigene Angaben">
              <dl className="px-4 pb-2">
                {profile.customFields.map((f, i) => (
                  <Detail key={i} icon={TextIcon} label={f.key}>
                    {f.value}
                  </Detail>
                ))}
              </dl>
            </SidebarCard>
          )}
          {linkedRecordsSlot}
        </aside>
      </DetailSheet>

      {/* 6-Tab Bearbeiten-Dialog */}
      {!readOnly && (
        <CustomerEditDialog
          open={editOpen}
          onOpenChange={setEditOpen}
          customer={customer}
          profile={profile}
        />
      )}

      {/* Dialog: Kundenpreis hinzufügen */}
      <Dialog open={priceDialogOpen} onOpenChange={setPriceDialogOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Kundenpreis hinzufügen</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSavePrice} className="space-y-4">
            <div className="space-y-1.5">
              <Label>Artikel</Label>
              <Select
                value={priceArticleId}
                onValueChange={(v) => v && setPriceArticleId(v)}
              >
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Artikel auswählen" />
                </SelectTrigger>
                <SelectContent>
                  {articles.map((a) => (
                    <SelectItem key={a.id} value={a.id}>
                      {a.name} (Standard: {formatCents(a.priceCents)})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>Kundenpreis netto (EUR)</Label>
              <Input
                required
                className="text-right tabular-nums"
                value={priceAmount}
                onChange={(e) => setPriceAmount(e.target.value)}
                placeholder="z. B. 149,00"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Notiz (optional)</Label>
              <Input
                value={priceNote}
                onChange={(e) => setPriceNote(e.target.value)}
                placeholder="z. B. Rahmenvertrag 2026"
              />
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setPriceDialogOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={savingPrice}>
                {savingPrice ? "Speichere…" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}

/** Abschnitt im Detail-Panel unter den Zeilen, etwa Tags oder Adressen. */
function PanelBlock({
  icon: Icon,
  title,
  children,
}: {
  icon: LucideIcon
  title: string
  children: React.ReactNode
}) {
  return (
    <div className="flex flex-col border-t px-4 pt-2.5 pb-3">
      <h3 className="mb-1.5 flex items-center gap-2 text-xs text-muted-foreground">
        <Icon aria-hidden className="size-4 shrink-0" />
        {title}
      </h3>
      {children}
    </div>
  )
}

/** Mehrere Kontaktwege rechtsbündig untereinander, mit Art des Kanals. */
function ContactList({
  items,
  external = false,
}: {
  items: { href: string; value: string; note?: string }[]
  external?: boolean
}) {
  return (
    <span className="flex flex-col items-end gap-0.5">
      {items.map((item, i) => (
        <span key={i} className="max-w-full truncate">
          <a
            href={item.href}
            {...(external ? { target: "_blank", rel: "noreferrer" } : {})}
            className="underline-offset-4 hover:underline"
          >
            {item.value}
          </a>
          {item.note && (
            <span className="ml-1 text-xs font-normal text-muted-foreground">
              {item.note}
            </span>
          )}
        </span>
      ))}
    </span>
  )
}
