"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { FileTextIcon, PencilIcon, PlusIcon } from "lucide-react"
import * as React from "react"

import { ActionForm } from "@/components/action-form"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import { DocumentStudioDialog } from "@/components/documents/document-studio-dialog"
import { applyRichCommandToElement } from "@/components/documents/rich-paper-editor"
import {
  formatEUR,
  HeaderSenderControls,
  PositionEditDialog,
  reorderList,
  StudioSidebarTabs,
} from "@/components/documents/studio-controls"
import {
  usePositionDrag,
  makeRowKey,
} from "@/components/documents/position-list"
import { IdempotencyKey } from "@/components/idempotency-key"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  Article,
  Branding,
  Member,
  Quote,
  Request,
  TaxSettings,
  TextTemplate,
} from "@/lib/api"
import { formatDate, todayISO } from "@/lib/dates"
import type { FormState } from "@/lib/form"
import { centsToInput } from "@/lib/money"

import { QuoteItemsTab } from "./quote-create/quote-items-tab"
import { QUOTE_INFO_TOPICS } from "./quote-create/quote-meta"
import { QuotePaper } from "./quote-create/quote-paper"
import { QuoteRecipientSection } from "./quote-create/quote-recipient-section"
import {
  computeQuoteTotals,
  initialStudioRows,
  type StudioQuoteRow,
} from "./quote-create/quote-rows"
import { QuoteStudioFooter } from "./quote-create/quote-studio-footer"
import { QuoteStudioTopBar } from "./quote-create/quote-studio-top-bar"
import { QuoteTemplatesSection } from "./quote-create/quote-templates-section"

/**
 * Full-Page Angebots-Studio (wie die Einstellungen):
 * Links die Bedien-UI (Kunde, Abrechnungsart, Kopfzeile & Absender, Inventar-Artikel-Auswahl),
 * rechts das unveränderte DIN-5008-A4-Angebot mit hover-only Interaktionen ohne Textverschiebung.
 */
export function QuoteDialog({
  action,
  customers,
  articles = [],
  members = [],
  templates = [],
  request,
  quote,
  validUntil,
  taxSettings,
  branding,
  ourRef,
  nextQuoteNumber,
  defaultOpen = false,
}: {
  action: (state: FormState, form: FormData) => Promise<FormState>
  customers?: PreviewCustomer[]
  articles?: Article[]
  members?: Member[]
  templates?: TextTemplate[]
  request?: Request
  quote?: Quote
  validUntil: string
  taxSettings?: TaxSettings | null
  branding?: Branding | null
  ourRef?: string | null
  nextQuoteNumber?: string | null
  defaultOpen?: boolean
}) {
  const [open, setOpen] = React.useState(defaultOpen)
  const changeOpen = (next: boolean) => {
    setOpen(next)
    if (!next && defaultOpen) {
      const url = new URL(window.location.href)
      url.searchParams.delete("edit")
      window.history.replaceState(null, "", url.pathname + url.search)
    }
  }
  const fixedCustomerId = quote?.customerId ?? request?.customerId ?? ""
  const isSmallBusiness = taxSettings?.taxRegime === "small_business"
  const profile = taxSettings?.profile ?? null

  const headerTemplates = React.useMemo(
    () => templates.filter((t) => t.docType === "quote_header"),
    [templates]
  )
  const footerTemplates = React.useMemo(
    () => templates.filter((t) => t.docType === "quote_footer"),
    [templates]
  )

  const [customerId, setCustomerId] = React.useState(
    fixedCustomerId || customers?.[0]?.id || ""
  )
  const [title, setTitle] = React.useState(quote?.title ?? request?.title ?? "")
  const [documentDate, setDocumentDate] = React.useState(
    quote?.date ?? todayISO()
  )
  const [until, setUntil] = React.useState(quote?.validUntil ?? validUntil)
  const [billing, setBilling] = React.useState<"fixed" | "hourly">(
    quote?.billing ?? "fixed"
  )
  const [intro, setIntro] = React.useState(() => {
    if (quote) return quote.intro ?? ""
    const def =
      templates.find((t) => t.docType === "quote_header" && t.isDefault) ??
      templates.find((t) => t.docType === "quote_header")
    return def?.body ?? ""
  })
  const [footer, setFooter] = React.useState(() => {
    if (quote) return quote.footer ?? ""
    const def =
      templates.find((t) => t.docType === "quote_footer" && t.isDefault) ??
      templates.find((t) => t.docType === "quote_footer")
    return def?.body ?? ""
  })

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

  const [items, setItems] = React.useState<StudioQuoteRow[]>(() =>
    initialStudioRows(quote, articles, isSmallBusiness)
  )

  const discountId = React.useId()
  const [discount, setDiscount] = React.useState(
    quote?.discountCents ? centsToInput(quote.discountCents) : ""
  )

  const selectedCustomer: PreviewCustomer | null = React.useMemo(() => {
    const fromList = customers?.find(
      (c) => c.id === (fixedCustomerId || customerId)
    )
    if (fromList) return fromList
    if (quote) return { id: quote.customerId, name: quote.customer }
    if (request) return { id: request.customerId, name: request.customer }
    return null
  }, [quote, request, customers, fixedCustomerId, customerId])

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
        taxRate: isSmallBusiness ? 0 : article.taxRate,
        optional: false,
      },
    ])
  }

  const updateRow = (index: number, patch: Partial<StudioQuoteRow>) => {
    setItems((prev) =>
      prev.map((row, i) => (i === index ? { ...row, ...patch } : row))
    )
  }

  const [sidebarTab, setSidebarTab] = React.useState<
    "general" | "items" | "sender"
  >("general")
  const [editingPositionIdx, setEditingPositionIdx] = React.useState<
    number | null
  >(null)

  const moveRow = (fromIdx: number, toIdx: number) => {
    setItems((prev) => reorderList(prev, fromIdx, toIdx))
  }

  const removeRow = (index: number) => {
    setItems((prev) => prev.filter((_, i) => i !== index))
  }
  const drag = usePositionDrag(moveRow)

  const {
    parsedRows,
    subtotal,
    invalidDiscount,
    discountCents,
    totalNet,
    taxBreakdown,
    totalGross,
  } = computeQuoteTotals(items, isSmallBusiness, discount)

  const serializedItems = JSON.stringify(
    items.map((it) => ({
      articleId: it.articleId,
      description: it.description,
      quantity: it.quantity,
      unit: it.unit,
      price: it.price,
      discountValue: it.discountValue,
      discountMode: it.discountMode,
      taxRate: isSmallBusiness ? 0 : it.taxRate,
      optional: it.optional,
    }))
  )

  const suggestedNumber = nextQuoteNumber || `AN-${todayISO().slice(0, 4)}-0001`
  const [numberOverride, setNumberOverride] = React.useState(
    quote?.numberOverride ?? null
  )
  const displayQuoteNumber =
    quote?.number || numberOverride?.trim() || suggestedNumber

  const renderQuoteTemplate = React.useCallback(
    (body: string) => {
      const salutation = selectedCustomer?.primaryContact
        ? `Sehr geehrte(r) ${selectedCustomer.primaryContact},`
        : "Sehr geehrte Damen und Herren,"
      const replacements: Record<string, string> = {
        "[%ANREDE%]": salutation,
        "[%KUNDENNAME%]": selectedCustomer?.name ?? "",
        "[%DOKUMENTNUMMER%]": displayQuoteNumber,
        "[%BETRAG%]": formatEUR(totalGross),
        "[%KONTAKTPERSON%]": senderName || profile?.contact || "",
      }
      let out = body
      for (const [k, v] of Object.entries(replacements)) {
        out = out.split(k).join(v)
      }
      return out
    },
    [
      selectedCustomer,
      displayQuoteNumber,
      totalGross,
      senderName,
      profile?.contact,
    ]
  )

  const metaRows = [
    { label: "Angebots-Nr.", value: displayQuoteNumber },
    { label: "Angebotsdatum", value: formatDate(documentDate || todayISO()) },
    { label: "Gültig bis", value: until ? formatDate(until) : "–" },
    {
      label: "Abrechnung",
      value: billing === "hourly" ? "Stundenabrechnung" : "Festpreis",
    },
    ...(senderName
      ? [{ label: "Ihr Ansprechpartner", value: senderName }]
      : []),
    ...(activeOurRef ? [{ label: "Unser Zeichen", value: activeOurRef }] : []),
  ]

  const trigger = quote ? (
    <DialogPrimitive.Trigger
      render={<Button variant="outline" type="button" className="px-2.5" />}
    >
      <PencilIcon aria-hidden />
      Bearbeiten
    </DialogPrimitive.Trigger>
  ) : (
    <DialogPrimitive.Trigger
      render={
        <Button
          size={request ? "sm" : "default"}
          type="button"
          data-shortcut={request ? undefined : "new"}
        />
      }
    >
      <PlusIcon />
      {request ? "Angebot erstellen" : "Neues Angebot"}
    </DialogPrimitive.Trigger>
  )

  const formId = React.useId()

  const sidebar = (
    <ActionForm
      id={formId}
      action={action}
      onSuccess={() => changeOpen(false)}
      submit={quote ? "Entwurf speichern" : "Entwurf anlegen"}
      className="flex min-h-0 flex-1 flex-col overflow-hidden"
      footer={<></>}
    >
      {!quote && <IdempotencyKey />}
      {request && <input type="hidden" name="requestId" value={request.id} />}
      <input
        type="hidden"
        name="customerId"
        value={fixedCustomerId || customerId}
      />
      <input type="hidden" name="title" value={title} />
      <input type="hidden" name="intro" value={intro} />
      <input type="hidden" name="footer" value={footer} />
      <input
        type="hidden"
        name="numberOverride"
        value={quote?.number ? "" : (numberOverride?.trim() ?? "")}
      />
      <input type="hidden" name="date" value={documentDate || todayISO()} />
      <input type="hidden" name="validUntil" value={until} />
      <input type="hidden" name="billing" value={billing} />
      <input type="hidden" name="items" value={serializedItems} />
      <input type="hidden" name="discount" value={discount} />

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
            <QuoteRecipientSection
              customers={customers}
              showCustomerPicker={!fixedCustomerId}
              customerId={customerId}
              onCustomerChange={setCustomerId}
              fixedNumber={quote?.number}
              numberOverride={numberOverride}
              onNumberOverrideChange={setNumberOverride}
              suggestedNumber={suggestedNumber}
              title={title}
              onTitleChange={setTitle}
              billing={billing}
              onBillingChange={setBilling}
              documentDate={documentDate}
              onDocumentDateChange={setDocumentDate}
              until={until}
              onUntilChange={setUntil}
              isSmallBusiness={isSmallBusiness}
            />

            <QuoteTemplatesSection
              headerTemplates={headerTemplates}
              footerTemplates={footerTemplates}
              onApplyHeader={(tpl) => setIntro(renderQuoteTemplate(tpl.body))}
              onApplyFooter={(tpl) => setFooter(renderQuoteTemplate(tpl.body))}
            />
          </>
        )}

        {sidebarTab === "items" && (
          <QuoteItemsTab
            items={items}
            parsedRows={parsedRows}
            articles={articles}
            onAddArticle={addArticle}
            drag={drag}
            onEdit={setEditingPositionIdx}
            onMove={moveRow}
            onRemove={removeRow}
            discountId={discountId}
            discount={discount}
            onDiscountChange={setDiscount}
            invalidDiscount={invalidDiscount}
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

  const introEditorRef = React.useRef<HTMLDivElement | null>(null)
  const footerEditorRef = React.useRef<HTMLDivElement | null>(null)
  const activeEditorTargetRef = React.useRef<"intro" | "footer">("intro")

  const runIntroFormat = (cmd: string, arg?: string) => {
    if (activeEditorTargetRef.current === "footer" && footerEditorRef.current) {
      const updated = applyRichCommandToElement(
        footerEditorRef.current,
        cmd,
        arg
      )
      if (updated !== null) setFooter(updated)
      return
    }
    const updated = applyRichCommandToElement(introEditorRef.current, cmd, arg)
    if (updated !== null) setIntro(updated)
  }

  const document = (
    <QuotePaper
      branding={branding}
      profile={profile}
      senderLine={senderLine}
      metaRows={metaRows}
      showLogo={showLogo}
      showFoldMarks={showFoldMarks}
      showEnvelopeWindow={showEnvelopeWindow}
      onEnvelopeWindowChange={setShowEnvelopeWindow}
      selectedCustomer={selectedCustomer}
      displayNumber={displayQuoteNumber}
      title={title}
      onTitleChange={setTitle}
      intro={intro}
      onIntroChange={setIntro}
      onIntroEditorElement={(el) => {
        introEditorRef.current = el
      }}
      onIntroFocus={() => {
        activeEditorTargetRef.current = "intro"
      }}
      parsedRows={parsedRows}
      articles={articles}
      onAddArticle={addArticle}
      onEditPosition={setEditingPositionIdx}
      onRemovePosition={removeRow}
      totals={{
        subtotal,
        discountCents,
        totalNet,
        taxBreakdown,
        isSmallBusiness,
        totalGross,
        until,
        footer,
        onFooterChange: setFooter,
        onFooterEditorElement: (el) => {
          footerEditorRef.current = el
        },
        onFooterFocus: () => {
          activeEditorTargetRef.current = "footer"
        },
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
        onOpenChange={changeOpen}
        trigger={trigger}
        icon={FileTextIcon}
        title={quote ? "Angebotsentwurf" : "Neues Angebot"}
        badge={<Badge variant="outline">Entwurf</Badge>}
        infoTitle="Angebote einfach erklärt"
        infoDescription="Alles Wichtige rund um Angebote – kurz und ohne Fachchinesisch."
        infoTopics={QUOTE_INFO_TOPICS}
        topBar={
          <QuoteStudioTopBar
            accentHex={branding?.accent}
            onFormatCommand={runIntroFormat}
            showLogo={showLogo}
            onShowLogoChange={setShowLogo}
            showFoldMarks={showFoldMarks}
            onShowFoldMarksChange={setShowFoldMarks}
            showEnvelopeWindow={showEnvelopeWindow}
            onShowEnvelopeWindowChange={setShowEnvelopeWindow}
          />
        }
        footer={
          <QuoteStudioFooter
            totalNet={totalNet}
            totalGross={totalGross}
            onCancel={() => changeOpen(false)}
            formId={formId}
            submitDisabled={invalidDiscount}
            submitLabel={
              quote ? "Entwurf speichern" : "Angebotsentwurf anlegen"
            }
          />
        }
        sidebar={sidebar}
        document={document}
        exactPreview={
          <ServerDocumentPreview
            formId={formId}
            target={
              quote
                ? { kind: "quote", id: quote.id, version: quote.version }
                : { kind: "quote" }
            }
            title="Angebot"
          />
        }
      >
        {editingPositionIdx !== null && editingRow && (
          <PositionEditDialog
            key={`quote-pos-${editingRow.rowKey}`}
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
              optional: editingRow.optional,
              discountMode: editingRow.discountMode,
              discountValue: editingRow.discountValue,
            }}
            taxLockedToZero={isSmallBusiness}
            allowOptional
            allowDiscount
            onSave={(vals) =>
              updateRow(editingPositionIdx, {
                description: vals.description,
                quantity: vals.quantity,
                unit: vals.unit,
                price: vals.price,
                taxRate: vals.taxRate,
                optional: Boolean(vals.optional),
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
