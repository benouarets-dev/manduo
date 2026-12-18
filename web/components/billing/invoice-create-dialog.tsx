"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  AlertTriangleIcon,
  ArrowDownIcon,
  ArrowUpIcon,
  FileDownIcon,
  GripVerticalIcon,
  LockIcon,
  PackageIcon,
  PencilIcon,
  PlusIcon,
  ReceiptTextIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { DateInput } from "@/components/ui/date-input"
import { createNativeInvoice, updateNativeInvoice } from "./actions"
import { ActionForm } from "@/components/action-form"
import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import type {
  PreviewCustomer,
  PreviewTaxRegime,
} from "@/components/billing/document-live-preview"
import {
  DocumentStudioDialog,
  StudioToolbarToggle,
  type StudioInfoTopic,
} from "@/components/documents/document-studio-dialog"
import {
  formatDocumentQty,
  formatEUR,
  HeaderSenderControls,
  InventoryArticlePicker,
  paginateDocumentRows,
  paperInputClass,
  PositionEditDialog,
  PaperPositionDiscount,
  reorderList,
  SearchableCombobox,
  SegmentedSwitch,
  StudioField,
  studioInputClass,
  StudioSection,
  StudioSidebarTabs,
  SwitchRow,
} from "@/components/documents/studio-controls"
import { IconTip } from "@/components/icon-tip"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import type {
  Article,
  Branding,
  Invoice,
  Member,
  Quote,
  SignedAgreement,
  TaxSettings,
} from "@/lib/api"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import { formatDate, todayISO } from "@/lib/dates"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import {
  centsToInput,
  formatCents,
  milliToInput,
  parseDecimal,
} from "@/lib/money"
import { OptionSelect } from "@/components/ui/option-select"

export type CreatableInvoiceType =
  "invoice" | "advance" | "partial" | "installment" | "final" | "credit_note"

export const INVOICE_TYPE_META: Record<
  CreatableInvoiceType,
  {
    label: string
    heading: string
    description: string
    supportsDraft: boolean
  }
> = {
  invoice: {
    label: "Standardrechnung",
    heading: "Rechnung",
    description: "Reguläre Rechnung für Leistungen und Artikel",
    supportsDraft: true,
  },
  advance: {
    label: "Abschlagsrechnung",
    heading: "Abschlagsrechnung",
    description: "Anzahlung / Abschlag vor Endabnahme",
    supportsDraft: true,
  },
  partial: {
    label: "Teilrechnung",
    heading: "Teilrechnung",
    description: "Abrechnung einer abgeschlossenen Teilleistung",
    supportsDraft: true,
  },
  installment: {
    label: "Ratenrechnung",
    heading: "Ratenrechnung",
    description: "Planmäßige Teilrate / Ratenzahlung",
    supportsDraft: true,
  },
  final: {
    label: "Schlussrechnung",
    heading: "Schlussrechnung",
    description: "Endabrechnung mit Anrechnung bisheriger Abschläge",
    supportsDraft: false,
  },
  credit_note: {
    label: "Gutschrift",
    heading: "Gutschrift",
    description: "Rechnungskorrektur mit eigenem Nummernkreis (GS)",
    supportsDraft: false,
  },
}

function addDaysISO(iso: string, days: number): string {
  const parts = iso.split("-").map(Number)
  if (parts.length !== 3 || parts.some((n) => Number.isNaN(n))) return iso
  const d = new Date(Date.UTC(parts[0], parts[1] - 1, parts[2] + days))
  const y = d.getUTCFullYear()
  const m = String(d.getUTCMonth() + 1).padStart(2, "0")
  const day = String(d.getUTCDate()).padStart(2, "0")
  return `${y}-${m}-${day}`
}

function diffDaysISO(fromISO: string, toISO: string): number | null {
  const a = fromISO.split("-").map(Number)
  const b = toISO.split("-").map(Number)
  if (
    a.length !== 3 ||
    b.length !== 3 ||
    a.some((n) => Number.isNaN(n)) ||
    b.some((n) => Number.isNaN(n))
  ) {
    return null
  }
  const fromMs = Date.UTC(a[0], a[1] - 1, a[2])
  const toMs = Date.UTC(b[0], b[1] - 1, b[2])
  return Math.round((toMs - fromMs) / 86_400_000)
}

const PAYMENT_TERM_PRESETS = [
  { days: 0, label: "Sofort" },
  { days: 7, label: "7 Tage" },
  { days: 14, label: "14 Tage" },
  { days: 30, label: "30 Tage" },
  { days: 60, label: "60 Tage" },
] as const

function paymentTermsTextForDays(days: number): string {
  if (days <= 0) {
    return "Zahlungsbedingungen: Zahlung sofort nach Rechnungseingang ohne Abzüge."
  }
  if (days === 1) {
    return "Zahlungsbedingungen: Zahlung innerhalb von 1 Tag ab Rechnungseingang ohne Abzüge."
  }
  return `Zahlungsbedingungen: Zahlung innerhalb von ${days} Tagen ab Rechnungseingang ohne Abzüge.`
}

function isAutoPaymentTermsText(text: string): boolean {
  const trimmed = text.trim()
  if (!trimmed) return true
  return /^Zahlungsbedingungen:\s*Zahlung (sofort nach Rechnungseingang|innerhalb von \d+ Tagen? ab Rechnungseingang) ohne Abzüge\.$/i.test(
    trimmed
  )
}

function divRound(n: bigint, d: bigint) {
  return (n + d / 2n) / d
}

type StudioInvoiceRow = {
  rowKey: string
  articleId: string
  articleNumber?: string
  description: string
  quantity: string
  unit: string
  price: string
  discountMode: "eur" | "percent"
  discountValue: string
  taxRate: number
}

function makeRowKey(seed?: string): string {
  return `${seed ?? "row"}-${Math.random().toString(36).slice(2, 9)}`
}

/**
 * Full-Page Rechnungs-Studio (wie die Einstellungen):
 * - Links: Rechnungsart, Kunde, optionales Bezugsangebot, Belegdaten, Zahlungsziel & Zahlungsbedingungen,
 *   unbegrenzte Inventar-Positionen mit wählbarer Einheit (pauschal, Stk, Std, …), Rabatt (€/%) & DnD.
 * - Rechts: Referenzgetreues DIN-5008-A4-Dokument mit EUR-Preisen, bündiger Positionsnummern-Spalte,
 *   Rabatt-Ausweis, Zahlungsbedingungen und hover-only Interaktionen.
 */
export function InvoiceCreateDialog({
  customers,
  articles = [],
  quotes = [],
  existingInvoices = [],
  members = [],
  taxSettings,
  branding,
  ourRef,
  nextInvoiceNumber,
  nextCreditNoteNumber,
  signedAgreements = [],
  invoice,
  initialType = "invoice",
  openControlled,
  onOpenControlledChange,
  hideTrigger = false,
}: {
  customers: PreviewCustomer[]
  articles?: Article[]
  quotes?: Quote[]
  existingInvoices?: Invoice[]
  members?: Member[]
  taxSettings?: TaxSettings | null
  branding?: Branding | null
  ourRef?: string | null
  nextInvoiceNumber?: string | null
  nextCreditNoteNumber?: string | null
  signedAgreements?: SignedAgreement[]
  /** Vorhandener Rechnungsentwurf (nur wenn status === "draft"). */
  invoice?: Invoice
  initialType?: CreatableInvoiceType
  openControlled?: boolean
  onOpenControlledChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const isEdit = Boolean(invoice)
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(false)
  const open = openControlled ?? uncontrolledOpen
  const setOpen = (next: boolean) => {
    if (onOpenControlledChange) onOpenControlledChange(next)
    else setUncontrolledOpen(next)
  }

  const isSmallBusiness = taxSettings?.taxRegime === "small_business"
  const profile = taxSettings?.profile ?? null

  const resolvedInitialType: CreatableInvoiceType =
    invoice?.type === "advance" ||
    invoice?.type === "partial" ||
    invoice?.type === "installment" ||
    invoice?.type === "final" ||
    invoice?.type === "credit_note"
      ? invoice.type
      : initialType

  const [invoiceType, setInvoiceType] =
    React.useState<CreatableInvoiceType>(resolvedInitialType)
  const [customerId, setCustomerId] = React.useState(
    invoice?.customerId ?? customers[0]?.id ?? ""
  )
  const [quoteId, setQuoteId] = React.useState(invoice?.quoteId ?? "")
  const [quoteNumber, setQuoteNumber] = React.useState(
    invoice?.quoteNumber ?? ""
  )
  const [externalReference, setExternalReference] = React.useState(
    invoice?.externalReference ?? ""
  )
  const [title, setTitle] = React.useState(invoice?.title ?? "")
  const initialDate = invoice?.date ?? todayISO()
  const initialDueDate = invoice?.dueDate ?? addDaysISO(initialDate, 14)
  const initialPaymentDays = diffDaysISO(initialDate, initialDueDate)
  const [date, setDate] = React.useState(initialDate)
  const [dueDate, setDueDate] = React.useState(initialDueDate)
  const [paymentDaysInput, setPaymentDaysInput] = React.useState(() =>
    initialPaymentDays !== null ? String(Math.max(0, initialPaymentDays)) : "14"
  )
  const [paymentTerms, setPaymentTerms] = React.useState(
    () =>
      invoice?.paymentTerms ||
      paymentTermsTextForDays(
        initialPaymentDays !== null ? Math.max(0, initialPaymentDays) : 14
      )
  )
  const [serviceDate, setServiceDate] = React.useState(
    () => invoice?.serviceDate ?? ""
  )
  const [installmentAgreementId, setInstallmentAgreementId] = React.useState(
    () => invoice?.installmentAgreementId ?? ""
  )
  const [advanceReceivedOn, setAdvanceReceivedOn] = React.useState(
    invoice?.advanceReceivedOn ?? ""
  )
  const [selectedAdvanceIds, setSelectedAdvanceIds] = React.useState<string[]>(
    []
  )
  const [constructionWork, setConstructionWork] = React.useState(false)
  const [exemptionCertNumber, setExemptionCertNumber] = React.useState("")
  const [exemptionValidUntil, setExemptionValidUntil] = React.useState("")
  const [referenceInvoiceId, setReferenceInvoiceId] = React.useState("")

  const [saveMode, setSaveMode] = React.useState<"draft" | "issue">("draft")
  const [b2bOverride, setB2bOverride] = React.useState<
    "standard" | "reverse_charge" | "eu_b2b"
  >(
    invoice?.taxRegime === "reverse_charge" || invoice?.taxRegime === "eu_b2b"
      ? invoice.taxRegime
      : "standard"
  )

  // Kopfzeile & Absender
  const [senderName, setSenderName] = React.useState(
    profile?.contact || branding?.ownerName || ""
  )
  const [activeOurRef, setActiveOurRef] = React.useState(ourRef ?? "")
  const defaultSenderLine = [
    profile?.name,
    profile?.street,
    [profile?.postalCode, profile?.city].filter(Boolean).join(" "),
  ]
    .filter(Boolean)
    .join(", ")
  const [senderLine, setSenderLine] = React.useState(
    branding?.senderLine || defaultSenderLine
  )
  const [showLogo, setShowLogo] = React.useState(true)
  const [showFoldMarks, setShowFoldMarks] = React.useState(
    branding?.showFoldMarks ?? true
  )
  const [showEnvelopeWindow, setShowEnvelopeWindow] = React.useState(false)

  // Drag & Drop State für Positionen
  const [dragIndex, setDragIndex] = React.useState<number | null>(null)
  const [dragOverIndex, setDragOverIndex] = React.useState<number | null>(null)

  const senderLinePresets: { label: string; value: string }[] = []
  if (defaultSenderLine) {
    senderLinePresets.push({
      label: "Vollständige Firmenanschrift",
      value: defaultSenderLine,
    })
  }
  if (branding?.senderLine && branding.senderLine !== defaultSenderLine) {
    senderLinePresets.push({
      label: "Branding-Absenderzeile",
      value: branding.senderLine,
    })
  }
  if (profile?.name && profile.city) {
    senderLinePresets.push({
      label: "Kurzform (Firma, Ort)",
      value: `${profile.name}, ${profile.city}`,
    })
  }

  const [items, setItems] = React.useState<StudioInvoiceRow[]>(() => {
    if (invoice?.items && invoice.items.length > 0) {
      return invoice.items.map((it, i) => {
        const matched = articles.find(
          (a) => a.id === it.articleId || a.name === it.name
        )
        const hasPct = (it.discountPercent ?? 0) > 0
        const hasCents = (it.discountCents ?? 0) > 0
        return {
          rowKey: makeRowKey(`init-${i}`),
          articleId: it.articleId || matched?.id || "",
          articleNumber: matched?.number,
          description: it.text ? `${it.name}\n${it.text}` : it.name,
          quantity: milliToInput(it.quantityMilli),
          unit: it.unit,
          price: centsToInput(it.priceCents),
          discountMode: hasPct ? "percent" : "eur",
          discountValue: hasPct
            ? centsToInput(it.discountPercent ?? 0)
            : hasCents
              ? centsToInput(it.discountCents ?? 0)
              : "",
          taxRate: isSmallBusiness ? 0 : it.taxRate,
        }
      })
    }
    return []
  })

  const discountId = React.useId()
  const [invoiceDiscount, setInvoiceDiscount] = React.useState(() => {
    const cents = invoice?.items.reduce(
      (sum, item) => sum + (item.invoiceDiscountCents ?? 0),
      0
    )
    return cents ? centsToInput(cents) : ""
  })

  const selectedCustomer = React.useMemo(
    () => customers.find((c) => c.id === customerId) ?? null,
    [customers, customerId]
  )
  const canUseB2BSpecial =
    !isSmallBusiness && selectedCustomer?.kind === "organization"
  const effectiveRegime: PreviewTaxRegime = isSmallBusiness
    ? "small_business"
    : canUseB2BSpecial
      ? b2bOverride
      : "standard"
  const taxLockedToZero = effectiveRegime !== "standard"

  const typeMeta = INVOICE_TYPE_META[invoiceType]
  const supportsDraft = typeMeta.supportsDraft

  const calculatedPaymentDays = React.useMemo(() => {
    if (!date || !dueDate) return null
    const diff = diffDaysISO(date, dueDate)
    return diff !== null ? Math.max(0, diff) : null
  }, [date, dueDate])

  const applyPaymentDays = (days: number) => {
    const cleanDays = Math.max(0, Math.min(3650, Math.round(days)))
    setPaymentDaysInput(String(cleanDays))
    setDueDate(addDaysISO(date || todayISO(), cleanDays))
    setPaymentTerms(paymentTermsTextForDays(cleanDays))
  }

  const handleCustomDaysChange = (raw: string) => {
    setPaymentDaysInput(raw)
    if (raw.trim() === "") return
    const parsed = Number.parseInt(raw, 10)
    if (!Number.isFinite(parsed) || parsed < 0) return
    const clamped = Math.min(3650, parsed)
    setDueDate(addDaysISO(date || todayISO(), clamped))
    if (isAutoPaymentTermsText(paymentTerms)) {
      setPaymentTerms(paymentTermsTextForDays(clamped))
    }
  }

  const handleDueDateChange = (nextDue: string) => {
    setDueDate(nextDue)
    if (!nextDue) {
      setPaymentDaysInput("")
      return
    }
    const diff = diffDaysISO(date || todayISO(), nextDue)
    if (diff !== null) {
      const clamped = Math.max(0, diff)
      setPaymentDaysInput(String(clamped))
      if (isAutoPaymentTermsText(paymentTerms)) {
        setPaymentTerms(paymentTermsTextForDays(clamped))
      }
    }
  }

  const sortedQuotes = React.useMemo(() => {
    return [...quotes].sort((a, b) => {
      const aMatch = a.customerId === customerId ? 0 : 1
      const bMatch = b.customerId === customerId ? 0 : 1
      if (aMatch !== bMatch) return aMatch - bMatch
      return (b.number || "").localeCompare(a.number || "", "de")
    })
  }, [quotes, customerId])

  const selectedQuote = React.useMemo(
    () => quotes.find((q) => q.id === quoteId) ?? null,
    [quotes, quoteId]
  )

  const customerSignedAgreements = React.useMemo(
    () => signedAgreements.filter((ag) => ag.customerId === customerId),
    [signedAgreements, customerId]
  )

  const selectedAgreement = React.useMemo(
    () =>
      customerSignedAgreements.find((ag) => ag.id === installmentAgreementId) ??
      null,
    [customerSignedAgreements, installmentAgreementId]
  )

  const missingInstallmentAgreement =
    invoiceType === "installment" && !installmentAgreementId

  const customerAdvances = React.useMemo(
    () =>
      existingInvoices.filter(
        (inv) =>
          inv.customerId === customerId &&
          inv.issuer === "manduo" &&
          inv.type === "advance" &&
          inv.status !== "cancelled" &&
          inv.status !== "draft"
      ),
    [existingInvoices, customerId]
  )

  const customerRefInvoices = React.useMemo(
    () =>
      existingInvoices.filter(
        (inv) =>
          inv.customerId === customerId &&
          inv.issuer === "manduo" &&
          inv.type !== "cancellation" &&
          inv.type !== "credit_note" &&
          inv.status !== "draft"
      ),
    [existingInvoices, customerId]
  )

  const addArticle = (article: Article) => {
    const desc = article.description
      ? `${article.name}\n${article.description}`
      : article.name
    setItems((prev) => [
      ...prev,
      {
        rowKey: makeRowKey(article.id),
        articleId: article.id,
        articleNumber: article.number,
        description: desc,
        quantity: "1",
        unit: article.unit || "Stk",
        price: centsToInput(article.priceCents),
        discountMode: "eur",
        discountValue: "",
        taxRate: taxLockedToZero ? 0 : article.taxRate,
      },
    ])
  }

  const importQuoteItems = (quote: Quote) => {
    const imported: StudioInvoiceRow[] = []
    for (const qItem of quote.items ?? []) {
      if (qItem.optional) continue
      const matched = articles.find(
        (a) =>
          !a.archivedAt &&
          (a.id === qItem.articleId || qItem.description.startsWith(a.name))
      )
      if (!matched) continue
      imported.push({
        rowKey: makeRowKey(matched.id),
        articleId: matched.id,
        articleNumber: matched.number,
        description: qItem.description,
        quantity: milliToInput(qItem.quantityMilli),
        unit: qItem.unit || matched.unit || "Stk",
        price: centsToInput(qItem.priceCents),
        discountMode: qItem.discountPercent ? "percent" : "eur",
        discountValue:
          qItem.discountPercent || qItem.discountCents
            ? centsToInput(qItem.discountPercent || qItem.discountCents || 0)
            : "",
        taxRate: taxLockedToZero ? 0 : qItem.taxRate,
      })
    }
    if (imported.length > 0) {
      setItems(imported)
      if (
        imported.length === quote.items.filter((item) => !item.optional).length
      ) {
        setInvoiceDiscount(
          quote.discountCents ? centsToInput(quote.discountCents) : ""
        )
      }
    }
    if (!title && quote.title) {
      setTitle(quote.title)
    }
  }

  const updateRow = (index: number, patch: Partial<StudioInvoiceRow>) => {
    setItems((prev) =>
      prev.map((row, i) => (i === index ? { ...row, ...patch } : row))
    )
  }

  const removeRow = (index: number) => {
    setItems((prev) => prev.filter((_, i) => i !== index))
  }

  const moveRow = (fromIdx: number, toIdx: number) => {
    setItems((prev) => reorderList(prev, fromIdx, toIdx))
  }

  const parsedRows = items.map((item) => {
    const qtyMilli = Math.max(0, parseDecimal(item.quantity || "0", 3) ?? 0)
    const price = Math.max(0, parseDecimal(item.price || "0", 2) ?? 0)
    const baseLineNet = Number(
      divRound(BigInt(qtyMilli) * BigInt(price), 1000n)
    )
    const rawDisc = parseDecimal(item.discountValue || "0", 2) ?? 0
    let discountCents = 0
    let discountPercent = 0
    if (rawDisc > 0) {
      if (item.discountMode === "percent") {
        discountPercent = Math.min(10000, rawDisc)
        discountCents = Number(
          divRound(BigInt(baseLineNet) * BigInt(discountPercent), 10_000n)
        )
      } else {
        discountCents = Math.min(baseLineNet, rawDisc)
      }
    }
    const lineNet = Math.max(0, baseLineNet - discountCents)
    const effectiveRate = taxLockedToZero ? 0 : item.taxRate
    const { title: firstLine, description: subtext } =
      splitItemTitleAndDescription(item.description)
    return {
      ...item,
      qtyMilli,
      firstLine,
      subtext,
      priceCents: price,
      discountCents,
      discountPercent,
      lineNet,
      effectiveRate,
    }
  })

  const subtotal = parsedRows.reduce((acc, row) => acc + row.lineNet, 0)
  const parsedInvoiceDiscount = parseDecimal(invoiceDiscount || "0", 2)
  const invalidInvoiceDiscount =
    parsedInvoiceDiscount === null ||
    parsedInvoiceDiscount < 0 ||
    parsedInvoiceDiscount > subtotal
  const invoiceDiscountCents = invalidInvoiceDiscount
    ? 0
    : parsedInvoiceDiscount
  const totalNet = subtotal - invoiceDiscountCents
  const rateTotals = new Map<number, number>()
  for (const row of parsedRows) {
    rateTotals.set(
      row.effectiveRate,
      (rateTotals.get(row.effectiveRate) ?? 0) + row.lineNet
    )
  }
  if (invoiceDiscountCents > 0) {
    let cumulativeNet = 0n
    let allocatedDiscount = 0
    for (const rate of [0, 700, 1900]) {
      const base = rateTotals.get(rate) ?? 0
      cumulativeNet += BigInt(base)
      const nextDiscount = Number(
        divRound(cumulativeNet * BigInt(invoiceDiscountCents), BigInt(subtotal))
      )
      rateTotals.set(rate, base - (nextDiscount - allocatedDiscount))
      allocatedDiscount = nextDiscount
    }
  }
  let totalTax = 0
  const taxBreakdown: { rate: number; baseCents: number; taxCents: number }[] =
    []
  for (const [rate, baseCents] of Array.from(rateTotals.entries()).sort(
    (a, b) => b[0] - a[0]
  )) {
    const taxCents = Number(divRound(BigInt(baseCents) * BigInt(rate), 10_000n))
    totalTax += taxCents
    if (rate > 0) taxBreakdown.push({ rate, baseCents, taxCents })
  }
  const totalGross = totalNet + totalTax

  const deductedAdvancesGross =
    invoiceType === "final"
      ? customerAdvances
          .filter((a) => selectedAdvanceIds.includes(a.id))
          .reduce((acc, a) => acc + a.grossCents, 0)
      : 0

  const sb = taxSettings?.smallBusinessStatus ?? null
  const wouldExceedSmallBusiness =
    isSmallBusiness &&
    sb !== null &&
    (sb.priorYearExceeded ||
      sb.currentYearNetCents + totalNet > sb.currentYearLimitCents)

  const legalNote =
    effectiveRegime === "small_business"
      ? smallBusinessTaxNote
      : effectiveRegime === "reverse_charge"
        ? "Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG)."
        : effectiveRegime === "eu_b2b"
          ? "Steuerfreie innergemeinschaftliche Leistung (EU-B2B, Reverse Charge)."
          : null

  const serializedItems = JSON.stringify(
    parsedRows.map((it) => ({
      articleId: it.articleId,
      description: it.description,
      quantity: it.quantity,
      unit: it.unit,
      price: it.price,
      discountCents: it.discountCents,
      discountPercent: it.discountPercent,
      taxRate: taxLockedToZero ? 0 : it.taxRate,
    }))
  )

  const action = invoice
    ? updateNativeInvoice.bind(null, invoice.id)
    : createNativeInvoice

  const effectiveQuoteDisplay =
    quoteNumber || selectedQuote?.number || (selectedQuote ? "Entwurf" : "")

  const suggestedNumber =
    invoiceType === "credit_note"
      ? nextCreditNoteNumber || `GS-${todayISO().slice(0, 4)}-0001`
      : nextInvoiceNumber || `RE-${todayISO().slice(0, 4)}-0001`
  const [numberOverride, setNumberOverride] = React.useState(
    invoice?.numberOverride ?? null
  )
  const numberLabel =
    invoiceType === "credit_note" ? "Gutschriftnummer" : "Rechnungsnummer"
  const displayNumber = numberOverride?.trim() || suggestedNumber

  const metaRows = [
    {
      label: invoiceType === "credit_note" ? "Gutschrift-Nr." : "Rechnungs-Nr.",
      value: displayNumber,
    },
    {
      label:
        invoiceType === "credit_note" ? "Gutschriftdatum" : "Rechnungsdatum",
      value: formatDate(date || todayISO()),
    },
    ...(dueDate && invoiceType !== "credit_note"
      ? [{ label: "Fällig am", value: formatDate(dueDate) }]
      : []),
    ...(serviceDate
      ? [{ label: "Lieferdatum", value: formatDate(serviceDate) }]
      : []),
    ...(invoiceType === "advance" && advanceReceivedOn
      ? [{ label: "Vereinnahmt am", value: formatDate(advanceReceivedOn) }]
      : []),
    ...(effectiveQuoteDisplay
      ? [{ label: "Angebots-Nr.", value: effectiveQuoteDisplay }]
      : []),
    ...(externalReference.trim()
      ? [{ label: "Ihre Referenz", value: externalReference.trim() }]
      : []),
    ...(invoiceType === "installment" && selectedAgreement
      ? [{ label: "Ratenvereinbarung", value: selectedAgreement.title }]
      : []),
    ...(senderName
      ? [{ label: "Ihr Ansprechpartner", value: senderName }]
      : []),
    ...(activeOurRef ? [{ label: "Unser Zeichen", value: activeOurRef }] : []),
  ]

  const trigger = hideTrigger ? null : isEdit ? (
    <IconTip label="Rechnungsentwurf bearbeiten">
      <DialogPrimitive.Trigger
        render={<Button variant="ghost" size="icon-sm" type="button" />}
      >
        <PencilIcon />
      </DialogPrimitive.Trigger>
    </IconTip>
  ) : (
    <DialogPrimitive.Trigger render={<Button type="button" />}>
      <PlusIcon />
      Neue Rechnung
    </DialogPrimitive.Trigger>
  )

  const submitLabel = isEdit
    ? "Entwurf speichern"
    : !supportsDraft
      ? `${typeMeta.heading} verbindlich ausstellen`
      : saveMode === "draft"
        ? `${typeMeta.heading} als Entwurf speichern`
        : `${typeMeta.heading} verbindlich ausstellen`

  const formId = React.useId()
  const [agreementConfirmationOpen, setAgreementConfirmationOpen] =
    React.useState(false)
  const confirmedWithoutAgreement = React.useRef(false)
  const [sidebarTab, setSidebarTab] = React.useState<
    "general" | "items" | "sender"
  >("general")
  const [editingPositionIdx, setEditingPositionIdx] = React.useState<
    number | null
  >(null)

  const invoiceInfoTopics: StudioInfoTopic[] = [
    {
      title: "Welche Rechnungsart brauche ich?",
      body: "Standardrechnung für normale Leistungen/Waren. Abschlagsrechnung für eine Anzahlung vor Fertigstellung. Teilrechnung für einen fertiggestellten Abschnitt. Ratenrechnung für vereinbarte Teilbeträge. Schlussrechnung rechnet am Ende bisherige Abschläge an. Gutschrift korrigiert Beträge zugunsten des Kunden.",
    },
    {
      title: "Entwurf vs. Direkt ausstellen",
      body: "Ein Entwurf ist nur für dich sichtbar, hat noch keine offizielle Rechnungsnummer und kann jederzeit geändert werden. Beim verbindlichen Ausstellen vergibt Manduo automatisch die nächste Rechnungsnummer, erzeugt das ZUGFeRD-PDF und sperrt die Rechnung rechtssicher gegen Änderungen.",
    },
    {
      title: "Ist ein Lieferdatum Pflicht?",
      body: "Nein, das Lieferdatum ist optional. Wenn du es leer lässt, wird kein Lieferdatum auf der Rechnung angedruckt. Trägst du ein Datum ein, erscheint es automatisch im rechten Kopfbereich.",
    },
    {
      title: "Wie verknüpfe ich eine Ratenvereinbarung?",
      body: "Du kannst eine unterschriebene Ratenvereinbarung des Kunden auswählen. Ohne Verknüpfung fragt Manduo vor dem Speichern oder Ausstellen nach deiner Bestätigung.",
    },
    {
      title: "Logo, Falzmarken & Fenster",
      body: "Über die Schalter in der Kopfzeile blendest du dein Firmenlogo, die Knick-Markierungen fürs Falten (DIN 5008) oder eine Hilfs-Box für das Sichtfenster eines Briefumschlags ein oder aus.",
    },
  ]

  const sidebar = (
    <ActionForm
      id={formId}
      action={action}
      onSuccess={() => setOpen(false)}
      onSubmit={(event) => {
        if (missingInstallmentAgreement && !confirmedWithoutAgreement.current) {
          event.preventDefault()
          setAgreementConfirmationOpen(true)
        }
      }}
      submit={submitLabel}
      className="flex min-h-0 flex-1 flex-col overflow-hidden"
      footer={<></>}
    >
      <input type="hidden" name="customerId" value={customerId} />
      <input type="hidden" name="type" value={invoiceType} />
      <input type="hidden" name="quoteId" value={quoteId} />
      <input type="hidden" name="quoteNumber" value={effectiveQuoteDisplay} />
      <input type="hidden" name="externalReference" value={externalReference} />
      <input type="hidden" name="paymentTerms" value={paymentTerms} />
      <input
        type="hidden"
        name="installmentAgreementId"
        value={installmentAgreementId}
      />
      <input type="hidden" name="title" value={title} />
      <input
        type="hidden"
        name="numberOverride"
        value={numberOverride?.trim() ?? ""}
      />
      <input type="hidden" name="date" value={date || todayISO()} />
      <input type="hidden" name="dueDate" value={dueDate} />
      <input type="hidden" name="serviceDate" value={serviceDate} />
      <input type="hidden" name="advanceReceivedOn" value={advanceReceivedOn} />
      <input type="hidden" name="taxRegime" value={effectiveRegime} />
      <input type="hidden" name="items" value={serializedItems} />
      <input type="hidden" name="invoiceDiscount" value={invoiceDiscount} />
      <input
        type="hidden"
        name="advanceInvoiceIds"
        value={JSON.stringify(selectedAdvanceIds)}
      />
      <input
        type="hidden"
        name="constructionWork"
        value={constructionWork ? "true" : "false"}
      />
      <input
        type="hidden"
        name="exemptionCertNumber"
        value={exemptionCertNumber}
      />
      <input
        type="hidden"
        name="exemptionValidUntil"
        value={exemptionValidUntil}
      />
      <input
        type="hidden"
        name="referenceInvoiceId"
        value={referenceInvoiceId}
      />
      {!isEdit && (
        <input
          type="hidden"
          name="draft"
          value={supportsDraft && saveMode === "draft" ? "true" : "false"}
        />
      )}

      <StudioSidebarTabs
        value={sidebarTab}
        onChange={setSidebarTab}
        tabs={[
          { id: "general", label: "Allgemein" },
          { id: "items", label: "Positionen", badge: items.length },
          { id: "sender", label: "Absender" },
        ]}
      />

      <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
        {sidebarTab === "general" && (
          <>
            <StudioSection title="Empfänger &amp; Referenz">
              <StudioField label="Kunde">
                <SearchableCombobox
                  ariaLabel="Kunde auswählen"
                  options={customers.map((c) => ({
                    value: c.id,
                    label: c.name,
                    sublabel: [c.primaryContact, c.city]
                      .filter(Boolean)
                      .join(" · "),
                  }))}
                  value={customerId}
                  onChange={(id) => {
                    setCustomerId(id)
                    setB2bOverride("standard")
                    setSelectedAdvanceIds([])
                    setReferenceInvoiceId("")
                    setInstallmentAgreementId("")
                  }}
                  placeholder="Kunde auswählen …"
                  searchPlaceholder="Kunde oder Ansprechpartner suchen …"
                />
              </StudioField>

              {invoiceType === "installment" && (
                <StudioField label="Unterschriebene Ratenvereinbarung" optional>
                  <SearchableCombobox
                    ariaLabel="Unterschriebene Ratenvereinbarung auswählen"
                    options={[
                      { value: "", label: "Ohne Vereinbarung" },
                      ...customerSignedAgreements.map((ag) => ({
                        value: ag.id,
                        label: ag.title,
                        sublabel: `Unterschrieben am ${formatDate(ag.signedAt.slice(0, 10))}`,
                      })),
                    ]}
                    value={installmentAgreementId}
                    onChange={setInstallmentAgreementId}
                    placeholder="Unterschriebene Vereinbarung wählen …"
                    searchPlaceholder="Vereinbarung suchen …"
                  />
                </StudioField>
              )}

              <StudioField label="Angebot als Referenz" optional>
                <SearchableCombobox
                  ariaLabel="Angebot als Referenz auswählen"
                  options={[
                    { value: "", label: "Kein Angebot verknüpfen" },
                    ...sortedQuotes.map((q) => ({
                      value: q.id,
                      label: q.number ? `${q.number} · ${q.title}` : q.title,
                      sublabel: `${q.customer} · ${formatCents(q.totals.grossCents)}`,
                      badge: q.customerId === customerId ? "Kunde" : undefined,
                    })),
                  ]}
                  value={quoteId}
                  onChange={(id) => {
                    setQuoteId(id)
                    const found = quotes.find((q) => q.id === id)
                    setQuoteNumber(found?.number ?? "")
                    if (found && !customerId) {
                      setCustomerId(found.customerId)
                    }
                  }}
                  placeholder="Angebot auswählen …"
                  searchPlaceholder="Angebotsnummer, Titel oder Kunde suchen …"
                />
                {selectedQuote && selectedQuote.items.length > 0 && (
                  <button
                    type="button"
                    onClick={() => importQuoteItems(selectedQuote)}
                    className="inline-flex w-fit items-center gap-1 text-[11px] font-medium text-primary hover:underline"
                  >
                    <FileDownIcon className="size-3" />
                    Positionen aus Angebot übernehmen
                  </button>
                )}
              </StudioField>

              <StudioField
                label="Externe Referenz"
                htmlFor="inv-studio-ext-ref"
                optional
              >
                <input
                  id="inv-studio-ext-ref"
                  type="text"
                  value={externalReference}
                  onChange={(e) => setExternalReference(e.target.value)}
                  maxLength={120}
                  placeholder="z. B. Bestell-Nr. / PO-2026-042"
                  className={studioInputClass}
                />
              </StudioField>

              <StudioField label={numberLabel} htmlFor="inv-studio-number">
                <Input
                  id="inv-studio-number"
                  value={numberOverride ?? suggestedNumber}
                  placeholder={suggestedNumber}
                  maxLength={120}
                  onChange={(event) =>
                    setNumberOverride(
                      event.target.value === suggestedNumber
                        ? null
                        : event.target.value
                    )
                  }
                />
              </StudioField>

              <StudioField
                label="Titel / Betreff"
                htmlFor="inv-studio-title"
                optional
              >
                <input
                  id="inv-studio-title"
                  type="text"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="z. B. Projektentwicklung November"
                  className={studioInputClass}
                />
              </StudioField>
            </StudioSection>

            <StudioSection title="Datum &amp; Zahlungsbedingungen">
              <div className="grid grid-cols-2 gap-2.5">
                <StudioField
                  label={
                    invoiceType === "credit_note"
                      ? "Gutschriftdatum"
                      : "Rechnungsdatum"
                  }
                  htmlFor="inv-studio-date"
                >
                  <DateInput
                    id="inv-studio-date"
                    value={date}
                    onValueChange={(nextDate) => {
                      setDate(nextDate)
                      if (nextDate && dueDate) {
                        const diff = diffDaysISO(nextDate, dueDate)
                        if (diff !== null) {
                          const clamped = Math.max(0, diff)
                          setPaymentDaysInput(String(clamped))
                          if (isAutoPaymentTermsText(paymentTerms)) {
                            setPaymentTerms(paymentTermsTextForDays(clamped))
                          }
                        }
                      }
                    }}
                    className={studioInputClass}
                  />
                </StudioField>
                {invoiceType !== "credit_note" && (
                  <StudioField label="Fällig am" htmlFor="inv-studio-due">
                    <DateInput
                      id="inv-studio-due"
                      value={dueDate}
                      onValueChange={handleDueDateChange}
                      className={studioInputClass}
                    />
                  </StudioField>
                )}
              </div>
              <StudioField
                label="Lieferdatum"
                htmlFor="inv-studio-service-date"
                optional
              >
                <DateInput
                  id="inv-studio-service-date"
                  value={serviceDate}
                  onValueChange={setServiceDate}
                  className={studioInputClass}
                />
              </StudioField>

              {invoiceType !== "credit_note" && (
                <>
                  <StudioField label="Zahlungsziel-Vorlagen">
                    <div className="flex flex-wrap gap-1.5">
                      {PAYMENT_TERM_PRESETS.map((preset) => {
                        const active = calculatedPaymentDays === preset.days
                        return (
                          <button
                            key={preset.days}
                            type="button"
                            onClick={() => applyPaymentDays(preset.days)}
                            className={`h-7 rounded-md border px-2.5 text-[11px] font-medium transition-colors ${
                              active
                                ? "border-primary bg-primary text-primary-foreground shadow-xs"
                                : "bg-background text-muted-foreground hover:bg-muted hover:text-foreground"
                            }`}
                          >
                            {preset.label}
                          </button>
                        )
                      })}
                    </div>
                  </StudioField>
                  <StudioField
                    label="Zahlungsziel (Tage)"
                    htmlFor="inv-studio-payment-days"
                  >
                    <div className="relative">
                      <input
                        id="inv-studio-payment-days"
                        type="number"
                        min={0}
                        max={3650}
                        step={1}
                        value={paymentDaysInput}
                        onChange={(e) => handleCustomDaysChange(e.target.value)}
                        placeholder="14"
                        className={`${studioInputClass} pr-11 font-mono tabular-nums`}
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-[11px] text-muted-foreground">
                        Tage
                      </span>
                    </div>
                  </StudioField>
                  <StudioField
                    label="Zahlungsbedingungen"
                    htmlFor="inv-studio-payment-terms"
                  >
                    <input
                      id="inv-studio-payment-terms"
                      type="text"
                      value={paymentTerms}
                      onChange={(e) => setPaymentTerms(e.target.value)}
                      placeholder="Zahlungsbedingungen: Zahlung innerhalb von 14 Tagen …"
                      className={studioInputClass}
                    />
                  </StudioField>
                </>
              )}

              {invoiceType === "advance" && (
                <StudioField
                  label="Vereinnahmt am (§ 14 Abs. 5 UStG)"
                  htmlFor="inv-studio-advance-date"
                  optional
                >
                  <DateInput
                    id="inv-studio-advance-date"
                    value={advanceReceivedOn}
                    onValueChange={setAdvanceReceivedOn}
                    className={studioInputClass}
                  />
                </StudioField>
              )}

              {invoiceType === "credit_note" &&
                customerRefInvoices.length > 0 && (
                  <StudioField label="Bezugsrechnung" optional>
                    <SearchableCombobox
                      ariaLabel="Bezugsrechnung auswählen"
                      options={[
                        { value: "", label: "Ohne Bezugsrechnung" },
                        ...customerRefInvoices.map((inv) => ({
                          value: inv.id,
                          label: `${inv.number} · ${inv.title}`,
                          sublabel: `${formatDate(inv.date)} · ${formatEUR(inv.grossCents)}`,
                        })),
                      ]}
                      value={referenceInvoiceId}
                      onChange={setReferenceInvoiceId}
                      placeholder="Rechnung auswählen …"
                      searchPlaceholder="Rechnungsnummer oder Titel suchen …"
                    />
                  </StudioField>
                )}

              {invoiceType === "final" && (
                <div className="flex flex-col gap-3 pt-2">
                  <StudioField label="Anzurechnende Abschlagsrechnungen">
                    {customerAdvances.length === 0 ? (
                      <p className="text-[11px] text-muted-foreground">
                        Keine offenen/bezahlten Abschlagsrechnungen für diesen
                        Kunden vorhanden.
                      </p>
                    ) : (
                      <div className="max-h-32 space-y-1.5 overflow-y-auto rounded-lg border bg-muted/20 p-2.5 text-xs">
                        {customerAdvances.map((adv) => (
                          <label
                            key={adv.id}
                            className="flex cursor-pointer items-center justify-between gap-2"
                          >
                            <span className="flex items-center gap-2 truncate">
                              <Checkbox
                                checked={selectedAdvanceIds.includes(adv.id)}
                                onCheckedChange={(checked) =>
                                  setSelectedAdvanceIds((prev) =>
                                    checked
                                      ? [...prev, adv.id]
                                      : prev.filter((id) => id !== adv.id)
                                  )
                                }
                              />
                              <span className="truncate font-mono text-[11px]">
                                {adv.number}
                              </span>
                            </span>
                            <span className="shrink-0 font-mono text-[11px] tabular-nums">
                              {formatEUR(adv.grossCents)}
                            </span>
                          </label>
                        ))}
                      </div>
                    )}
                  </StudioField>

                  <SwitchRow
                    label="Bauleistung (§ 48 EStG)"
                    description="15 % Bauabzugsteuer berücksichtigen"
                    checked={constructionWork}
                    onCheckedChange={setConstructionWork}
                  />

                  {constructionWork && (
                    <div className="grid grid-cols-2 gap-2.5">
                      <input
                        type="text"
                        value={exemptionCertNumber}
                        onChange={(e) => setExemptionCertNumber(e.target.value)}
                        placeholder="Freistellung § 48b Nr."
                        className={studioInputClass}
                      />
                      <DateInput
                        aria-label="Freistellung gültig bis"
                        value={exemptionValidUntil}
                        onValueChange={setExemptionValidUntil}
                        className={studioInputClass}
                      />
                    </div>
                  )}
                </div>
              )}

              {canUseB2BSpecial && (
                <StudioField label="Steuerfall (B2B)">
                  <SegmentedSwitch
                    value={b2bOverride}
                    onChange={setB2bOverride}
                    options={[
                      { value: "standard", label: "Standard" },
                      { value: "reverse_charge", label: "§ 13b" },
                      { value: "eu_b2b", label: "EU-B2B" },
                    ]}
                  />
                </StudioField>
              )}

              {isSmallBusiness && (
                <div className="flex items-center justify-between rounded-lg bg-muted/50 px-3 py-2 text-[11px] text-muted-foreground">
                  <span className="inline-flex items-center gap-1.5">
                    <LockIcon className="size-3" />
                    Kleinunternehmer (§ 19 UStG)
                  </span>
                  <Link href="/settings?tab=taxes" className="underline">
                    Steuern
                  </Link>
                </div>
              )}
            </StudioSection>

            {wouldExceedSmallBusiness && sb && (
              <Alert variant="destructive">
                <AlertTriangleIcon className="size-4" />
                <AlertTitle>§ 19 UStG-Grenze erreicht</AlertTitle>
                <AlertDescription className="text-xs">
                  Mit diesem Beleg überschreitet der Jahresumsatz{" "}
                  {formatEUR(sb.currentYearLimitCents)}. Beim Ausstellen erfolgt
                  automatisch Regelbesteuerung.
                </AlertDescription>
              </Alert>
            )}
          </>
        )}

        {sidebarTab === "items" && (
          <StudioSection
            title={`Positionen (${items.length})`}
            action={
              <Link
                href="/articles"
                className="inline-flex items-center gap-1 text-[11px] text-muted-foreground hover:text-foreground"
              >
                <PackageIcon className="size-3" />
                Inventar
              </Link>
            }
          >
            <InventoryArticlePicker articles={articles} onSelect={addArticle} />

            {items.length > 0 && (
              <div className="flex flex-col gap-2 pt-1">
                {items.map((row, idx) => {
                  const parsed = parsedRows[idx]
                  const isDragTarget =
                    dragOverIndex === idx &&
                    dragIndex !== null &&
                    dragIndex !== idx
                  return (
                    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
                    <div
                      key={row.rowKey}
                      draggable
                      onDragStart={(e) => {
                        setDragIndex(idx)
                        e.dataTransfer.effectAllowed = "move"
                        e.dataTransfer.setData("text/plain", String(idx))
                      }}
                      onDragOver={(e) => {
                        e.preventDefault()
                        e.dataTransfer.dropEffect = "move"
                        if (dragOverIndex !== idx) setDragOverIndex(idx)
                      }}
                      onDrop={(e) => {
                        e.preventDefault()
                        if (dragIndex !== null && dragIndex !== idx) {
                          moveRow(dragIndex, idx)
                        }
                        setDragIndex(null)
                        setDragOverIndex(null)
                      }}
                      onDragEnd={() => {
                        setDragIndex(null)
                        setDragOverIndex(null)
                      }}
                      onClick={() => setEditingPositionIdx(idx)}
                      className={`group flex cursor-pointer flex-col gap-1.5 rounded-lg border bg-muted/20 p-2.5 text-xs transition-all hover:border-primary/50 hover:bg-muted/40 ${
                        isDragTarget
                          ? "border-primary ring-2 ring-primary/30"
                          : ""
                      } ${dragIndex === idx ? "opacity-50" : ""}`}
                    >
                      <div className="flex items-start justify-between gap-1.5">
                        <div className="flex min-w-0 items-start gap-1.5">
                          {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile */}
                          <span
                            title="Ziehen zum Umsortieren"
                            onClick={(e) => e.stopPropagation()}
                            className="mt-0.5 cursor-grab text-muted-foreground/70 hover:text-foreground active:cursor-grabbing"
                          >
                            <GripVerticalIcon className="size-3.5" />
                          </span>
                          <div className="min-w-0">
                            <div className="truncate font-semibold">
                              {idx + 1}.{" "}
                              {parsed?.firstLine ||
                                row.description.split("\n")[0]}
                            </div>
                            {row.articleNumber && (
                              <div className="font-mono text-[10px] text-muted-foreground">
                                Art.-Nr. {row.articleNumber}
                              </div>
                            )}
                          </div>
                        </div>
                        {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile */}
                        <div
                          className="flex shrink-0 items-center gap-0.5"
                          onClick={(e) => e.stopPropagation()}
                        >
                          <button
                            type="button"
                            onClick={() => setEditingPositionIdx(idx)}
                            aria-label={`Position ${idx + 1} und Rabatt bearbeiten`}
                            title="Position und Rabatt bearbeiten"
                            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
                          >
                            <PencilIcon className="size-3" />
                          </button>
                          <button
                            type="button"
                            disabled={idx === 0}
                            onClick={() => moveRow(idx, idx - 1)}
                            aria-label={`Position ${idx + 1} nach oben`}
                            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                          >
                            <ArrowUpIcon className="size-3" />
                          </button>
                          <button
                            type="button"
                            disabled={idx === items.length - 1}
                            onClick={() => moveRow(idx, idx + 1)}
                            aria-label={`Position ${idx + 1} nach unten`}
                            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                          >
                            <ArrowDownIcon className="size-3" />
                          </button>
                          <button
                            type="button"
                            onClick={() => removeRow(idx)}
                            aria-label={`Position ${idx + 1} entfernen`}
                            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                          >
                            <Trash2Icon className="size-3.5" />
                          </button>
                        </div>
                      </div>
                      <div className="flex items-center justify-between pl-5 text-[11px] text-muted-foreground tabular-nums">
                        <span className="truncate">
                          {formatDocumentQty(parsed?.qtyMilli ?? 0, row.unit)} ×{" "}
                          {formatEUR(parsed?.priceCents ?? 0)}
                          {(parsed?.discountCents ?? 0) > 0 && (
                            <span className="ml-1.5 text-foreground dark:text-muted-foreground">
                              (−{formatEUR(parsed?.discountCents ?? 0)})
                            </span>
                          )}
                        </span>
                        <span className="shrink-0 font-mono font-medium text-foreground">
                          {formatEUR(parsed?.lineNet ?? 0)}
                        </span>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
            <StudioField
              label="Rechnungsrabatt netto (€)"
              optional
              htmlFor={discountId}
            >
              <Input
                id={discountId}
                type="text"
                inputMode="decimal"
                value={invoiceDiscount}
                onChange={(event) => setInvoiceDiscount(event.target.value)}
                placeholder="0,00"
                aria-invalid={invalidInvoiceDiscount}
                aria-describedby={
                  invalidInvoiceDiscount ? `${discountId}-error` : undefined
                }
              />
              {invalidInvoiceDiscount && (
                <p
                  id={`${discountId}-error`}
                  className="text-xs text-destructive"
                >
                  Gib einen Betrag zwischen 0 und {formatEUR(subtotal)} ein.
                </p>
              )}
            </StudioField>
          </StudioSection>
        )}

        {sidebarTab === "sender" && (
          <HeaderSenderControls
            members={members}
            selectedSenderName={senderName}
            selectedOurRef={activeOurRef}
            onSelectSender={(name, ref) => {
              setSenderName(name)
              setActiveOurRef(ref)
            }}
            senderLinePresets={senderLinePresets}
            senderLine={senderLine}
            onSenderLineChange={setSenderLine}
            showLogo={showLogo}
            onShowLogoChange={setShowLogo}
            showFoldMarks={showFoldMarks}
            onShowFoldMarksChange={setShowFoldMarks}
            showEnvelopeWindow={showEnvelopeWindow}
            onShowEnvelopeWindowChange={setShowEnvelopeWindow}
            hideDisplayToggles
          />
        )}
      </div>
    </ActionForm>
  )

  const invoicePages = paginateDocumentRows(
    parsedRows,
    (row) =>
      2 +
      (row.discountCents > 0 ? 1 : 0) +
      (row.subtext ? row.subtext.split("\n").length : 0),
    15,
    28,
    7 +
      (invoiceDiscountCents > 0 ? 2 : 0) +
      (effectiveRegime === "small_business" ? 1 : 0)
  )
  const lastRowPageIdx = invoicePages.reduce(
    (acc, slice, idx) => (slice.rows.length > 0 ? idx : acc),
    0
  )

  const document = (
    <div className="flex flex-col gap-6">
      {invoicePages.map((slice, pageIdx) => (
        <A4SheetPreview
          key={`inv-page-${pageIdx}`}
          branding={branding}
          profile={profile}
          senderLine={senderLine}
          metaRows={metaRows}
          showLogo={showLogo}
          showFoldMarksOverride={showFoldMarks}
          showEnvelopeWindowOverride={showEnvelopeWindow}
          onEnvelopeWindowChange={setShowEnvelopeWindow}
          pageNumber={pageIdx + 1}
          totalPages={invoicePages.length}
          continuation={pageIdx > 0}
          recipient={
            selectedCustomer ? (
              <>
                <p className="font-medium">{selectedCustomer.name}</p>
                {selectedCustomer.primaryContact && (
                  <p>{selectedCustomer.primaryContact}</p>
                )}
                {selectedCustomer.street && <p>{selectedCustomer.street}</p>}
                {(selectedCustomer.postalCode || selectedCustomer.city) && (
                  <p>
                    {[selectedCustomer.postalCode, selectedCustomer.city]
                      .filter(Boolean)
                      .join(" ")}
                  </p>
                )}
                <p>Deutschland</p>
              </>
            ) : (
              <p className="text-slate-500">Kunde links auswählen …</p>
            )
          }
        >
          {pageIdx === 0 && (
            <>
              <h3 className="text-[19px] font-bold tracking-tight">
                {typeMeta.heading} Nr. {displayNumber}
              </h3>

              {title.trim() !== "" && (
                <input
                  type="text"
                  aria-label="Rechnungstitel direkt bearbeiten"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  className={`${paperInputClass} mt-2 text-[13px] font-semibold text-slate-900`}
                />
              )}

              <p className="mt-4 text-[12px] text-slate-800">
                Sehr geehrte Damen und Herren,
                <br />
                <br />
                {invoiceType === "credit_note"
                  ? "nachfolgend erhalten Sie den Korrekturbeleg zu den aufgeführten Leistungen:"
                  : invoiceType === "advance"
                    ? "vielen Dank für Ihren Auftrag! Vereinbarungsgemäß berechnen wir Ihnen folgenden Abschlag:"
                    : invoiceType === "installment"
                      ? "vielen Dank für Ihren Auftrag! Vereinbarungsgemäß berechnen wir Ihnen folgende Rate:"
                      : invoiceType === "final"
                        ? "vielen Dank für Ihren Auftrag! Hiermit erhalten Sie unsere Schlussrechnung über die erbrachten Leistungen:"
                        : "vielen Dank für Ihren Auftrag und das damit verbundene Vertrauen! Hiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:"}
              </p>
            </>
          )}

          {/* Referenzgetreue DIN-5008-Positionstabelle mit bündiger Nummern-Spalte, EUR & Rabatt */}
          {(pageIdx === 0 || slice.rows.length > 0) && (
            <div
              className={`group/table relative ${pageIdx === 0 ? "mt-6" : ""}`}
            >
              <div className="grid grid-cols-[1fr_92px_94px_98px] gap-2 border-b border-slate-700 pb-1.5 text-[11.5px] text-slate-900">
                <span>Beschreibung</span>
                <span className="text-right">Menge</span>
                <span className="text-right">Einzelpreis</span>
                <span className="text-right">Gesamtpreis</span>
              </div>

              <div className="border-b border-slate-700 py-1.5">
                {parsedRows.length === 0 && pageIdx === 0 ? (
                  <div className="py-6 text-center text-[11.5px] text-slate-500">
                    Noch keine Positionen – wähle links Artikel aus dem
                    Inventar.
                  </div>
                ) : (
                  slice.rows.map(({ item: row, globalIndex: idx }) => {
                    const isDragTarget =
                      dragOverIndex === idx &&
                      dragIndex !== null &&
                      dragIndex !== idx
                    return (
                      // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
                      <div
                        key={row.rowKey}
                        draggable
                        onDragStart={(e) => {
                          setDragIndex(idx)
                          e.dataTransfer.effectAllowed = "move"
                          e.dataTransfer.setData("text/plain", String(idx))
                        }}
                        onDragOver={(e) => {
                          e.preventDefault()
                          e.dataTransfer.dropEffect = "move"
                          if (dragOverIndex !== idx) setDragOverIndex(idx)
                        }}
                        onDrop={(e) => {
                          e.preventDefault()
                          if (dragIndex !== null && dragIndex !== idx) {
                            moveRow(dragIndex, idx)
                          }
                          setDragIndex(null)
                          setDragOverIndex(null)
                        }}
                        onDragEnd={() => {
                          setDragIndex(null)
                          setDragOverIndex(null)
                        }}
                        onClick={() => setEditingPositionIdx(idx)}
                        title="Klicken zum Bearbeiten"
                        className={`group/row relative -mx-1 grid cursor-pointer grid-cols-[26px_1fr_92px_94px_98px] items-start gap-x-2 rounded px-1 py-2.5 text-[11.5px] leading-[1.45] text-slate-900 transition-colors hover:bg-muted/70 ${
                          isDragTarget ? "border-t-2 border-border" : ""
                        } ${dragIndex === idx ? "opacity-45" : ""}`}
                      >
                        {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile */}
                        <span
                          title="Ziehen zum Umsortieren"
                          onClick={(e) => e.stopPropagation()}
                          // eslint-disable-next-line manduo/hover-reveal-focus -- reiner Ziehgriff, nicht fokussierbar; Sortieren per Knopf
                          className="no-print absolute top-2.5 -left-6 cursor-grab rounded p-0.5 text-slate-400 opacity-0 transition-opacity group-hover/row:opacity-100 hover:text-slate-700 active:cursor-grabbing"
                        >
                          <GripVerticalIcon className="size-3.5" />
                        </span>
                        <span className="font-bold tabular-nums">
                          {idx + 1}.
                        </span>
                        <div className="min-w-0">
                          <div className="font-bold text-slate-900">
                            {row.firstLine}
                          </div>
                        </div>
                        <div className="text-right whitespace-nowrap tabular-nums">
                          {formatDocumentQty(row.qtyMilli, row.unit)}
                        </div>
                        <div className="text-right tabular-nums">
                          {formatEUR(row.priceCents)}
                        </div>
                        <div className="text-right tabular-nums">
                          <div>{formatEUR(row.lineNet)}</div>
                        </div>
                        {row.discountCents > 0 && (
                          <PaperPositionDiscount
                            cents={row.discountCents}
                            basisPoints={row.discountPercent}
                          />
                        )}
                        {row.subtext && (
                          <div className="col-start-2 col-end-6 mt-1 min-w-0 text-[11px] leading-[1.45] wrap-anywhere whitespace-pre-wrap text-slate-600">
                            {row.subtext}
                          </div>
                        )}
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            removeRow(idx)
                          }}
                          aria-label={`Position ${idx + 1} entfernen`}
                          className="no-print absolute top-1.5 -right-7 grid size-6 place-items-center rounded text-slate-500 opacity-0 transition-opacity group-hover/row:opacity-100 hover:bg-destructive-tint hover:text-destructive focus-visible:opacity-100"
                        >
                          <Trash2Icon className="size-3.5" />
                        </button>
                      </div>
                    )
                  })
                )}
              </div>

              {pageIdx === lastRowPageIdx && (
                <div className="no-print pointer-events-none absolute -top-7 right-0 z-10 opacity-0 transition-opacity group-hover/table:opacity-100 focus-within:opacity-100">
                  <div className="pointer-events-auto">
                    <InventoryArticlePicker
                      articles={articles}
                      onSelect={addArticle}
                      triggerLabel="Artikel aus Inventar"
                      compact
                    />
                  </div>
                </div>
              )}
            </div>
          )}

          {slice.showTotals && (
            <div className="mt-4 flex flex-col gap-1.5 text-[12px] text-slate-900">
              {invoiceDiscountCents > 0 && (
                <>
                  <div className="flex justify-between">
                    <span>Zwischensumme netto</span>
                    <span className="tabular-nums">{formatEUR(subtotal)}</span>
                  </div>
                  <div className="flex justify-between font-medium">
                    <span>Rechnungsrabatt (netto)</span>
                    <span className="tabular-nums">
                      {formatEUR(-invoiceDiscountCents)}
                    </span>
                  </div>
                </>
              )}
              <div className="flex justify-between">
                <span>Gesamtbetrag netto</span>
                <span className="tabular-nums">{formatEUR(totalNet)}</span>
              </div>
              {taxBreakdown.map((t) => (
                <div key={t.rate} className="flex justify-between">
                  <span>
                    Umsatzsteuer {t.rate / 100} % (Basis{" "}
                    {formatEUR(t.baseCents)})
                  </span>
                  <span className="tabular-nums">{formatEUR(t.taxCents)}</span>
                </div>
              ))}
              {legalNote && <p className="text-[11.5px]">{legalNote}</p>}
              <div className="flex justify-between">
                <span>Gesamtbetrag brutto</span>
                <span className="font-bold tabular-nums">
                  {formatEUR(totalGross)}
                </span>
              </div>
              {invoiceType === "final" && deductedAdvancesGross > 0 && (
                <>
                  <div className="flex justify-between">
                    <span>Abzüglich erhaltener Abschläge</span>
                    <span className="tabular-nums">
                      −{formatEUR(deductedAdvancesGross)}
                    </span>
                  </div>
                  <div className="flex justify-between">
                    <span>Restzahlbetrag</span>
                    <span className="font-bold tabular-nums">
                      {formatEUR(
                        Math.max(0, totalGross - deductedAdvancesGross)
                      )}
                    </span>
                  </div>
                </>
              )}

              {invoiceType !== "credit_note" && (
                <div className="mt-6 flex flex-col gap-3.5 text-[11.5px] leading-[1.5] text-slate-900">
                  <input
                    type="text"
                    aria-label="Zahlungsbedingungen direkt bearbeiten"
                    value={paymentTerms}
                    onChange={(e) => setPaymentTerms(e.target.value)}
                    placeholder="Zahlungsbedingungen: Zahlung innerhalb von 14 Tagen ab Rechnungseingang ohne Abzüge."
                    className={`${paperInputClass} text-[11.5px] text-slate-900`}
                  />
                  <div>
                    <p>
                      Bitte überweisen Sie den Rechnungsbetrag unter Angabe der
                      Rechnungsnummer auf das unten angegebene Konto.
                    </p>
                    {dueDate && (
                      <p>
                        Der Rechnungsbetrag ist bis zum {formatDate(dueDate)}{" "}
                        fällig.
                      </p>
                    )}
                  </div>
                </div>
              )}

              <div className="mt-4 text-[11.5px] leading-[1.5] text-slate-900">
                <p>Mit freundlichen Grüßen</p>
                {senderName && <p>{senderName}</p>}
              </div>
            </div>
          )}
        </A4SheetPreview>
      ))}
    </div>
  )

  const editingRow =
    editingPositionIdx !== null ? (items[editingPositionIdx] ?? null) : null
  const editingArticle = editingRow
    ? articles.find((a) => a.id === editingRow.articleId)
    : undefined

  return (
    <>
      <DocumentStudioDialog
        open={open}
        onOpenChange={setOpen}
        trigger={trigger}
        icon={ReceiptTextIcon}
        title={
          isEdit ? `${typeMeta.heading} bearbeiten` : `Neue ${typeMeta.heading}`
        }
        badge={<Badge variant="outline">{typeMeta.label}</Badge>}
        infoTitle="Rechnungen einfach erklärt"
        infoDescription="Alles Wichtige verständlich erklärt – ohne Buchhaltungs-Vorkenntnisse."
        infoTopics={invoiceInfoTopics}
        topBar={
          <div className="flex flex-wrap items-center gap-2">
            <OptionSelect
              aria-label="Rechnungsart wählen"
              value={invoiceType}
              onValueChange={(value) => {
                const next = value as CreatableInvoiceType
                setInvoiceType(next)
                if (!INVOICE_TYPE_META[next].supportsDraft) {
                  setSaveMode("issue")
                }
              }}
              size="sm"
              className="min-w-36"
            >
              {(
                Object.entries(INVOICE_TYPE_META) as [
                  CreatableInvoiceType,
                  (typeof INVOICE_TYPE_META)[CreatableInvoiceType],
                ][]
              )
                .filter(
                  ([key]) => !isEdit || INVOICE_TYPE_META[key].supportsDraft
                )
                .map(([key, meta]) => (
                  <option key={key} value={key}>
                    {meta.label}
                  </option>
                ))}
            </OptionSelect>
            <div className="h-4 w-px bg-border" />
            <StudioToolbarToggle
              label="Logo"
              active={showLogo}
              onToggle={setShowLogo}
            />
            <StudioToolbarToggle
              label="Falzmarken"
              active={showFoldMarks}
              onToggle={setShowFoldMarks}
            />
            <StudioToolbarToggle
              label="Fenster"
              active={showEnvelopeWindow}
              onToggle={setShowEnvelopeWindow}
            />
          </div>
        }
        footer={
          <>
            <div className="flex flex-wrap items-center gap-4 text-xs">
              <div className="flex items-center gap-1.5">
                <span className="text-muted-foreground">Netto:</span>
                <span className="font-mono font-medium tabular-nums">
                  {formatEUR(totalNet)}
                </span>
              </div>
              {!taxLockedToZero && (
                <div className="flex items-center gap-1.5">
                  <span className="text-muted-foreground">USt.:</span>
                  <span className="font-mono font-medium tabular-nums">
                    {formatEUR(totalTax)}
                  </span>
                </div>
              )}
              <div className="flex items-center gap-1.5">
                <span className="text-muted-foreground">
                  {invoiceType === "final" && deductedAdvancesGross > 0
                    ? "Restbetrag:"
                    : "Gesamt brutto:"}
                </span>
                <span className="font-mono text-sm font-semibold tabular-nums">
                  {formatEUR(Math.max(0, totalGross - deductedAdvancesGross))}
                </span>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2.5">
              {!isEdit && supportsDraft && (
                <div className="w-56">
                  <SegmentedSwitch
                    value={saveMode}
                    onChange={setSaveMode}
                    options={[
                      { value: "draft", label: "Entwurf" },
                      { value: "issue", label: "Direkt ausstellen" },
                    ]}
                  />
                </div>
              )}
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setOpen(false)}
              >
                Abbrechen
              </Button>
              <Button
                type="submit"
                form={formId}
                size="sm"
                disabled={invalidInvoiceDiscount}
              >
                {submitLabel}
              </Button>
            </div>
          </>
        }
        sidebar={sidebar}
        document={document}
        exactPreview={
          <ServerDocumentPreview
            formId={formId}
            target={
              isEdit && invoice
                ? { kind: "invoice", id: invoice.id }
                : { kind: "invoice" }
            }
            title="Rechnung"
          />
        }
      >
        <AlertDialog
          open={agreementConfirmationOpen}
          onOpenChange={setAgreementConfirmationOpen}
        >
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>
                Ratenrechnung ohne Vereinbarung?
              </AlertDialogTitle>
              <AlertDialogDescription>
                Mit dieser Ratenrechnung ist keine unterschriebene
                Ratenvereinbarung verknüpft. Möchtest du fortfahren?
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>Zurück</AlertDialogCancel>
              <AlertDialogAction
                type="button"
                onClick={() => {
                  const form = window.document.getElementById(formId)
                  if (!(form instanceof HTMLFormElement)) return
                  setAgreementConfirmationOpen(false)
                  confirmedWithoutAgreement.current = true
                  try {
                    form.requestSubmit()
                  } finally {
                    confirmedWithoutAgreement.current = false
                  }
                }}
              >
                {submitLabel}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        {editingPositionIdx !== null && editingRow && (
          <PositionEditDialog
            key={`inv-pos-${editingPositionIdx}-${editingRow.rowKey}`}
            open={true}
            onOpenChange={(next) => {
              if (!next) setEditingPositionIdx(null)
            }}
            positionNumber={editingPositionIdx + 1}
            article={editingArticle}
            initialValues={{
              description: editingRow.description,
              quantity: editingRow.quantity,
              unit: editingRow.unit,
              price: editingRow.price,
              taxRate: editingRow.taxRate,
              discountMode: editingRow.discountMode,
              discountValue: editingRow.discountValue,
            }}
            taxLockedToZero={taxLockedToZero}
            allowDiscount
            onSave={(vals) =>
              updateRow(editingPositionIdx, {
                description: vals.description,
                quantity: vals.quantity,
                unit: vals.unit,
                price: vals.price,
                taxRate: vals.taxRate,
                discountMode: vals.discountMode ?? editingRow.discountMode,
                discountValue: vals.discountValue ?? "",
              })
            }
            onDelete={() => removeRow(editingPositionIdx)}
          />
        )}
      </DocumentStudioDialog>
    </>
  )
}
