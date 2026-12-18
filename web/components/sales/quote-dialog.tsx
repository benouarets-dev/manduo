"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  ArrowDownIcon,
  ArrowUpIcon,
  FileTextIcon,
  GripVerticalIcon,
  LockIcon,
  PackageIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { DateInput } from "@/components/ui/date-input"
import { ActionForm } from "@/components/action-form"
import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import {
  DocumentStudioDialog,
  StudioToolbarToggle,
  type StudioInfoTopic,
} from "@/components/documents/document-studio-dialog"
import {
  applyRichCommandToElement,
  RichFormatToolbar,
  RichPaperEditor,
} from "@/components/documents/rich-paper-editor"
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
} from "@/components/documents/studio-controls"
import { IdempotencyKey } from "@/components/idempotency-key"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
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
import { smallBusinessTaxNote } from "@/lib/tax-display"
import type { FormState } from "@/lib/form"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import {
  centsToInput,
  discountTaxBases,
  lineDiscount,
  lineNet,
  milliToInput,
  parseDecimal,
} from "@/lib/money"

function divRound(n: bigint, d: bigint) {
  return (n + d / 2n) / d
}

type StudioQuoteRow = {
  articleId: string
  articleNumber?: string
  description: string
  quantity: string
  unit: string
  price: string
  discountMode: "eur" | "percent"
  discountValue: string
  taxRate: number
  optional: boolean
}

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

  const [items, setItems] = React.useState<StudioQuoteRow[]>(() => {
    if (quote?.items && quote.items.length > 0) {
      return quote.items.map((item) => {
        const matched = articles.find(
          (a) => a.id === item.articleId || item.description.startsWith(a.name)
        )
        return {
          articleId: item.articleId || matched?.id || "",
          articleNumber: matched?.number,
          description: item.description,
          quantity: milliToInput(item.quantityMilli),
          unit: item.unit,
          price: centsToInput(item.priceCents),
          discountMode: item.discountPercent ? "percent" : "eur",
          discountValue:
            item.discountPercent || item.discountCents
              ? centsToInput(item.discountPercent || item.discountCents || 0)
              : "",
          taxRate: isSmallBusiness ? 0 : item.taxRate,
          optional: item.optional,
        }
      })
    }
    return []
  })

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

  const [dragIndex, setDragIndex] = React.useState<number | null>(null)
  const [dragOverIndex, setDragOverIndex] = React.useState<number | null>(null)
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

  const parsedRows = items.map((item) => {
    const qty = parseDecimal(item.quantity || "0", 3) ?? 0
    const price = parseDecimal(item.price || "0", 2) ?? 0
    const discount = parseDecimal(item.discountValue || "0", 2) ?? 0
    const priceLine = {
      quantityMilli: qty,
      priceCents: price,
      ...(item.discountMode === "percent"
        ? { discountPercent: discount }
        : { discountCents: discount }),
    }
    const effectiveRate = isSmallBusiness ? 0 : item.taxRate
    const { title: itemTitle, description: itemDesc } =
      splitItemTitleAndDescription(item.description)
    return {
      ...item,
      itemTitle,
      itemDesc,
      priceCents: price,
      lineNet: Number(lineNet(priceLine)),
      lineDiscount: Number(lineDiscount(priceLine)),
      effectiveRate,
    }
  })

  const subtotal = parsedRows.reduce(
    (acc, r) => (r.optional ? acc : acc + r.lineNet),
    0
  )
  const parsedDiscount = parseDecimal(discount || "0", 2)
  const invalidDiscount = parsedDiscount === null || parsedDiscount > subtotal
  const discountCents = invalidDiscount ? 0 : parsedDiscount
  const totalNet = subtotal - discountCents
  const rateTotals = new Map<number, bigint>()
  for (const r of parsedRows) {
    if (!r.optional) {
      rateTotals.set(
        r.effectiveRate,
        (rateTotals.get(r.effectiveRate) ?? 0n) + BigInt(r.lineNet)
      )
    }
  }
  let totalTax = 0
  const taxBreakdown: { rate: number; baseCents: number; taxCents: number }[] =
    []
  for (const [rate, baseCents] of Array.from(
    discountTaxBases(rateTotals, BigInt(discountCents), BigInt(subtotal))
  ).sort((a, b) => b[0] - a[0])) {
    const taxCents = Number(divRound(baseCents * BigInt(rate), 10_000n))
    totalTax += taxCents
    if (rate > 0)
      taxBreakdown.push({ rate, baseCents: Number(baseCents), taxCents })
  }
  const totalGross = totalNet + totalTax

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
      render={<Button size={request ? "sm" : "default"} type="button" />}
    >
      <PlusIcon />
      {request ? "Angebot erstellen" : "Neues Angebot"}
    </DialogPrimitive.Trigger>
  )

  const formId = React.useId()

  const quoteInfoTopics: StudioInfoTopic[] = [
    {
      title: "Festpreis vs. Stundenabrechnung",
      body: "Bei einem Festpreis steht der Gesamtpreis für den vereinbarten Umfang von Anfang an fest – zusätzliche Arbeiten darüber hinaus können später trotzdem als Zusatzleistung nach Stundensatz berechnet werden. Bei Stundenabrechnung zahlst du bzw. dein Kunde nach tatsächlich geleisteter Zeit.",
    },
    {
      title: "Optionale Positionen",
      body: "Eine optionale Position ist wie ein freiwilliges Extra (z. B. ein zusätzlicher Workshop). Sie wird im Angebot gezeigt, zählt aber erst mit, wenn dein Kunde sie auswählt.",
    },
    {
      title: "Was bedeutet „Entwurf“?",
      body: "Solange ein Angebot ein Entwurf ist, sieht der Kunde es noch nicht. Du kannst Preise, Texte und Positionen jederzeit ändern, bevor du es versendest.",
    },
    {
      title: "Logo, Falzmarken & Fenster",
      body: "Mit den Schaltern in der Kopfzeile blendest du dein Firmenlogo, die Knick-Markierungen fürs Falten (DIN 5008) oder eine Hilfs-Box für das Sichtfenster eines Briefumschlags ein oder aus.",
    },
  ]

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
            <StudioSection title="Empfänger &amp; Konditionen">
              {!fixedCustomerId && customers && (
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
                    onChange={setCustomerId}
                    placeholder="Kunde auswählen …"
                    searchPlaceholder="Kunde oder Ansprechpartner suchen …"
                  />
                </StudioField>
              )}

              <StudioField label="Angebotsnummer" htmlFor="quote-studio-number">
                <Input
                  id="quote-studio-number"
                  value={quote?.number ?? numberOverride ?? suggestedNumber}
                  placeholder={suggestedNumber}
                  maxLength={120}
                  readOnly={Boolean(quote?.number)}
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
                label="Angebotstitel"
                htmlFor="quote-studio-title"
                optional
              >
                <input
                  id="quote-studio-title"
                  type="text"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="z. B. Website-Relaunch & CMS"
                  className={studioInputClass}
                />
              </StudioField>

              <StudioField label="Abrechnungsart">
                <SegmentedSwitch
                  value={billing}
                  onChange={setBilling}
                  options={[
                    { value: "fixed", label: "Festpreis" },
                    { value: "hourly", label: "Stundenabrechnung" },
                  ]}
                />
              </StudioField>

              <div className="grid grid-cols-2 gap-2.5">
                <StudioField label="Angebotsdatum" htmlFor="quote-studio-date">
                  <DateInput
                    id="quote-studio-date"
                    value={documentDate}
                    onValueChange={setDocumentDate}
                    className={studioInputClass}
                  />
                </StudioField>
                <StudioField label="Gültig bis" htmlFor="quote-studio-until">
                  <DateInput
                    id="quote-studio-until"
                    value={until}
                    onValueChange={setUntil}
                    className={studioInputClass}
                  />
                </StudioField>
              </div>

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

            <StudioSection
              title="Textvorlagen"
              action={
                <Link
                  href="/settings?tab=text-templates"
                  className="text-[11px] text-muted-foreground hover:text-foreground hover:underline"
                >
                  Verwalten
                </Link>
              }
            >
              <StudioField label="Kopf-Textvorlage (Einleitung)" optional>
                {headerTemplates.length > 0 ? (
                  <SearchableCombobox
                    ariaLabel="Kopf-Textvorlage auswählen"
                    options={headerTemplates.map((t) => ({
                      value: t.id,
                      label: t.name,
                      badge: t.isDefault ? "Standard" : undefined,
                    }))}
                    value=""
                    onChange={(id) => {
                      const tpl = headerTemplates.find((t) => t.id === id)
                      if (tpl) setIntro(renderQuoteTemplate(tpl.body))
                    }}
                    placeholder="Kopf-Text einfügen …"
                    searchPlaceholder="Vorlage suchen …"
                  />
                ) : (
                  <p className="text-[11px] text-muted-foreground">
                    Noch keine Kopf-Textvorlagen angelegt.
                  </p>
                )}
              </StudioField>

              <StudioField label="Fuß-Textvorlage (Schlusstext)" optional>
                {footerTemplates.length > 0 ? (
                  <SearchableCombobox
                    ariaLabel="Fuß-Textvorlage auswählen"
                    options={footerTemplates.map((t) => ({
                      value: t.id,
                      label: t.name,
                      badge: t.isDefault ? "Standard" : undefined,
                    }))}
                    value=""
                    onChange={(id) => {
                      const tpl = footerTemplates.find((t) => t.id === id)
                      if (tpl) setFooter(renderQuoteTemplate(tpl.body))
                    }}
                    placeholder="Fuß-Text einfügen …"
                    searchPlaceholder="Vorlage suchen …"
                  />
                ) : (
                  <p className="text-[11px] text-muted-foreground">
                    Noch keine Fuß-Textvorlagen angelegt.
                  </p>
                )}
              </StudioField>
            </StudioSection>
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
                  const qtyMilli = Math.max(
                    0,
                    parseDecimal(row.quantity || "0", 3) ?? 0
                  )
                  const isDragTarget =
                    dragOverIndex === idx &&
                    dragIndex !== null &&
                    dragIndex !== idx
                  return (
                    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
                    <div
                      key={`${row.articleId}-${idx}`}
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
                            <div className="flex items-center gap-1.5">
                              <span className="truncate font-semibold">
                                {idx + 1}.{" "}
                                {parsed?.itemTitle ||
                                  row.description.split("\n")[0]}
                              </span>
                              {row.optional && (
                                <Badge
                                  variant="outline"
                                  className="shrink-0 text-[10px]"
                                >
                                  Optional
                                </Badge>
                              )}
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
                            aria-label={`Position ${idx + 1} bearbeiten`}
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
                          {formatDocumentQty(qtyMilli, row.unit)} ×{" "}
                          {formatEUR(parsed?.priceCents ?? 0)}
                        </span>
                        <span
                          className={`shrink-0 font-mono font-medium ${
                            row.optional
                              ? "text-muted-foreground line-through"
                              : "text-foreground"
                          }`}
                        >
                          {formatEUR(parsed?.lineNet ?? 0)}
                        </span>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
            <StudioField
              label="Angebotsrabatt netto (€)"
              optional
              htmlFor={discountId}
            >
              <Input
                id={discountId}
                type="text"
                inputMode="decimal"
                value={discount}
                onChange={(event) => setDiscount(event.target.value)}
                placeholder="0,00"
                aria-invalid={invalidDiscount}
                aria-describedby={
                  invalidDiscount ? `${discountId}-error` : undefined
                }
              />
              {invalidDiscount && (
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

  const introPlain = intro
    .replace(/<\/(p|div|li|br)>/gi, "\n")
    .replace(/<[^>]+>/g, "")
  const introExtraLines = Math.max(
    0,
    introPlain
      .split("\n")
      .reduce((acc, l) => acc + Math.max(1, Math.ceil(l.length / 84)), 0) - 2
  )
  const quotePages = paginateDocumentRows(
    parsedRows,
    (row) =>
      2 +
      (row.optional ? 1 : 0) +
      (row.lineDiscount > 0 ? 1 : 0) +
      Math.max(0, Math.ceil(row.description.length / 44) - 1),
    Math.max(6, 15 - introExtraLines),
    28,
    6 + (discountCents > 0 ? 2 : 0) + (isSmallBusiness ? 1 : 0)
  )
  const lastRowPageIdx = quotePages.reduce(
    (acc, slice, idx) => (slice.rows.length > 0 ? idx : acc),
    0
  )

  const document = (
    <div className="flex flex-col gap-6">
      {quotePages.map((slice, pageIdx) => (
        <A4SheetPreview
          key={`quote-page-${pageIdx}`}
          branding={branding}
          profile={profile}
          senderLine={senderLine}
          metaRows={metaRows}
          showLogo={showLogo}
          showFoldMarksOverride={showFoldMarks}
          showEnvelopeWindowOverride={showEnvelopeWindow}
          onEnvelopeWindowChange={setShowEnvelopeWindow}
          pageNumber={pageIdx + 1}
          totalPages={quotePages.length}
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
                Angebot Nr. {displayQuoteNumber}
              </h3>

              {title.trim() && (
                <input
                  type="text"
                  aria-label="Angebotstitel direkt bearbeiten"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  className={`${paperInputClass} mt-2 text-[13px] font-semibold text-slate-900`}
                />
              )}

              <div
                onFocus={() => {
                  activeEditorTargetRef.current = "intro"
                }}
              >
                <RichPaperEditor
                  onEditorElement={(el) => {
                    introEditorRef.current = el
                  }}
                  ariaLabel="Einleitungstext direkt bearbeiten"
                  value={intro}
                  onChange={setIntro}
                  placeholder="Sehr geehrte Damen und Herren, vielen Dank für Ihre Anfrage. Gerne unterbreiten wir Ihnen folgendes Angebot:"
                  className="mt-2.5 text-[12px] leading-[1.5] text-slate-800"
                />
              </div>
            </>
          )}

          {(pageIdx === 0 || slice.rows.length > 0) && (
            <div
              className={`group/table relative ${pageIdx === 0 ? "mt-5" : ""}`}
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
                    const qtyMilli = Math.max(
                      0,
                      parseDecimal(row.quantity || "0", 3) ?? 0
                    )
                    return (
                      // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung; Tastatur nutzt Bearbeiten- und Sortierknöpfe der Zeile
                      <div
                        key={`${row.articleId}-${idx}`}
                        onClick={() => setEditingPositionIdx(idx)}
                        title="Klicken zum Bearbeiten"
                        className="group/row relative -mx-1 grid cursor-pointer grid-cols-[26px_1fr_92px_94px_98px] items-start gap-x-2 rounded px-1 py-2.5 text-[11.5px] leading-[1.45] text-slate-900 transition-colors hover:bg-muted/70"
                      >
                        <span className="font-bold tabular-nums">
                          {idx + 1}.
                        </span>
                        <div className="min-w-0">
                          <div className="font-bold text-slate-900">
                            {row.itemTitle}
                          </div>
                          {row.optional && (
                            <div className="mt-1 text-[10.5px] text-slate-500 italic">
                              Optional · separat
                            </div>
                          )}
                        </div>
                        <div className="text-right tabular-nums">
                          {formatDocumentQty(qtyMilli, row.unit)}
                        </div>
                        <div className="text-right tabular-nums">
                          {formatEUR(row.priceCents)}
                        </div>
                        <div
                          className={`text-right tabular-nums ${row.optional ? "text-slate-500" : ""}`}
                        >
                          <div
                            className={
                              row.optional ? "line-through" : undefined
                            }
                          >
                            {formatEUR(row.lineNet)}
                          </div>
                        </div>
                        {row.lineDiscount > 0 && (
                          <PaperPositionDiscount
                            cents={row.lineDiscount}
                            basisPoints={
                              row.discountMode === "percent"
                                ? (parseDecimal(row.discountValue, 2) ??
                                  undefined)
                                : undefined
                            }
                          />
                        )}
                        {row.itemDesc && (
                          <div className="col-start-2 col-end-6 mt-1 min-w-0 text-[11px] leading-[1.45] wrap-anywhere whitespace-pre-wrap text-slate-600">
                            {row.itemDesc}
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
              {discountCents > 0 && (
                <>
                  <div className="flex justify-between">
                    <span>Zwischensumme netto</span>
                    <span className="tabular-nums">{formatEUR(subtotal)}</span>
                  </div>
                  <div className="flex justify-between font-medium">
                    <span>Angebotsrabatt (netto)</span>
                    <span className="tabular-nums">
                      {formatEUR(-discountCents)}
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
                  <span>Umsatzsteuer {t.rate / 100} %</span>
                  <span className="tabular-nums">{formatEUR(t.taxCents)}</span>
                </div>
              ))}
              {isSmallBusiness && (
                <p className="text-[11.5px]">{smallBusinessTaxNote}</p>
              )}
              <div className="flex justify-between">
                <span>Gesamtbetrag brutto</span>
                <span className="font-bold tabular-nums">
                  {formatEUR(totalGross)}
                </span>
              </div>
              <div className="mt-5 text-[11.5px] leading-[1.5] text-slate-900">
                <p>
                  Dieses Angebot ist gültig bis zum{" "}
                  {until ? formatDate(until) : "–"}.
                </p>
                <div
                  onFocus={() => {
                    activeEditorTargetRef.current = "footer"
                  }}
                >
                  <RichPaperEditor
                    onEditorElement={(el) => {
                      footerEditorRef.current = el
                    }}
                    ariaLabel="Fußtext direkt bearbeiten"
                    value={footer}
                    onChange={setFooter}
                    placeholder="Optionaler Schlusstext (oder links aus Fuß-Textvorlage einfügen) …"
                    className="mt-2.5 text-[11.5px] leading-[1.5] text-slate-800"
                  />
                </div>
                <p className="mt-3">Mit freundlichen Grüßen</p>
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
        onOpenChange={changeOpen}
        trigger={trigger}
        icon={FileTextIcon}
        title={quote ? "Angebotsentwurf" : "Neues Angebot"}
        badge={<Badge variant="outline">Entwurf</Badge>}
        infoTitle="Angebote einfach erklärt"
        infoDescription="Alles Wichtige rund um Angebote – kurz und ohne Fachchinesisch."
        infoTopics={quoteInfoTopics}
        topBar={
          <div className="flex flex-wrap items-center gap-2">
            <RichFormatToolbar
              accentHex={branding?.accent}
              onCommand={runIntroFormat}
            />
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
              <div className="flex items-center gap-1.5">
                <span className="text-muted-foreground">Gesamt brutto:</span>
                <span className="font-mono text-sm font-semibold tabular-nums">
                  {formatEUR(totalGross)}
                </span>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => changeOpen(false)}
              >
                Abbrechen
              </Button>
              <Button
                type="submit"
                form={formId}
                size="sm"
                disabled={invalidDiscount}
              >
                {quote ? "Entwurf speichern" : "Angebotsentwurf anlegen"}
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
            key={`quote-pos-${editingPositionIdx}-${editingRow.articleId}`}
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
