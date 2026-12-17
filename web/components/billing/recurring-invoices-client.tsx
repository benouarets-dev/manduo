"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  ArrowLeftIcon,
  PauseIcon,
  PlayIcon,
  PlusIcon,
  RepeatIcon,
  Trash2Icon,
  ZapIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  createRecurringInvoice,
  deleteRecurringInvoice,
  getRecurringSubscriptionChoices,
  runRecurringInvoice,
  toggleRecurringInvoice,
} from "@/components/billing/recurring-actions"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { Article, Customer, RecurringInvoice } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents, parseDecimal } from "@/lib/money"

const INTERVAL_LABEL: Record<RecurringInvoice["interval"], string> = {
  monthly: "Monatlich",
  quarterly: "Quartalsweise",
  semiannual: "Halbjährlich",
  yearly: "Jährlich",
}

type LineDraft = {
  key: string
  description: string
  quantity: string
  unit: string
  unitPrice: string
}

function todayISO() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
}

export function RecurringInvoicesClient({
  items,
  customers,
  articles,
  canBill,
  defaultTaxRegime,
  defaultTaxRate,
  defaultOpen = false,
}: {
  items: RecurringInvoice[]
  customers: Customer[]
  articles: Article[]
  canBill: boolean
  defaultTaxRegime: string
  defaultTaxRate: number
  defaultOpen?: boolean
}) {
  const router = useRouter()
  const params = useSearchParams()
  const statusFilter = params.get("status") ?? ""
  const intervalFilter = params.get("interval") ?? ""
  const query = params.get("q") ?? ""
  const [open, setOpen] = React.useState(
    defaultOpen && canBill && customers.length > 0
  )
  function changeOpen(next: boolean) {
    setOpen(next)
    if (!next && defaultOpen) {
      router.replace("/invoices?view=recurring", { scroll: false })
    }
  }
  const [busyId, setBusyId] = React.useState<string | null>(null)
  const [saving, setSaving] = React.useState(false)

  // Formularzustand
  const [customerId, setCustomerId] = React.useState(customers[0]?.id || "")
  const [subscriptionId, setSubscriptionId] = React.useState("")
  const [subscriptionChoices, setSubscriptionChoices] = React.useState<{
    customerId: string
    items: Awaited<ReturnType<typeof getRecurringSubscriptionChoices>>
  }>()
  const [title, setTitle] = React.useState("")
  const [interval, setInterval] =
    React.useState<RecurringInvoice["interval"]>("monthly")
  const [nextRunDate, setNextRunDate] = React.useState(todayISO)
  const [endDate, setEndDate] = React.useState("")
  const [dueDays, setDueDays] = React.useState("14")
  const [taxRate, setTaxRate] = React.useState(
    defaultTaxRegime === "small_business" ? "0" : String(defaultTaxRate || 1900)
  )
  const [lines, setLines] = React.useState<LineDraft[]>([
    {
      key: "l-1",
      description: "",
      quantity: "1",
      unit: "Monat",
      unitPrice: "",
    },
  ])

  const customerMap = React.useMemo(
    () => new Map(customers.map((c) => [c.id, c.name])),
    [customers]
  )

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    return items.filter((item) => {
      if (statusFilter === "active" && !item.active) return false
      if (statusFilter === "paused" && item.active) return false
      if (intervalFilter && item.interval !== intervalFilter) return false
      if (!q) return true
      const customer = item.customer || customerMap.get(item.customerId) || ""
      return [item.title, customer].some((value) =>
        value.toLowerCase().includes(q)
      )
    })
  }, [items, statusFilter, intervalFilter, query, customerMap])
  const currentChoices =
    subscriptionChoices?.customerId === customerId
      ? subscriptionChoices.items
      : undefined

  React.useEffect(() => {
    if (!open || !customerId || !canBill) return
    let current = true
    void getRecurringSubscriptionChoices(customerId).then(
      (items) => {
        if (current) setSubscriptionChoices({ customerId, items })
      },
      () => {
        if (current) setSubscriptionChoices({ customerId, items: null })
      }
    )
    return () => {
      current = false
    }
  }, [open, customerId, canBill])

  function resetForm() {
    setCustomerId(customers[0]?.id || "")
    setSubscriptionId("")
    setTitle("")
    setInterval("monthly")
    setNextRunDate(todayISO())
    setEndDate("")
    setDueDays("14")
    setLines([
      {
        key: "l-1",
        description: "",
        quantity: "1",
        unit: "Monat",
        unitPrice: "",
      },
    ])
  }

  function applyArticle(rowKey: string, articleId: string) {
    const art = articles.find((a) => a.id === articleId)
    if (!art) return
    setLines((prev) =>
      prev.map((l) =>
        l.key === rowKey
          ? {
              ...l,
              description: art.name,
              unit: art.unit || "Stk",
              unitPrice: (art.priceCents / 100).toFixed(2).replace(".", ","),
            }
          : l
      )
    )
  }

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault()
    if (!customerId) {
      toast.error("Bitte wähle einen Kunden aus.")
      return
    }
    const effectiveTaxRate =
      defaultTaxRegime === "small_business"
        ? 0
        : Number.parseInt(taxRate || "1900", 10) || 0

    const parsedItems = lines
      .map((l) => {
        const qty = Number.parseFloat(l.quantity.replace(",", "."))
        const price = parseDecimal(l.unitPrice || "0", 2) ?? 0
        return {
          name: l.description.trim(),
          unit: l.unit.trim() || "Stk",
          quantityMilli:
            Number.isFinite(qty) && qty > 0 ? Math.round(qty * 1000) : 1000,
          priceCents: price,
          taxRate: effectiveTaxRate,
        }
      })
      .filter((l) => l.name.length > 0 && l.priceCents > 0)

    if (parsedItems.length === 0) {
      toast.error(
        "Bitte mindestens eine Position mit Bezeichnung und Preis angeben."
      )
      return
    }

    setSaving(true)
    try {
      const res = await createRecurringInvoice({
        customerId,
        subscriptionId: subscriptionId || null,
        title: title.trim() || parsedItems[0].name,
        interval,
        nextRunDate,
        endDate: endDate.trim() || null,
        dueDays: Number.parseInt(dueDays || "14", 10) || 14,
        items: parsedItems,
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Wiederkehrende Rechnung angelegt.")
      changeOpen(false)
      resetForm()
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function handleToggle(item: RecurringInvoice) {
    setBusyId(item.id)
    try {
      const res = await toggleRecurringInvoice(item.id, !item.active)
      if (!res.ok) {
        toast.error(res.error)
      } else {
        toast.success(item.active ? "Vorlage pausiert." : "Vorlage aktiviert.")
        router.refresh()
      }
    } finally {
      setBusyId(null)
    }
  }

  async function handleRunNow(item: RecurringInvoice) {
    setBusyId(item.id)
    try {
      const res = await runRecurringInvoice(item.id)
      if (!res.ok) {
        toast.error(res.error)
      } else {
        toast.success(`Rechnung ${res.invoice.number} wurde erstellt.`)
        router.refresh()
      }
    } finally {
      setBusyId(null)
    }
  }

  async function handleDelete(item: RecurringInvoice) {
    setBusyId(item.id)
    try {
      const res = await deleteRecurringInvoice(item.id)
      if (!res.ok) {
        toast.error(res.error)
      } else {
        toast.success("Vorlage gelöscht.")
        router.refresh()
      }
    } finally {
      setBusyId(null)
    }
  }

  return (
    <>
      <PageHeader
        icon={RepeatIcon}
        title="Wiederkehrende Rechnungen"
        info="Automatische Abo- und Wartungsrechnungen. Fällige Vorlagen werden im gewählten Rhythmus automatisch erzeugt oder können jederzeit manuell ausgelöst werden."
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/invoices" />}
        >
          <ArrowLeftIcon aria-hidden /> Alle Rechnungen
        </Button>
        {canBill && (
          <Button
            onClick={() => {
              resetForm()
              setOpen(true)
            }}
          >
            <PlusIcon />
            Neue wiederkehrende Rechnung
          </Button>
        )}
      </PageHeader>

      <ListView label="Wiederkehrende Rechnungen">
        <ListToolbar list="recurringInvoices" />
        <DataTable
          columns={[
            "Vorlage / Kunde",
            "Intervall",
            "Nächste Ausführung",
            "Enddatum",
            "Status",
            "Netto",
            "",
          ]}
          numericColumns={[5]}
          empty={
            items.length
              ? "Keine passenden Vorlagen."
              : "Noch keine wiederkehrenden Rechnungen angelegt."
          }
          emptyAction={
            canBill &&
            items.length === 0 && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  resetForm()
                  setOpen(true)
                }}
              >
                <PlusIcon />
                Erste Abo-Rechnung erstellen
              </Button>
            )
          }
          rowKeys={filtered.map((item) => item.id)}
          rows={filtered.map((item) => {
            const netSum = item.items.reduce(
              (s, l) => s + Math.round((l.quantityMilli / 1000) * l.priceCents),
              0
            )
            return [
              <div key="title">
                <div className="font-medium">{item.title}</div>
                <Link
                  href={`/customers/${item.customerId}`}
                  className="text-xs text-muted-foreground hover:underline"
                >
                  {item.customer || customerMap.get(item.customerId) || "Kunde"}
                </Link>
              </div>,
              <Badge key="interval" variant="outline">
                {INTERVAL_LABEL[item.interval]}
              </Badge>,
              <div key="next" className="tabular-nums">
                {formatDate(item.nextRunDate)}
                {item.lastRunDate && (
                  <div className="text-xs text-muted-foreground">
                    Zuletzt: {formatDate(item.lastRunDate)}
                  </div>
                )}
              </div>,
              <span key="end" className="text-muted-foreground tabular-nums">
                {item.endDate ? formatDate(item.endDate) : "Unbefristet"}
              </span>,
              <Badge
                key="status"
                variant={item.active ? "default" : "secondary"}
              >
                {item.active ? "Aktiv" : "Pausiert"}
              </Badge>,
              <span key="net" className="font-semibold">
                {formatCents(netSum)}
              </span>,
              canBill && (
                <React.Fragment key="actions">
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={busyId === item.id}
                    onClick={() => handleRunNow(item)}
                    title="Rechnung sofort erzeugen"
                  >
                    <ZapIcon className="size-3" />
                    Ausführen
                  </Button>
                  <Button
                    type="button"
                    size="icon-xs"
                    variant="ghost"
                    disabled={busyId === item.id}
                    onClick={() => handleToggle(item)}
                    title={item.active ? "Pausieren" : "Aktivieren"}
                    aria-label={item.active ? "Pausieren" : "Aktivieren"}
                  >
                    {item.active ? (
                      <PauseIcon className="size-3.5" />
                    ) : (
                      <PlayIcon className="size-3.5" />
                    )}
                  </Button>
                  <Button
                    type="button"
                    size="icon-xs"
                    variant="ghost"
                    disabled={busyId === item.id}
                    onClick={() => handleDelete(item)}
                    title="Löschen"
                    aria-label="Löschen"
                  >
                    <Trash2Icon className="size-3.5 text-muted-foreground" />
                  </Button>
                </React.Fragment>
              ),
            ]
          })}
        />
      </ListView>

      {/* Dialog: Neue wiederkehrende Rechnung */}
      <Dialog open={open} onOpenChange={changeOpen}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Neue wiederkehrende Rechnung</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleCreate} className="space-y-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FieldScope className="space-y-1.5">
                <Label>Kunde</Label>
                <Select
                  value={customerId}
                  onValueChange={(v) => {
                    if (!v) return
                    setCustomerId(v)
                    setSubscriptionId("")
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="Kunde auswählen" />
                  </SelectTrigger>
                  <SelectContent>
                    {customers.map((c) => (
                      <SelectItem key={c.id} value={c.id}>
                        {c.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </FieldScope>
              <div className="space-y-1.5">
                <Label htmlFor="rec-title">Titel</Label>
                <Input
                  id="rec-title"
                  required
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="z. B. Wartungsvertrag Website"
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="rec-subscription">Abonnement</Label>
              <Select
                value={subscriptionId || "__none__"}
                onValueChange={(value) =>
                  setSubscriptionId(value === "__none__" ? "" : (value ?? ""))
                }
                disabled={!customerId || !currentChoices?.length}
              >
                <SelectTrigger id="rec-subscription" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__none__">Ohne Abonnement</SelectItem>
                  {currentChoices?.map(({ id, packageName, service }) => (
                    <SelectItem key={id} value={id}>
                      {packageName} · {service}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">
                {currentChoices === null
                  ? "Abonnements konnten nicht geladen werden."
                  : currentChoices === undefined && customerId
                    ? "Abonnements werden geladen …"
                    : currentChoices?.length
                      ? "Mit einer Buchung verknüpfte Rechnungen folgen den Zahlungsregeln für Abonnements."
                      : "Für diesen Kunden sind keine aktiven Abonnements hinterlegt."}
              </p>
            </div>

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <FieldScope className="space-y-1.5">
                <Label>Intervall</Label>
                <Select
                  value={interval}
                  onValueChange={(v) =>
                    v && setInterval(v as RecurringInvoice["interval"])
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="monthly">Monatlich</SelectItem>
                    <SelectItem value="quarterly">Quartalsweise</SelectItem>
                    <SelectItem value="semiannual">Halbjährlich</SelectItem>
                    <SelectItem value="yearly">Jährlich</SelectItem>
                  </SelectContent>
                </Select>
              </FieldScope>
              <div className="space-y-1.5">
                <Label htmlFor="rec-next">Nächste Ausführung</Label>
                <DateInput
                  id="rec-next"
                  required
                  value={nextRunDate}
                  onValueChange={setNextRunDate}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="rec-end">Enddatum (optional)</Label>
                <DateInput
                  id="rec-end"
                  value={endDate}
                  onValueChange={setEndDate}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="rec-due">Zahlungsziel (Tage)</Label>
                <Input
                  id="rec-due"
                  type="number"
                  min={0}
                  max={365}
                  value={dueDays}
                  onChange={(e) => setDueDays(e.target.value)}
                />
              </div>
            </div>

            {defaultTaxRegime !== "small_business" && (
              <FieldScope className="w-40 space-y-1.5">
                <Label>Steuersatz</Label>
                <Select
                  value={taxRate}
                  onValueChange={(v) => v && setTaxRate(v)}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="1900">19 %</SelectItem>
                    <SelectItem value="700">7 %</SelectItem>
                    <SelectItem value="0">0 %</SelectItem>
                  </SelectContent>
                </Select>
              </FieldScope>
            )}

            <div className="space-y-2 pt-2">
              <div className="flex items-center justify-between">
                <Label>Positionen</Label>
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  onClick={() =>
                    setLines((prev) => [
                      ...prev,
                      {
                        key: `l-${Date.now()}`,
                        description: "",
                        quantity: "1",
                        unit: "Stk",
                        unitPrice: "",
                      },
                    ])
                  }
                >
                  <PlusIcon className="size-3" />
                  Position
                </Button>
              </div>

              {lines.map((line) => (
                <div
                  key={line.key}
                  className="space-y-2 rounded-lg border bg-muted/20 p-2.5"
                >
                  {articles.length > 0 && (
                    <Select
                      value="__pick__"
                      onValueChange={(v) => {
                        if (v && v !== "__pick__") applyArticle(line.key, v)
                      }}
                    >
                      <SelectTrigger className="h-7 w-full bg-background text-xs">
                        <SelectValue placeholder="Aus Artikelkatalog übernehmen…" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="__pick__">
                          Aus Artikelkatalog übernehmen…
                        </SelectItem>
                        {articles.map((a) => (
                          <SelectItem key={a.id} value={a.id}>
                            {a.name} ({formatCents(a.priceCents)})
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}

                  <div className="grid grid-cols-[1fr_76px_84px_115px_auto] gap-2">
                    <Input
                      placeholder="Bezeichnung"
                      value={line.description}
                      onChange={(e) =>
                        setLines((prev) =>
                          prev.map((l) =>
                            l.key === line.key
                              ? { ...l, description: e.target.value }
                              : l
                          )
                        )
                      }
                    />
                    <Input
                      className="text-right tabular-nums"
                      placeholder="Menge"
                      value={line.quantity}
                      onChange={(e) =>
                        setLines((prev) =>
                          prev.map((l) =>
                            l.key === line.key
                              ? { ...l, quantity: e.target.value }
                              : l
                          )
                        )
                      }
                    />
                    <Input
                      placeholder="Einheit"
                      value={line.unit}
                      onChange={(e) =>
                        setLines((prev) =>
                          prev.map((l) =>
                            l.key === line.key
                              ? { ...l, unit: e.target.value }
                              : l
                          )
                        )
                      }
                    />
                    <Input
                      className="text-right tabular-nums"
                      placeholder="Netto €"
                      value={line.unitPrice}
                      onChange={(e) =>
                        setLines((prev) =>
                          prev.map((l) =>
                            l.key === line.key
                              ? { ...l, unitPrice: e.target.value }
                              : l
                          )
                        )
                      }
                    />
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      disabled={lines.length <= 1}
                      onClick={() =>
                        setLines((prev) =>
                          prev.filter((l) => l.key !== line.key)
                        )
                      }
                    >
                      <Trash2Icon className="size-4 text-muted-foreground" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => changeOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Vorlage anlegen"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
