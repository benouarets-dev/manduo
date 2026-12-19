"use client"

import { useUnsavedGuard } from "@/components/unsaved-guard"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import * as React from "react"
import { toast } from "sonner"

import { CategoryPickerDialog } from "@/components/billing/category-picker-dialog"
import {
  listUnmatchedBankTransactions,
  matchBankTransaction,
} from "@/components/billing/bank-actions"
import {
  findDunningCandidates,
  recordExpenseDunning,
  saveExpenseStudio,
} from "@/components/dashboard/actions"
import type {
  BankTransaction,
  CostCenter,
  DunningCandidate,
  Expense,
  PaymentAccount,
  ReceiptScanResult,
} from "@/lib/api"
import {
  findSKRCategory,
  skrCodeFor,
  type SKRChart,
} from "@/lib/skr-categories"

import { ExpenseBookingItems } from "./expense-studio/expense-booking-items"
import { ExpenseDetailsFields } from "./expense-studio/expense-details-fields"
import {
  DunningHistory,
  DunningMatchPanel,
  type DetectedDunning,
} from "./expense-studio/expense-dunning-panel"
import {
  centsToInput,
  computeExpenseTotals,
  initialDraftItems,
  makeKey,
  PAID_PRIVATELY,
  sourceLabel,
  todayISO,
  type DraftItem,
} from "./expense-studio/expense-helpers"
import { ExpenseReceiptPanel } from "./expense-studio/expense-receipt-panel"
import { ExpenseStudioHeader } from "./expense-studio/expense-studio-header"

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
  const unsaved = useUnsavedGuard()
  return (
    <DialogPrimitive.Root
      open={props.open}
      onOpenChange={unsaved.guard(props.onOpenChange)}
    >
      {unsaved.prompt}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup
          {...unsaved.track}
          className="fixed inset-2 z-50 flex flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none sm:inset-4 md:inset-5"
        >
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
  const [paidOn, setPaidOn] = React.useState(expense?.paidOn ?? "")
  const [discountPercent, setDiscountPercent] = React.useState(
    expense?.discountRate ? percentText(expense.discountRate) : ""
  )
  const [discountUntil, setDiscountUntil] = React.useState(
    expense?.discountUntil ?? ""
  )
  const [dunning, setDunning] = React.useState<DetectedDunning | null>(null)
  const [dunningCandidates, setDunningCandidates] = React.useState<
    DunningCandidate[]
  >([])
  const [dunningLoading, setDunningLoading] = React.useState(false)
  const [assigning, setAssigning] = React.useState(false)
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
  const [scanning, setScanning] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)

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
        if (data.discountRate) {
          setDiscountPercent(percentText(data.discountRate))
          setDiscountUntil(data.discountUntil ?? "")
        }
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
        if (data.paymentTermDays && data.dueDate) {
          toast.info(
            `Fälligkeit aus dem Zahlungsziel (${data.paymentTermDays} Tage) berechnet.`
          )
        }
        if (data.documentKind === "dunning") {
          const detected: DetectedDunning = {
            level: data.dunningLevel || 1,
            dunningDate: data.expenseDate || todayISO(),
            dueDate: data.dueDate || "",
            feeCents: data.dunningFeeCents ?? 0,
            reference: data.dunnedReference || data.reference || "",
          }
          setDunning(detected)
          if (expense) {
            // Beim Bearbeiten gehört die Mahnung zu dieser Ausgabe.
            setDunningCandidates([{ expense, reasons: [] }])
          } else {
            setDunningLoading(true)
            setDunningCandidates(
              await findDunningCandidates({
                reference: detected.reference,
                vendor: data.vendor || "",
                amountCents: data.grossCents || 0,
                feeCents: detected.feeCents,
              })
            )
            setDunningLoading(false)
          }
        } else {
          setDunning(null)
        }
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
    [chartOfAccounts, expense]
  )

  async function assignDunning(targetId: string) {
    if (!dunning) return
    setAssigning(true)
    try {
      const fd = new FormData()
      fd.set(
        "payload",
        JSON.stringify({
          level: dunning.level,
          dunningDate: dunning.dunningDate,
          ...(dueDate && { dueDate }),
          feeCents: dunning.feeCents,
          reference: dunning.reference,
        })
      )
      if (file) fd.set("file", file, file.name)
      const res = await recordExpenseDunning(targetId, fd)
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        dunning.feeCents > 0
          ? "Mahnung zugeordnet, Gebühr als eigene Ausgabe gebucht."
          : "Mahnung zugeordnet."
      )
      const target = dunningCandidates.find((c) => c.expense.id === targetId)
      if (target) onSaved?.(target.expense)
      onOpenChange(false)
    } finally {
      setAssigning(false)
    }
  }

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

  const computed = React.useMemo(
    () => computeExpenseTotals(items, amountMode),
    [items, amountMode]
  )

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
            discountRate: percentToBasisPoints(discountPercent),
            discountUntil: discountUntil.trim() || null,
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
            ...(targetStatus === "paid" && paidOn && { paidOn }),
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
      <ExpenseStudioHeader
        isEdit={Boolean(expense)}
        voucherType={voucherType}
        scanning={scanning}
        saving={saving}
        onClose={() => onOpenChange(false)}
        onSubmit={handleSubmit}
      />

      {/* Split-Screen Inhalt */}
      <div className="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
        {/* Linke Spalte: Beleg-Upload & Vorschau + OCR-Scan */}
        <ExpenseReceiptPanel
          previewUrl={previewUrl}
          activeFilename={activeFilename}
          isImage={isImage}
          isPdf={isPdf}
          isXml={isXml}
          onFileSelected={handleFileSelected}
        />

        {/* Rechte Spalte: Belegdaten & Buchhaltungspositionen */}
        <div className="flex min-h-0 flex-col overflow-y-auto p-6">
          {dunning && (
            <DunningMatchPanel
              detected={dunning}
              candidates={dunningCandidates}
              loading={dunningLoading}
              busy={assigning}
              onAssign={(id) => void assignDunning(id)}
              onDismiss={() => setDunning(null)}
            />
          )}
          {expense && expense.dunningLevel > 0 && (
            <DunningHistory expenseId={expense.id} />
          )}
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
          <ExpenseDetailsFields
            voucherType={voucherType}
            reference={reference}
            onReferenceChange={setReference}
            expenseDate={expenseDate}
            onExpenseDateChange={setExpenseDate}
            paidOn={paidOn}
            onPaidOnChange={setPaidOn}
            paidOnEstimated={Boolean(expense?.paidOnEstimated)}
            vendor={vendor}
            onVendorChange={setVendor}
            vendorSuggestions={vendorSuggestions}
            deliveryDate={deliveryDate}
            onDeliveryDateChange={setDeliveryDate}
            title={title}
            onTitleChange={setTitle}
            dueDate={dueDate}
            onDueDateChange={setDueDate}
            discountPercent={discountPercent}
            onDiscountPercentChange={setDiscountPercent}
            discountUntil={discountUntil}
            onDiscountUntilChange={setDiscountUntil}
            costCenters={costCenters}
            costCenterId={costCenterId}
            onCostCenterIdChange={setCostCenterId}
            paymentAccounts={paymentAccounts}
            paymentAccountId={paymentAccountId}
            onPaymentAccountIdChange={setPaymentAccountId}
            tagsText={tagsText}
            onTagsTextChange={setTagsText}
            note={note}
            onNoteChange={setNote}
            paidPrivately={paidPrivately}
            linkedPayment={linkedPayment}
            onPaymentChoiceChange={setPaymentChoice}
            paymentCandidates={paymentCandidates}
          />

          {/* Buchhaltung / Positionen */}
          <ExpenseBookingItems
            items={items}
            setItems={setItems}
            chartOfAccounts={chartOfAccounts}
            amountMode={amountMode}
            onPickCategory={setPickerRowKey}
            computed={computed}
          />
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

/** Basispunkte als deutsche Prozentzahl („2“, „2,5“). */
function percentText(bp: number) {
  return (bp / 100).toLocaleString("de-DE", { maximumFractionDigits: 2 })
}

/** „2“, „2,5“ oder „2.5“ in Basispunkte; ungültig oder leer heißt 0. */
function percentToBasisPoints(text: string) {
  const n = Number.parseFloat(text.replace(",", ".").trim())
  if (!Number.isFinite(n) || n <= 0) return 0
  return Math.round(n * 100)
}
