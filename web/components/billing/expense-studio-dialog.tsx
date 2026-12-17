"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  ChevronRightIcon,
  FileCode2Icon,
  FileTextIcon,
  PlusIcon,
  ScanLineIcon,
  Trash2Icon,
  UploadCloudIcon,
  XIcon,
} from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { CategoryPickerDialog } from "@/components/billing/category-picker-dialog"
import {
  listUnmatchedBankTransactions,
  matchBankTransaction,
} from "@/components/billing/bank-actions"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import { saveExpenseStudio } from "@/components/dashboard/actions"
import { InfoHint } from "@/components/info-hint"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { DateInput } from "@/components/ui/date-input"
import { Input, inputVariants } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import type {
  BankTransaction,
  CostCenter,
  Expense,
  ExpenseItem,
  PaymentAccount,
  ReceiptScanResult,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents, parseDecimal } from "@/lib/money"
import {
  findSKRCategory,
  skrCodeFor,
  type SKRChart,
} from "@/lib/skr-categories"
import { cn } from "@/lib/utils"

type DraftItem = {
  key: string
  category: string
  accountCode: string
  description: string
  amount: string
  taxRate: string
}

function todayISO() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
}

function centsToInput(cents: number): string {
  if (!Number.isFinite(cents)) return "0,00"
  return (cents / 100).toFixed(2).replace(".", ",")
}

function makeKey() {
  return Math.random().toString(36).slice(2, 10)
}

function sourceLabel(source: ReceiptScanResult["source"]): string {
  switch (source) {
    case "xml":
      return "XRechnung / XML erkannt"
    case "zugferd":
      return "ZUGFeRD-PDF erkannt"
    case "mistral":
      return "Mit Mistral Document AI gelesen"
    case "pdf_text":
      return "PDF-Text analysiert"
    case "ocr":
      return "Beleg per OCR gescannt"
    default:
      return "Dateiname ausgewertet"
  }
}

/** Auswahlwert für Ausgaben, die aus privatem Geld bezahlt wurden (Privateinlage). */
const PAID_PRIVATELY = "__private__"

export function ExpenseStudioDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  expense?: Expense | null
  costCenters?: CostCenter[]
  paymentAccounts?: PaymentAccount[]
  vendorSuggestions?: string[]
  chartOfAccounts?: SKRChart
  defaultPriceInputMode?: "net" | "gross"
  onSaved?: (saved: Expense) => void
}) {
  return (
    <DialogPrimitive.Root open={props.open} onOpenChange={props.onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup className="fixed inset-2 z-50 flex flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none sm:inset-4 md:inset-5">
          {props.open && (
            <ExpenseStudioForm
              key={props.expense?.id ?? "new-expense"}
              onOpenChange={props.onOpenChange}
              expense={props.expense}
              costCenters={props.costCenters}
              paymentAccounts={props.paymentAccounts}
              vendorSuggestions={props.vendorSuggestions}
              chartOfAccounts={props.chartOfAccounts ?? "SKR04"}
              defaultPriceInputMode={props.defaultPriceInputMode ?? "gross"}
              onSaved={props.onSaved}
            />
          )}
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

function initialDraftItems(
  expense: Expense | null | undefined,
  chart: SKRChart
): DraftItem[] {
  if (expense?.items && expense.items.length > 0) {
    return expense.items.map((it, idx) => {
      const matched = findSKRCategory(it.accountCode || it.category, chart)
      return {
        key: `existing-${idx}`,
        category: it.category || expense.category || "Software Abos & Lizenzen",
        accountCode:
          it.accountCode || (matched ? skrCodeFor(matched, chart) : ""),
        description: it.description || "",
        amount: centsToInput(it.netCents),
        taxRate: String(it.taxRate ?? 1900),
      }
    })
  }
  if (expense) {
    const matched = findSKRCategory(expense.category, chart)
    return [
      {
        key: "existing-0",
        category: expense.category || "Software Abos & Lizenzen",
        accountCode: matched ? skrCodeFor(matched, chart) : "",
        description: expense.title,
        amount: centsToInput(expense.netCents),
        taxRate: String(expense.taxRate ?? 1900),
      },
    ]
  }
  return [
    {
      key: "row-1",
      category: "Software Abos & Lizenzen",
      accountCode: chart === "SKR03" ? "4964" : "6837",
      description: "",
      amount: "",
      taxRate: "1900",
    },
  ]
}

function ExpenseStudioForm({
  onOpenChange,
  expense,
  costCenters = [],
  paymentAccounts = [],
  vendorSuggestions = [],
  chartOfAccounts = "SKR04",
  defaultPriceInputMode = "gross",
  onSaved,
}: {
  onOpenChange: (open: boolean) => void
  expense?: Expense | null
  costCenters?: CostCenter[]
  paymentAccounts?: PaymentAccount[]
  vendorSuggestions?: string[]
  chartOfAccounts?: SKRChart
  defaultPriceInputMode?: "net" | "gross"
  onSaved?: (saved: Expense) => void
}) {
  const defaultAccountId = React.useMemo(
    () => paymentAccounts.find((a) => a.isDefault)?.id || "",
    [paymentAccounts]
  )

  const [voucherType, setVoucherType] = React.useState<"expense" | "income">(
    expense?.voucherType === "income" ? "income" : "expense"
  )
  const [title, setTitle] = React.useState(expense?.title ?? "")
  const [reference, setReference] = React.useState(expense?.reference ?? "")
  const [expenseDate, setExpenseDate] = React.useState(
    expense?.expenseDate || todayISO()
  )
  const [deliveryDate, setDeliveryDate] = React.useState(
    expense?.deliveryDate ?? ""
  )
  const [dueDate, setDueDate] = React.useState(expense?.dueDate ?? "")
  const [vendor, setVendor] = React.useState(expense?.vendor ?? "")
  const [costCenterId, setCostCenterId] = React.useState(
    expense?.costCenterId ?? ""
  )
  const [paymentAccountId, setPaymentAccountId] = React.useState(
    expense?.paidPrivately
      ? PAID_PRIVATELY
      : (expense?.paymentAccountId ?? defaultAccountId)
  )
  const [tagsText, setTagsText] = React.useState(
    (expense?.tags ?? []).join(", ")
  )
  const [note, setNote] = React.useState(expense?.note ?? "")
  const [amountMode, setAmountMode] = React.useState<"net" | "gross">(
    expense ? "net" : defaultPriceInputMode
  )
  const [items, setItems] = React.useState<DraftItem[]>(() =>
    initialDraftItems(expense, chartOfAccounts)
  )
  const [pickerRowKey, setPickerRowKey] = React.useState<string | null>(null)

  const [file, setFile] = React.useState<File | null>(null)
  const [previewUrl, setPreviewUrl] = React.useState<string | null>(
    expense?.hasReceipt
      ? `/expenses/${encodeURIComponent(expense.id)}/receipt`
      : null
  )
  const objectUrlRef = React.useRef<string | null>(null)
  const [dragging, setDragging] = React.useState(false)
  const [scanning, setScanning] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)

  const fileInputRef = React.useRef<HTMLInputElement>(null)

  React.useEffect(() => {
    return () => {
      if (objectUrlRef.current) {
        URL.revokeObjectURL(objectUrlRef.current)
      }
    }
  }, [])

  const runScan = React.useCallback(
    async (targetFile: File) => {
      setScanning(true)
      setError(null)
      try {
        const fd = new FormData()
        fd.set("file", targetFile, targetFile.name)
        const res = await fetch("/api/expenses/scan", {
          method: "POST",
          body: fd,
        })
        if (!res.ok) {
          const body = (await res.json().catch(() => null)) as {
            title?: string
          } | null
          throw new Error(body?.title || "Beleg-Scan fehlgeschlagen.")
        }
        const data = (await res.json()) as ReceiptScanResult

        if (data.reference) setReference(data.reference)
        if (data.expenseDate) setExpenseDate(data.expenseDate)
        if (data.dueDate) setDueDate(data.dueDate)
        if (data.vendor) setVendor(data.vendor)
        if (data.title) setTitle(data.title)

        const taxRateStr =
          data.taxRate === 0 || data.taxRate === 700 || data.taxRate === 1900
            ? String(data.taxRate)
            : "1900"
        const detectedGross = data.grossCents > 0 ? data.grossCents : 0
        const detectedNet = data.netCents > 0 ? data.netCents : 0
        const matchedCat = findSKRCategory(
          data.category || data.vendor || data.title || "",
          chartOfAccounts
        )
        const resolvedCatName =
          matchedCat?.name || data.category || "Software Abos & Lizenzen"
        const resolvedAccountCode = matchedCat
          ? skrCodeFor(matchedCat, chartOfAccounts)
          : ""
        if (detectedGross > 0 || detectedNet > 0) {
          setAmountMode(detectedGross > 0 ? "gross" : "net")
          setItems([
            {
              key: makeKey(),
              category: resolvedCatName,
              accountCode: resolvedAccountCode,
              description: data.title || data.vendor || "",
              amount: centsToInput(
                detectedGross > 0 ? detectedGross : detectedNet
              ),
              taxRate: taxRateStr,
            },
          ])
        } else if (data.category || matchedCat) {
          setItems((prev) =>
            prev.map((row, idx) =>
              idx === 0
                ? {
                    ...row,
                    category: resolvedCatName,
                    accountCode: resolvedAccountCode,
                  }
                : row
            )
          )
        }
        toast.success(sourceLabel(data.source))
        if (data.warning) toast.warning(data.warning)
      } catch (err) {
        toast.error(
          err instanceof Error
            ? err.message
            : "Beleg konnte nicht automatisch ausgelesen werden."
        )
      } finally {
        setScanning(false)
      }
    },
    [chartOfAccounts]
  )

  const handleFileSelected = React.useCallback(
    (selected: File | null | undefined) => {
      if (!selected) return
      if (selected.size > 10 * 1024 * 1024) {
        setError("Die Datei darf maximal 10 MB groß sein.")
        return
      }
      if (objectUrlRef.current) {
        URL.revokeObjectURL(objectUrlRef.current)
      }
      const nextUrl = URL.createObjectURL(selected)
      objectUrlRef.current = nextUrl
      setPreviewUrl(nextUrl)
      setFile(selected)
      void runScan(selected)
    },
    [runScan]
  )

  // Live-Berechnung der Summen
  // Offene Zahlungen zum direkten Verknüpfen; Ausgaben passen zu Abgängen, Einnahmen zu Eingängen.
  const [openPayments, setOpenPayments] = React.useState<BankTransaction[]>([])
  const [paymentChoice, setPaymentChoice] = React.useState<string | null>(null)
  React.useEffect(() => {
    let active = true
    async function load() {
      const items = await listUnmatchedBankTransactions()
      if (active) setOpenPayments(items)
    }
    void load()
    return () => {
      active = false
    }
  }, [])

  const computed = React.useMemo(() => {
    let totalNet = 0
    let totalTax = 0
    let totalGross = 0
    const normalizedItems: ExpenseItem[] = []

    for (const row of items) {
      const rawCents = parseDecimal(row.amount || "0", 2) ?? 0
      const rate = Number.parseInt(row.taxRate || "1900", 10) || 0
      let netCents = 0
      let taxCents = 0
      let grossCents = 0
      if (amountMode === "gross") {
        grossCents = Math.max(0, rawCents)
        netCents =
          rate > 0
            ? Math.round((grossCents * 10000) / (10000 + rate))
            : grossCents
        taxCents = grossCents - netCents
      } else {
        netCents = Math.max(0, rawCents)
        taxCents = Math.round((netCents * rate) / 10000)
        grossCents = netCents + taxCents
      }
      totalNet += netCents
      totalTax += taxCents
      totalGross += grossCents
      normalizedItems.push({
        category: row.category || "Sonstiges",
        accountCode: row.accountCode || undefined,
        description: row.description.trim(),
        netCents,
        taxRate: rate,
        taxCents,
        grossCents,
      })
    }
    return { totalNet, totalTax, totalGross, normalizedItems }
  }, [items, amountMode])

  async function handleSubmit(targetStatus: "draft" | "paid" | "open") {
    setError(null)
    const effectiveTitle =
      title.trim() ||
      vendor.trim() ||
      reference.trim() ||
      items[0]?.description.trim() ||
      items[0]?.category ||
      "Beleg"
    if (computed.totalNet <= 0 && targetStatus !== "draft") {
      setError(
        "Bitte gib mindestens eine Position mit einem Betrag größer 0 € an."
      )
      return
    }
    setSaving(true)
    try {
      const tags = tagsText
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean)
      const primaryCategory = items[0]?.category || "Sonstiges"
      const primaryTaxRate =
        Number.parseInt(items[0]?.taxRate || "1900", 10) || 0

      const fd = new FormData()
      fd.set(
        "payload",
        JSON.stringify({
          id: expense?.id,
          input: {
            voucherType,
            title: effectiveTitle,
            vendor: vendor.trim(),
            category: primaryCategory,
            expenseDate: expenseDate || todayISO(),
            deliveryDate: deliveryDate.trim() || null,
            dueDate: dueDate.trim() || null,
            costCenterId: costCenterId || null,
            paymentAccountId:
              paymentAccountId === PAID_PRIVATELY
                ? null
                : paymentAccountId || null,
            paidPrivately: paymentAccountId === PAID_PRIVATELY,
            tags,
            items: computed.normalizedItems,
            netCents: computed.totalNet,
            taxRate: primaryTaxRate,
            status: targetStatus,
            reference: reference.trim(),
            note: note.trim(),
          },
        })
      )
      if (file) {
        fd.set("file", file, file.name)
      }
      const res = await saveExpenseStudio(fd)
      if (!res.ok) {
        setError(res.error)
        return
      }
      toast.success(
        targetStatus === "draft"
          ? "Beleg als Entwurf gespeichert."
          : "Beleg erfolgreich gebucht."
      )
      if (linkedPayment) {
        const linked = await matchBankTransaction(linkedPayment, {
          expenseId: res.expense.id,
        })
        if (linked.ok) {
          toast.success("Mit der Zahlung verknüpft.")
        } else {
          toast.warning(
            `Beleg gespeichert, aber nicht mit der Zahlung verknüpft: ${linked.error}`
          )
        }
      }
      onSaved?.(res.expense)
      onOpenChange(false)
    } finally {
      setSaving(false)
    }
  }

  const paymentCandidates = React.useMemo(() => {
    const day = (iso: string) => Date.parse(`${iso.slice(0, 10)}T00:00:00Z`)
    const target = day(expenseDate || todayISO())
    return openPayments
      .filter((tx) =>
        voucherType === "income" ? tx.amountCents > 0 : tx.amountCents < 0
      )
      .map((tx) => ({
        tx,
        exact:
          computed.totalGross > 0 &&
          Math.abs(tx.amountCents) === computed.totalGross,
        distance: Math.abs(day(tx.bookingDate) - target),
      }))
      .sort(
        (a, b) => Number(b.exact) - Number(a.exact) || a.distance - b.distance
      )
  }, [openPayments, voucherType, expenseDate, computed.totalGross])
  // Ohne eigene Auswahl wird die Zahlung mit passendem Betrag vorgeschlagen.
  const suggestedPayment = paymentCandidates.find((c) => c.exact)?.tx.id ?? ""
  const paidPrivately = paymentAccountId === PAID_PRIVATELY
  const linkedPayment = paidPrivately ? "" : (paymentChoice ?? suggestedPayment)

  const activeMime = file?.type || expense?.receiptMime || ""
  const activeFilename = file?.name || expense?.receiptFilename || ""
  const isImage =
    activeMime.startsWith("image/") ||
    /\.(png|jpe?g|webp)$/i.test(activeFilename)
  const isPdf = activeMime.includes("pdf") || /\.pdf$/i.test(activeFilename)
  const isXml = activeMime.includes("xml") || /\.xml$/i.test(activeFilename)

  return (
    <>
      {/* Kopfzeile (wie sevDesk Studio) */}
      <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b bg-background px-5">
        <div className="flex min-w-0 items-center gap-3">
          <div className="flex size-8 items-center justify-center rounded-lg bg-muted text-foreground dark:text-muted-foreground">
            <ScanLineIcon className="size-4" />
          </div>
          <h2 className="truncate text-base font-semibold">
            {expense
              ? "Beleg bearbeiten"
              : voucherType === "income"
                ? "Neue Einnahme"
                : "Neue Ausgabe"}
          </h2>
          {scanning && (
            <Badge variant="secondary" className="gap-1.5">
              <Spinner className="size-3" />
              Beleg wird ausgelesen…
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="ghost"
            disabled={saving}
            onClick={() => onOpenChange(false)}
          >
            Verwerfen
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={saving || scanning}
            onClick={() => handleSubmit("draft")}
          >
            Als Entwurf speichern
          </Button>
          <Button
            type="button"
            disabled={saving || scanning}
            onClick={() => handleSubmit("paid")}
          >
            {saving ? (
              <>
                <Spinner />
                Speichere…
              </>
            ) : (
              "Fertigstellen"
            )}
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Schließen"
            onClick={() => onOpenChange(false)}
          >
            <XIcon className="size-4" />
          </Button>
        </div>
      </header>

      {/* Split-Screen Inhalt */}
      <div className="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
        {/* Linke Spalte: Beleg-Upload & Vorschau + OCR-Scan */}
        <div className="flex min-h-0 flex-col border-b bg-muted/20 p-5 lg:border-r lg:border-b-0">
          <div className="mb-3 flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-sm font-medium">
              <span>Beleg-Scan &amp; Vorschau</span>
              <InfoHint
                title="Automatische Belegerkennung"
                content="Lade eine XRechnung (.xml), ein ZUGFeRD-/Factur-X-PDF, eine reguläre PDF-Rechnung oder ein Foto (.jpg/.png) hoch. Manduo liest Belegnummer, Datum, Fälligkeit, Lieferant und Beträge automatisch aus."
              />
            </div>
          </div>

          <input
            ref={fileInputRef}
            type="file"
            accept=".pdf,.png,.jpg,.jpeg,.webp,.xml,application/pdf,image/*,application/xml,text/xml"
            className="hidden"
            onChange={(e) => handleFileSelected(e.target.files?.[0])}
          />

          <div
            onDragOver={(e) => {
              e.preventDefault()
              setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => {
              e.preventDefault()
              setDragging(false)
              handleFileSelected(e.dataTransfer.files?.[0])
            }}
            className={`relative flex min-h-[280px] flex-1 flex-col items-center justify-center overflow-hidden rounded-xl border-2 border-dashed transition-colors ${
              dragging
                ? "border-primary bg-primary/5"
                : previewUrl
                  ? "border-border bg-background"
                  : "border-border/80 bg-background/70 hover:border-primary/50"
            }`}
          >
            {previewUrl ? (
              isImage ? (
                /* eslint-disable-next-line @next/next/no-img-element */
                <img
                  src={previewUrl}
                  alt={activeFilename || "Belegvorschau"}
                  className="h-full max-h-[calc(92vh-140px)] w-full object-contain p-2"
                />
              ) : isPdf ? (
                // Gleicher Reader wie bei Rechnungen und Angeboten, Start bei 100 % (Seitenbreite).
                <div className="h-full w-full">
                  <PdfDocumentViewer
                    src={previewUrl}
                    title={activeFilename || "PDF-Beleg"}
                    showDownload={false}
                    heightClass="h-[calc(92vh-190px)] min-h-[420px]"
                  />
                </div>
              ) : (
                <div className="flex flex-col items-center gap-3 p-6 text-center">
                  {isXml ? (
                    <FileCode2Icon className="size-12 text-muted-foreground" />
                  ) : (
                    <FileTextIcon className="size-12 text-muted-foreground" />
                  )}
                  <div>
                    <p className="text-sm font-medium">{activeFilename}</p>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      {isXml
                        ? "Elektronische Rechnung (XML) geladen und ausgelesen"
                        : "Belegdatei angehängt"}
                    </p>
                  </div>
                </div>
              )
            ) : (
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                className="flex h-full w-full flex-col items-center justify-center gap-3 p-8 text-center"
              >
                <div className="flex size-14 items-center justify-center rounded-2xl bg-muted">
                  <UploadCloudIcon className="size-7 text-muted-foreground" />
                </div>
                <div className="space-y-1">
                  <p className="text-sm font-medium">
                    Beleg hier ablegen oder Datei auswählen
                  </p>
                  <p className="text-xs text-muted-foreground">
                    Unterstützt PDF (inkl. ZUGFeRD), XRechnung XML sowie
                    JPG/PNG-Fotos per OCR (max. 10 MB)
                  </p>
                </div>
              </button>
            )}
          </div>
        </div>

        {/* Rechte Spalte: Belegdaten & Buchhaltungspositionen */}
        <div className="flex min-h-0 flex-col overflow-y-auto p-6">
          {error && (
            <div className="mb-4 rounded-lg border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive">
              {error}
            </div>
          )}

          {/* Typ-Umschalter Ausgabe / Einnahme */}
          <div className="mb-5 flex items-center justify-between gap-3">
            <div className="inline-flex rounded-lg border bg-muted/40 p-0.5">
              <button
                type="button"
                onClick={() => setVoucherType("expense")}
                className={`rounded-md px-4 py-1.5 text-xs font-medium transition-colors ${
                  voucherType === "expense"
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Ausgabe
              </button>
              <button
                type="button"
                onClick={() => setVoucherType("income")}
                className={`rounded-md px-4 py-1.5 text-xs font-medium transition-colors ${
                  voucherType === "income"
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Einnahme
              </button>
            </div>

            <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <span>Eingabebasis:</span>
              <div className="inline-flex rounded-md border bg-muted/40 p-0.5">
                <button
                  type="button"
                  onClick={() => setAmountMode("gross")}
                  className={`rounded px-2 py-0.5 font-medium ${
                    amountMode === "gross"
                      ? "bg-background text-foreground shadow-xs"
                      : "hover:text-foreground"
                  }`}
                >
                  Brutto
                </button>
                <button
                  type="button"
                  onClick={() => setAmountMode("net")}
                  className={`rounded px-2 py-0.5 font-medium ${
                    amountMode === "net"
                      ? "bg-background text-foreground shadow-xs"
                      : "hover:text-foreground"
                  }`}
                >
                  Netto
                </button>
              </div>
            </div>
          </div>

          {/* Belegdetails */}
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="studio-ref">Belegnummer</Label>
                <Input
                  id="studio-ref"
                  value={reference}
                  onChange={(e) => setReference(e.target.value)}
                  placeholder="z. B. RE-2026-4412"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="studio-date">Belegdatum</Label>
                <DateInput
                  id="studio-date"
                  value={expenseDate}
                  onValueChange={setExpenseDate}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="studio-vendor">
                  {voucherType === "income" ? "Kunde / Absender" : "Lieferant"}
                </Label>
                <Input
                  id="studio-vendor"
                  list="manduo-vendor-list"
                  value={vendor}
                  onChange={(e) => setVendor(e.target.value)}
                  placeholder="z. B. Hetzner Online GmbH"
                />
                {vendorSuggestions.length > 0 && (
                  <datalist id="manduo-vendor-list">
                    {vendorSuggestions.map((v) => (
                      <option key={v} value={v} />
                    ))}
                  </datalist>
                )}
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="studio-delivery">Lieferdatum</Label>
                <DateInput
                  id="studio-delivery"
                  value={deliveryDate}
                  onValueChange={setDeliveryDate}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="studio-title">Bezeichnung</Label>
                <Input
                  id="studio-title"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="z. B. Cloud-Server November"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="studio-due">Fälligkeit</Label>
                <DateInput
                  id="studio-due"
                  value={dueDate}
                  onValueChange={setDueDate}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="studio-cost-center">Kostenstelle</Label>
                <Select
                  value={costCenterId || "__none__"}
                  onValueChange={(v) =>
                    setCostCenterId(!v || v === "__none__" ? "" : v)
                  }
                >
                  <SelectTrigger id="studio-cost-center" className="w-full">
                    <SelectValue placeholder="Keine Kostenstelle" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">Keine Kostenstelle</SelectItem>
                    {costCenters.map((cc) => (
                      <SelectItem key={cc.id} value={cc.id}>
                        {cc.number ? `${cc.number} – ${cc.name}` : cc.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="studio-payment-account">Zahlungskonto</Label>
                <Select
                  value={paymentAccountId || "__none__"}
                  onValueChange={(v) =>
                    setPaymentAccountId(!v || v === "__none__" ? "" : v)
                  }
                >
                  <SelectTrigger id="studio-payment-account" className="w-full">
                    <SelectValue placeholder="Standardkonto" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">Standardkonto</SelectItem>
                    {paymentAccounts.map((acc) => (
                      <SelectItem key={acc.id} value={acc.id}>
                        {acc.name}
                      </SelectItem>
                    ))}
                    <SelectItem value={PAID_PRIVATELY}>
                      Privat bezahlt (Privateinlage)
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="studio-tags">Tags</Label>
                <Input
                  id="studio-tags"
                  value={tagsText}
                  onChange={(e) => setTagsText(e.target.value)}
                  placeholder="z. B. Server, Q4, Projekt-A"
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="studio-note">Notiz</Label>
                <Input
                  id="studio-note"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  placeholder="Optionaler Buchungsvermerk"
                />
              </div>
              {!paidPrivately && (
                <div className="space-y-1.5 sm:col-span-2">
                  <Label htmlFor="studio-payment">Zahlung verknüpfen</Label>
                  <Select
                    value={linkedPayment || "none"}
                    onValueChange={(v) =>
                      setPaymentChoice(!v || v === "none" ? "" : v)
                    }
                  >
                    <SelectTrigger id="studio-payment" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">
                        {paymentCandidates.length === 0
                          ? "Keine offene Zahlung vorhanden"
                          : "Nicht mit einer Zahlung verknüpfen"}
                      </SelectItem>
                      {paymentCandidates.map(({ tx, exact }) => (
                        <SelectItem key={tx.id} value={tx.id}>
                          {formatDate(tx.bookingDate)} · {tx.counterparty} ·{" "}
                          {formatCents(tx.amountCents)}
                          {exact ? " · Betrag passt" : ""}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              )}
            </div>
          </div>

          {/* Buchhaltung / Positionen */}
          <div className="mt-6 border-t pt-5">
            <div className="mb-3 flex items-center justify-between">
              <div className="flex items-center gap-1.5">
                <h3 className="text-sm font-semibold">Buchhaltung</h3>
                <InfoHint
                  title="Buchungspositionen"
                  content="Teile gemischte Belege (z. B. 19 % und 7 % Umsatzsteuer) auf mehrere Positionen auf. Die Summen werden automatisch berechnet."
                />
              </div>
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  setItems((prev) => [
                    ...prev,
                    {
                      key: makeKey(),
                      category: "Bürobedarf",
                      accountCode:
                        chartOfAccounts === "SKR03" ? "4930" : "6815",
                      description: "",
                      amount: "",
                      taxRate: "1900",
                    },
                  ])
                }
              >
                <PlusIcon className="size-4" />
                Position hinzufügen
              </Button>
            </div>

            <div className="space-y-3">
              {items.map((row, idx) => (
                <div
                  key={row.key}
                  className="rounded-xl border bg-muted/20 p-3.5"
                >
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1.6fr_1fr_115px_auto]">
                    <div className="space-y-1.5">
                      <Label className="text-xs text-muted-foreground">
                        Kategorie ({chartOfAccounts})
                      </Label>
                      <button
                        type="button"
                        onClick={() => setPickerRowKey(row.key)}
                        className={cn(
                          inputVariants({ size: "base" }),
                          "flex w-full cursor-pointer items-center justify-between gap-2 text-left"
                        )}
                      >
                        <span className="flex min-w-0 items-center gap-2 truncate">
                          {row.accountCode && (
                            <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                              {row.accountCode}
                            </span>
                          )}
                          <span className="truncate">{row.category}</span>
                        </span>
                        <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" />
                      </button>
                    </div>

                    <div className="space-y-1.5">
                      <Label className="text-xs text-muted-foreground">
                        Betrag EUR (
                        {amountMode === "gross" ? "Brutto" : "Netto"})
                      </Label>
                      <Input
                        className="text-right tabular-nums"
                        value={row.amount}
                        onChange={(e) =>
                          setItems((prev) =>
                            prev.map((it) =>
                              it.key === row.key
                                ? { ...it, amount: e.target.value }
                                : it
                            )
                          )
                        }
                        placeholder="0,00"
                      />
                    </div>

                    <div className="space-y-1.5">
                      <Label className="text-xs text-muted-foreground">
                        Umsatzsteuer
                      </Label>
                      <Select
                        value={row.taxRate}
                        onValueChange={(v) => {
                          if (!v) return
                          setItems((prev) =>
                            prev.map((it) =>
                              it.key === row.key ? { ...it, taxRate: v } : it
                            )
                          )
                        }}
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
                    </div>

                    <div className="flex items-end">
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        disabled={items.length <= 1}
                        aria-label={`Position ${idx + 1} entfernen`}
                        onClick={() =>
                          setItems((prev) =>
                            prev.filter((it) => it.key !== row.key)
                          )
                        }
                      >
                        <Trash2Icon className="size-4 text-muted-foreground" />
                      </Button>
                    </div>
                  </div>

                  <div className="mt-2.5">
                    <Input
                      value={row.description}
                      onChange={(e) =>
                        setItems((prev) =>
                          prev.map((it) =>
                            it.key === row.key
                              ? { ...it, description: e.target.value }
                              : it
                          )
                        )
                      }
                      placeholder="Positionsbeschreibung (optional)"
                    />
                  </div>
                </div>
              ))}
            </div>

            {/* Gesamtbox */}
            <div className="mt-4 rounded-xl border bg-muted/30 px-4 py-3">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Netto gesamt</span>
                <span className="tabular-nums">
                  {formatCents(computed.totalNet)}
                </span>
              </div>
              <div className="mt-1 flex items-center justify-between text-xs text-muted-foreground">
                <span>Umsatzsteuer</span>
                <span className="tabular-nums">
                  {formatCents(computed.totalTax)}
                </span>
              </div>
              <div className="mt-2 flex items-center justify-between border-t pt-2 text-base font-semibold">
                <span className="flex items-center gap-1.5">
                  Gesamt
                  <InfoHint
                    title="Belegsumme"
                    content="Bruttogesamtbetrag inklusive aller ausgewiesenen Umsatzsteuersätze."
                  />
                </span>
                <span className="tabular-nums">
                  {formatCents(computed.totalGross)}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
      <CategoryPickerDialog
        open={pickerRowKey !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPickerRowKey(null)
        }}
        chart={chartOfAccounts}
        voucherType={voucherType}
        currentCategory={items.find((r) => r.key === pickerRowKey)?.category}
        onSelect={(cat, code) => {
          if (!pickerRowKey) return
          setItems((prev) =>
            prev.map((it) =>
              it.key === pickerRowKey
                ? {
                    ...it,
                    category: cat.name,
                    accountCode: code,
                    taxRate: String(cat.defaultTaxRate),
                  }
                : it
            )
          )
        }}
      />
    </>
  )
}
