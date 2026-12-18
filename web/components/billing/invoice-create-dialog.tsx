"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  AlertTriangleIcon,
  PencilIcon,
  PlusIcon,
  ReceiptTextIcon,
} from "lucide-react"
import * as React from "react"

import { createNativeInvoice, updateNativeInvoice } from "./actions"
import { ActionForm } from "@/components/action-form"
import type {
  PreviewCustomer,
  PreviewTaxRegime,
} from "@/components/billing/document-live-preview"
import { DocumentStudioDialog } from "@/components/documents/document-studio-dialog"
import {
  formatEUR,
  HeaderSenderControls,
  PositionEditDialog,
  reorderList,
  StudioSidebarTabs,
} from "@/components/documents/studio-controls"
import { usePositionDrag } from "@/components/documents/position-list"
import { IconTip } from "@/components/icon-tip"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  Article,
  Branding,
  Invoice,
  Member,
  Quote,
  SignedAgreement,
  TaxSettings,
} from "@/lib/api"
import { formatDate, todayISO } from "@/lib/dates"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import { centsToInput } from "@/lib/money"

import { InstallmentAgreementConfirmDialog } from "./invoice-create/installment-agreement-confirm-dialog"
import {
  InvoiceDatesSection,
  type B2BOverride,
} from "./invoice-create/invoice-dates-section"
import { InvoiceItemsTab } from "./invoice-create/invoice-items-tab"
import {
  addDaysISO,
  diffDaysISO,
  INVOICE_INFO_TOPICS,
  INVOICE_TYPE_META,
  isAutoPaymentTermsText,
  paymentTermsTextForDays,
  type CreatableInvoiceType,
} from "./invoice-create/invoice-meta"
import { InvoicePaper } from "./invoice-create/invoice-paper"
import { InvoiceRecipientSection } from "./invoice-create/invoice-recipient-section"
import {
  computeInvoiceTotals,
  initialStudioRows,
  makeRowKey,
  quoteToStudioRows,
  type StudioInvoiceRow,
} from "./invoice-create/invoice-rows"
import { InvoiceStudioFooter } from "./invoice-create/invoice-studio-footer"
import { InvoiceStudioTopBar } from "./invoice-create/invoice-studio-top-bar"

export { INVOICE_TYPE_META, type CreatableInvoiceType }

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
  const [b2bOverride, setB2bOverride] = React.useState<B2BOverride>(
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

  const [items, setItems] = React.useState<StudioInvoiceRow[]>(() =>
    initialStudioRows(invoice, articles, isSmallBusiness)
  )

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

  const handleDateChange = (nextDate: string) => {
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
    const imported = quoteToStudioRows(quote, articles, taxLockedToZero)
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
  const drag = usePositionDrag(moveRow)

  const {
    parsedRows,
    subtotal,
    invalidInvoiceDiscount,
    invoiceDiscountCents,
    totalNet,
    totalTax,
    taxBreakdown,
    totalGross,
  } = computeInvoiceTotals(items, taxLockedToZero, invoiceDiscount)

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
            <InvoiceRecipientSection
              customers={customers}
              customerId={customerId}
              onCustomerChange={(id) => {
                setCustomerId(id)
                setB2bOverride("standard")
                setSelectedAdvanceIds([])
                setReferenceInvoiceId("")
                setInstallmentAgreementId("")
              }}
              invoiceType={invoiceType}
              customerSignedAgreements={customerSignedAgreements}
              installmentAgreementId={installmentAgreementId}
              onInstallmentAgreementChange={setInstallmentAgreementId}
              sortedQuotes={sortedQuotes}
              quoteId={quoteId}
              onQuoteChange={(id) => {
                setQuoteId(id)
                const found = quotes.find((q) => q.id === id)
                setQuoteNumber(found?.number ?? "")
                if (found && !customerId) {
                  setCustomerId(found.customerId)
                }
              }}
              selectedQuote={selectedQuote}
              onImportQuoteItems={importQuoteItems}
              externalReference={externalReference}
              onExternalReferenceChange={setExternalReference}
              numberLabel={numberLabel}
              numberOverride={numberOverride}
              onNumberOverrideChange={setNumberOverride}
              suggestedNumber={suggestedNumber}
              title={title}
              onTitleChange={setTitle}
            />

            <InvoiceDatesSection
              invoiceType={invoiceType}
              date={date}
              onDateChange={handleDateChange}
              dueDate={dueDate}
              onDueDateChange={handleDueDateChange}
              serviceDate={serviceDate}
              onServiceDateChange={setServiceDate}
              calculatedPaymentDays={calculatedPaymentDays}
              onApplyPaymentDays={applyPaymentDays}
              paymentDaysInput={paymentDaysInput}
              onPaymentDaysInputChange={handleCustomDaysChange}
              paymentTerms={paymentTerms}
              onPaymentTermsChange={setPaymentTerms}
              advanceReceivedOn={advanceReceivedOn}
              onAdvanceReceivedOnChange={setAdvanceReceivedOn}
              customerRefInvoices={customerRefInvoices}
              referenceInvoiceId={referenceInvoiceId}
              onReferenceInvoiceIdChange={setReferenceInvoiceId}
              finalSettlement={{
                customerAdvances,
                selectedAdvanceIds,
                onToggleAdvance: (id, checked) =>
                  setSelectedAdvanceIds((prev) =>
                    checked ? [...prev, id] : prev.filter((x) => x !== id)
                  ),
                constructionWork,
                onConstructionWorkChange: setConstructionWork,
                exemptionCertNumber,
                onExemptionCertNumberChange: setExemptionCertNumber,
                exemptionValidUntil,
                onExemptionValidUntilChange: setExemptionValidUntil,
              }}
              canUseB2BSpecial={canUseB2BSpecial}
              b2bOverride={b2bOverride}
              onB2bOverrideChange={setB2bOverride}
              isSmallBusiness={isSmallBusiness}
            />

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
          <InvoiceItemsTab
            items={items}
            parsedRows={parsedRows}
            articles={articles}
            onAddArticle={addArticle}
            drag={drag}
            onEdit={setEditingPositionIdx}
            onMove={moveRow}
            onRemove={removeRow}
            discountId={discountId}
            invoiceDiscount={invoiceDiscount}
            onInvoiceDiscountChange={setInvoiceDiscount}
            invalidInvoiceDiscount={invalidInvoiceDiscount}
            subtotal={subtotal}
          />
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

  const document = (
    <InvoicePaper
      branding={branding}
      profile={profile}
      senderLine={senderLine}
      metaRows={metaRows}
      showLogo={showLogo}
      showFoldMarks={showFoldMarks}
      showEnvelopeWindow={showEnvelopeWindow}
      onEnvelopeWindowChange={setShowEnvelopeWindow}
      selectedCustomer={selectedCustomer}
      heading={typeMeta.heading}
      displayNumber={displayNumber}
      title={title}
      onTitleChange={setTitle}
      invoiceType={invoiceType}
      parsedRows={parsedRows}
      articles={articles}
      onAddArticle={addArticle}
      drag={drag}
      onEditPosition={setEditingPositionIdx}
      onRemovePosition={removeRow}
      effectiveRegime={effectiveRegime}
      totals={{
        subtotal,
        invoiceDiscountCents,
        totalNet,
        taxBreakdown,
        legalNote,
        totalGross,
        deductedAdvancesGross,
        paymentTerms,
        onPaymentTermsChange: setPaymentTerms,
        dueDate,
        senderName,
      }}
    />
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
        infoTopics={INVOICE_INFO_TOPICS}
        topBar={
          <InvoiceStudioTopBar
            invoiceType={invoiceType}
            onInvoiceTypeChange={(next) => {
              setInvoiceType(next)
              if (!INVOICE_TYPE_META[next].supportsDraft) {
                setSaveMode("issue")
              }
            }}
            isEdit={isEdit}
            showLogo={showLogo}
            onShowLogoChange={setShowLogo}
            showFoldMarks={showFoldMarks}
            onShowFoldMarksChange={setShowFoldMarks}
            showEnvelopeWindow={showEnvelopeWindow}
            onShowEnvelopeWindowChange={setShowEnvelopeWindow}
          />
        }
        footer={
          <InvoiceStudioFooter
            invoiceType={invoiceType}
            totalNet={totalNet}
            totalTax={totalTax}
            totalGross={totalGross}
            deductedAdvancesGross={deductedAdvancesGross}
            taxLockedToZero={taxLockedToZero}
            showSaveMode={!isEdit && supportsDraft}
            saveMode={saveMode}
            onSaveModeChange={setSaveMode}
            onCancel={() => setOpen(false)}
            formId={formId}
            submitDisabled={invalidInvoiceDiscount}
            submitLabel={submitLabel}
          />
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
        <InstallmentAgreementConfirmDialog
          open={agreementConfirmationOpen}
          onOpenChange={setAgreementConfirmationOpen}
          formId={formId}
          confirmedWithoutAgreementRef={confirmedWithoutAgreement}
          submitLabel={submitLabel}
        />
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
