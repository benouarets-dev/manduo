"use client"

import { DetailSheet } from "@/components/detail-sheet"
import {
  AlertCircleIcon,
  BarChart3Icon,
  CreditCardIcon,
  FileTextIcon,
  GlobeIcon,
  MailIcon,
  MapPinIcon,
  PencilIcon,
  PhoneIcon,
  PlusIcon,
  TagIcon,
  Trash2Icon,
  TrendingUpIcon,
  XIcon,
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
          <section
            aria-labelledby="customer-details-heading"
            className="rounded-xl border bg-card p-4"
          >
            <div className="mb-3 flex items-center justify-between gap-2">
              <h2
                id="customer-details-heading"
                className="text-sm font-semibold"
              >
                Details
              </h2>
              {!readOnly && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setEditOpen(true)}
                >
                  <PencilIcon className="size-3.5" />
                  Bearbeiten
                </Button>
              )}
            </div>

            <div className="space-y-4 text-sm">
              {/* Tags */}
              <div className="space-y-1.5">
                <div className="flex items-center justify-between text-xs text-muted-foreground">
                  <span className="flex items-center gap-1 font-medium">
                    <TagIcon className="size-3.5" />
                    Tags
                  </span>
                  {!readOnly && !addingTag && (
                    <button
                      type="button"
                      onClick={() => setAddingTag(true)}
                      className="-mx-1 inline-flex min-h-6 items-center rounded px-1 text-xs text-primary hover:underline"
                    >
                      + Tag hinzufügen
                    </button>
                  )}
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {profile.tags.length === 0 && !addingTag && (
                    <span className="text-xs text-muted-foreground">
                      Keine Tags
                    </span>
                  )}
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
                {addingTag && (
                  <form onSubmit={handleAddTag} className="flex gap-1.5 pt-1">
                    <Input
                      autoFocus
                      value={newTag}
                      onChange={(e) => setNewTag(e.target.value)}
                      placeholder="Tag eingeben…"
                    />
                    <Button type="submit">OK</Button>
                  </form>
                )}
              </div>

              {/* Stammdaten-Kurzinfos */}
              <div className="space-y-2 pt-1 text-xs">
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Typ</span>
                  <span className="font-medium">
                    {CUSTOMER_TYPE_LABEL[profile.customerType]}
                  </span>
                </div>
                {customer.number && (
                  <div className="flex items-center justify-between">
                    <span className="text-muted-foreground">Kunden-Nr.</span>
                    <span className="font-mono font-medium">
                      {customer.number}
                    </span>
                  </div>
                )}
                {profile.debtorNumber && (
                  <div className="flex items-center justify-between">
                    <span className="text-muted-foreground">Debitoren-Nr.</span>
                    <span className="font-mono font-medium">
                      {profile.debtorNumber}
                    </span>
                  </div>
                )}
                {profile.creditorNumber && (
                  <div className="flex items-center justify-between">
                    <span className="text-muted-foreground">
                      Kreditoren-Nr.
                    </span>
                    <span className="font-mono font-medium">
                      {profile.creditorNumber}
                    </span>
                  </div>
                )}
                {profile.eInvoiceDefault && (
                  <div className="flex items-center justify-between">
                    <span className="text-muted-foreground">E-Rechnung</span>
                    <Badge variant="secondary">Standard</Badge>
                  </div>
                )}
              </div>

              {/* E-Mail / Telefon / Webseiten / Adressen */}
              {(profile.emails.length > 0 ||
                profile.phones.length > 0 ||
                profile.websites.length > 0 ||
                profile.addresses.length > 0) && (
                <div className="space-y-3 pt-1 text-xs">
                  {profile.emails.length > 0 && (
                    <div className="flex items-start gap-2.5">
                      <MailIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 space-y-1">
                        <div className="font-medium text-muted-foreground">
                          E-Mail-Adresse
                        </div>
                        {profile.emails.map((em, i) => (
                          <div key={i} className="truncate">
                            <a
                              href={`mailto:${em.value}`}
                              className="text-primary hover:underline"
                            >
                              {em.value}
                            </a>{" "}
                            <span className="text-muted-foreground">
                              {CHANNEL_LABEL[em.label] ?? em.label}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {profile.phones.length > 0 && (
                    <div className="flex items-start gap-2.5">
                      <PhoneIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 space-y-1">
                        <div className="font-medium text-muted-foreground">
                          Telefon
                        </div>
                        {profile.phones.map((ph, i) => (
                          <div key={i}>
                            <a
                              href={`tel:${ph.value}`}
                              className="hover:underline"
                            >
                              {ph.value}
                            </a>{" "}
                            <span className="text-muted-foreground">
                              {CHANNEL_LABEL[ph.label] ?? ph.label}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {profile.websites.length > 0 && (
                    <div className="flex items-start gap-2.5">
                      <GlobeIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 space-y-1">
                        <div className="font-medium text-muted-foreground">
                          Webseite
                        </div>
                        {profile.websites.map((w, i) => (
                          <div key={i} className="truncate">
                            <a
                              href={
                                /^https?:\/\//i.test(w.value)
                                  ? w.value
                                  : `https://${w.value}`
                              }
                              target="_blank"
                              rel="noreferrer"
                              className="text-primary hover:underline"
                            >
                              {w.value}
                            </a>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {profile.addresses.length > 0 && (
                    <div className="flex items-start gap-2.5">
                      <MapPinIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 space-y-2">
                        <div className="font-medium text-muted-foreground">
                          Adressen
                        </div>
                        {profile.addresses.map((a, i) => (
                          <div key={i} className="leading-snug">
                            <div className="text-[11px] font-medium text-muted-foreground">
                              {ADDRESS_KIND_LABEL[a.kind]}
                            </div>
                            <div>{a.street}</div>
                            <div>
                              {[a.postalCode, a.city].filter(Boolean).join(" ")}{" "}
                              {a.country}
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}

              {/* Konditionen & Zahlungsinfos */}
              {(profile.paymentTermDays > 0 ||
                profile.skontoDays > 0 ||
                profile.discountValue > 0 ||
                profile.iban ||
                customer.vatId ||
                profile.taxNumber) && (
                <div className="space-y-1.5 pt-1 text-xs">
                  <div className="font-medium text-muted-foreground">
                    Konditionen &amp; Zahlung
                  </div>
                  {profile.paymentTermDays > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">
                        Zahlungsziel
                      </span>
                      <span>{profile.paymentTermDays} Tage</span>
                    </div>
                  )}
                  {profile.skontoDays > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Skonto</span>
                      <span>
                        {profile.skontoPercent} % bei {profile.skontoDays} Tagen
                      </span>
                    </div>
                  )}
                  {profile.discountValue > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">
                        Kundenrabatt
                      </span>
                      <span>
                        {profile.discountValue}{" "}
                        {profile.discountUnit === "euro" ? "€" : "%"}
                      </span>
                    </div>
                  )}
                  {customer.vatId && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">USt-IdNr.</span>
                      <span className="font-mono">{customer.vatId}</span>
                    </div>
                  )}
                  {profile.taxNumber && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">
                        Steuernummer
                      </span>
                      <span className="font-mono">{profile.taxNumber}</span>
                    </div>
                  )}
                  {profile.iban && (
                    <div className="flex justify-between gap-2">
                      <span className="text-muted-foreground">IBAN</span>
                      <span className="truncate font-mono">{profile.iban}</span>
                    </div>
                  )}
                </div>
              )}

              {/* Eigene Felder */}
              {profile.customFields.length > 0 && (
                <div className="space-y-1.5 pt-1 text-xs">
                  <div className="font-medium text-muted-foreground">
                    Eigene Felder
                  </div>
                  {profile.customFields.map((f, i) => (
                    <div key={i} className="flex justify-between gap-2">
                      <span className="text-muted-foreground">{f.key}</span>
                      <span className="font-medium">{f.value}</span>
                    </div>
                  ))}
                </div>
              )}

              {/* Beschreibung */}
              {profile.description && (
                <div className="space-y-1 pt-1 text-xs">
                  <div className="font-medium text-muted-foreground">
                    Beschreibung
                  </div>
                  <p className="leading-relaxed whitespace-pre-wrap text-foreground">
                    {profile.description}
                  </p>
                </div>
              )}
            </div>
          </section>
          {propertiesSlot}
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
