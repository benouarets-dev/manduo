"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  FilePlus2Icon,
  MailIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
} from "lucide-react"
import * as React from "react"

import { DateInput } from "@/components/ui/date-input"
import { createBusinessLetters, updateBusinessLetter } from "./letter-actions"
import { ActionForm } from "@/components/action-form"
import {
  A4_CONT_CONTENT_HEIGHT,
  A4_PAGE1_CONTENT_HEIGHT,
  A4SheetPreview,
} from "@/components/billing/a4-sheet-preview"
import {
  DocumentStudioDialog,
  StudioToolbarToggle,
  type StudioInfoTopic,
} from "@/components/documents/document-studio-dialog"
import {
  applyRichCommandToElement,
  extractOverflowFromPage,
  focusEditorAtBoundary,
  isRichHtmlEmpty,
  joinPagesToBody,
  RichFormatToolbar,
  RichPaperEditor,
  splitBodyIntoPages,
} from "@/components/documents/rich-paper-editor"
import {
  HeaderSenderControls,
  paperInputClass,
  SearchableCombobox,
  SegmentedSwitch,
  StudioField,
  studioInputClass,
  StudioSection,
  StudioSidebarTabs,
  SwitchRow,
} from "@/components/documents/studio-controls"
import { IconTip } from "@/components/icon-tip"
import type { BillingProfile } from "@/components/settings/billing-profile"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import type { Branding, BusinessLetter, Member, TextTemplate } from "@/lib/api"
import { formatDate } from "@/lib/dates"

type LetterCustomerOption = {
  id: string
  name: string
  primaryContact?: string
  number?: string
  street?: string
  postalCode?: string
  city?: string
}

const CLOSING_ESTIMATED_PX = 82

/**
 * Full-Page Geschäftsbrief-Studio (wie die Einstellungen):
 * - Links: Strukturierte Steuerung (Empfänger, Datum/Zeichen, Vorlagen, Kopfzeile & Absender).
 * - Oben rechts neben dem X: Rich-Text-Formatierungsleiste (+ Neue Seite).
 * - Rechts darunter: Echte, voneinander unabhängige DIN-5008-A4-Einzelseiten – kein einzelner
 *   Textblock über mehrere Seiten. Überlaufender Text fließt automatisch und stabil von
 *   Seite 1 → 2 → 3 → … weiter; „Mit freundlichen Grüßen“ wandert immer sauber mit.
 */
export function LetterCreateDialog({
  customers,
  members = [],
  branding,
  profile,
  templates,
  defaultDate,
  defaultOurRef,
  nextLetterRef,
  letter,
  open: controlledOpen,
  onOpenChange,
}: {
  customers: LetterCustomerOption[]
  members?: Member[]
  branding: Branding | null
  profile: BillingProfile | null
  templates: TextTemplate[]
  defaultDate: string
  defaultOurRef?: string
  nextLetterRef?: string | null
  /** Vorhandener Entwurf zum Bearbeiten (nur wenn status === "draft"). */
  letter?: BusinessLetter
  /** Von außen gesteuert, etwa aus einem Zeilenmenü; dann ohne eigenen Knopf. */
  open?: boolean
  onOpenChange?: (open: boolean) => void
}) {
  const isEdit = Boolean(letter)
  const [ownOpen, setOwnOpen] = React.useState(false)
  const open = controlledOpen ?? ownOpen
  const setOpen = onOpenChange ?? setOwnOpen
  const [kind, setKind] = React.useState<"single" | "bulk">(
    letter?.kind === "bulk" ? "bulk" : "single"
  )
  const initialCustomerId = letter?.customerId ?? customers[0]?.id ?? ""
  const initialCustomer = customers.find((c) => c.id === initialCustomerId)

  const [customerId, setCustomerId] = React.useState(initialCustomerId)
  const [recipientContact, setRecipientContact] = React.useState(
    letter?.recipientContact ?? initialCustomer?.primaryContact ?? ""
  )
  const [selectedIds, setSelectedIds] = React.useState<string[]>(
    customers.slice(0, 2).map((c) => c.id)
  )
  const [allActive, setAllActive] = React.useState(false)
  const [batchTitle, setBatchTitle] = React.useState(letter?.batchTitle ?? "")
  const [subject, setSubject] = React.useState(letter?.subject ?? "")
  const [salutation, setSalutation] = React.useState(
    letter?.salutation ?? "Sehr geehrte Damen und Herren,"
  )
  // Jede DIN-A4-Seite hält ihren eigenen unabhängigen HTML-Inhalt!
  const [pages, setPages] = React.useState<string[]>(() =>
    splitBodyIntoPages(letter?.body ?? "")
  )
  const [closingOnExtraPage, setClosingOnExtraPage] = React.useState(false)
  const [activePageIdx, setActivePageIdx] = React.useState(0)
  const [closing, setClosing] = React.useState(
    letter?.closing ?? "Mit freundlichen Grüßen"
  )
  const [senderName, setSenderName] = React.useState(
    letter?.senderName || profile?.contact || branding?.ownerName || ""
  )
  const [letterDate, setLetterDate] = React.useState(
    letter?.letterDate || defaultDate
  )
  const [ourRef, setOurRef] = React.useState(
    letter?.ourRef || defaultOurRef || ""
  )
  const [visibility, setVisibility] = React.useState<"internal" | "customer">(
    letter?.visibility === "customer" ? "customer" : "internal"
  )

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

  const editorRefs = React.useRef<Map<number, HTMLDivElement>>(new Map())
  const pageFlowRefs = React.useRef<Map<number, HTMLDivElement>>(new Map())
  const pendingFocusRef = React.useRef<{
    pageIdx: number
    pos: "start" | "end"
  } | null>(null)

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

  const handleCustomerChange = (nextId: string) => {
    setCustomerId(nextId)
    const next = customers.find((c) => c.id === nextId)
    setRecipientContact(next?.primaryContact ?? "")
  }

  const toggleBulkCustomer = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]
    )
  }

  const previewRecipient =
    kind === "single" || isEdit
      ? (customers.find((c) => c.id === customerId) ?? customers[0])
      : (customers.find((c) => selectedIds.includes(c.id)) ?? customers[0])

  const action = letter
    ? updateBusinessLetter.bind(null, letter.id)
    : createBusinessLetters

  const metaRows = [
    {
      label: "Referenz",
      value: (
        <span className="font-mono text-[10.5px]">
          {letter?.number || nextLetterRef || `${new Date().getFullYear()}0001`}
        </span>
      ),
    },
    { label: "Datum", value: letterDate ? formatDate(letterDate) : "–" },
    ...(ourRef ? [{ label: "Unser Zeichen", value: ourRef }] : []),
    ...(previewRecipient?.number
      ? [{ label: "Ihre Kundennummer", value: previewRecipient.number }]
      : []),
    ...(senderName
      ? [{ label: "Ihr Ansprechpartner", value: senderName }]
      : []),
  ]

  // Prüfe nach jedem Inhalts-Update eigenständig jede einzelne DIN-A4-Seite auf Überlauf.
  React.useLayoutEffect(() => {
    if (!open) return

    const id = requestAnimationFrame(() => {
      // 1. Falls ein ausstehender Fokuswechsel (z. B. nach Seitenumbruch) ansteht, ausführen.
      if (pendingFocusRef.current) {
        const target = pendingFocusRef.current
        const targetEl = editorRefs.current.get(target.pageIdx)
        if (targetEl) {
          pendingFocusRef.current = null
          setActivePageIdx(target.pageIdx)
          focusEditorAtBoundary(targetEl, target.pos)
        }
      }

      // 2. Seite für Seite eigenständig gegen ihre reale unskalierte A4-Inhaltshöhe prüfen.
      //    Gemessen wird am auto-height Flow-Wrapper (ohne feste CSS-Höhe und ohne Grußformel),
      //    damit ein Umbruch wirklich erst passiert, wenn der Text unten am Seitenrand ankommt.
      for (let i = 0; i < pages.length; i++) {
        const flowEl = pageFlowRefs.current.get(i)
        const editorEl = editorRefs.current.get(i)
        if (!flowEl || !editorEl) continue

        const maxH =
          i === 0 ? A4_PAGE1_CONTENT_HEIGHT - 8 : A4_CONT_CONTENT_HEIGHT - 8
        const isLast = i === pages.length - 1

        const overflow = extractOverflowFromPage(flowEl, editorEl, maxH)
        if (overflow) {
          const movedIsBlankLine = isRichHtmlEmpty(overflow.movedHtml)
          setPages((prev) => {
            const next = [...prev]
            next[i] = overflow.remainingHtml
            const existingNext = next[i + 1] ?? ""
            if (!existingNext && movedIsBlankLine) {
              // Neuer Umbruch per Enter am Seitenende: nächste Seite sauber oben beginnen
              next[i + 1] = ""
            } else {
              next[i + 1] = existingNext
                ? `${overflow.movedHtml}${existingNext}`
                : overflow.movedHtml
            }
            return next
          })
          setClosingOnExtraPage(false)
          if (overflow.caretWasInMoved) {
            pendingFocusRef.current = {
              pageIdx: i + 1,
              pos: movedIsBlankLine ? "start" : "end",
            }
          }
          return
        }

        if (isLast) {
          const needsExtraForClosing =
            flowEl.offsetHeight + CLOSING_ESTIMATED_PX > maxH
          setClosingOnExtraPage((prev) =>
            prev === needsExtraForClosing ? prev : needsExtraForClosing
          )
        }
      }
    })

    return () => cancelAnimationFrame(id)
  }, [open, pages, closing, senderName, subject, salutation])

  const updatePageHtml = (pageIdx: number, html: string) => {
    setPages((prev) => {
      if (prev[pageIdx] === html) return prev
      const next = [...prev]
      next[pageIdx] = html
      return next
    })
  }

  const addNewPage = () => {
    const nextIdx = pages.length
    setPages((prev) => [...prev, ""])
    setClosingOnExtraPage(false)
    pendingFocusRef.current = { pageIdx: nextIdx, pos: "start" }
  }

  const removePage = (pageIdx: number) => {
    if (pageIdx <= 0 || pages.length <= 1) return
    setPages((prev) => prev.filter((_, idx) => idx !== pageIdx))
    pendingFocusRef.current = { pageIdx: pageIdx - 1, pos: "end" }
  }

  const handlePageKeyDown = (
    pageIdx: number,
    e: React.KeyboardEvent<HTMLDivElement>
  ) => {
    if (
      e.key === "Backspace" &&
      pageIdx > 0 &&
      isRichHtmlEmpty(pages[pageIdx] ?? "")
    ) {
      e.preventDefault()
      removePage(pageIdx)
    }
  }

  const runTopBarFormat = (cmd: string, arg?: string) => {
    const idx = Math.min(activePageIdx, Math.max(0, pages.length - 1))
    const el = editorRefs.current.get(idx) ?? editorRefs.current.get(0) ?? null
    const updated = applyRichCommandToElement(el, cmd, arg)
    if (updated !== null) {
      updatePageHtml(idx, updated)
    }
  }

  const serializedBody = joinPagesToBody(pages)
  const totalPages = pages.length + (closingOnExtraPage ? 1 : 0)

  const trigger =
    controlledOpen !== undefined ? null : isEdit ? (
      <IconTip label="Brief-Entwurf bearbeiten">
        <DialogPrimitive.Trigger
          render={<Button variant="ghost" size="icon-sm" type="button" />}
        >
          <PencilIcon />
        </DialogPrimitive.Trigger>
      </IconTip>
    ) : (
      <DialogPrimitive.Trigger
        render={<Button type="button" data-shortcut="new" />}
      >
        <PlusIcon />
        Schreiben erstellen
      </DialogPrimitive.Trigger>
    )

  const topBar = (
    <RichFormatToolbar
      accentHex={branding?.accent}
      onCommand={runTopBarFormat}
      extra={
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7 gap-1.5 px-2.5 text-xs"
            onClick={addNewPage}
          >
            <FilePlus2Icon className="size-3.5" />
            Neue Seite
          </Button>
          <span className="hidden text-xs text-muted-foreground tabular-nums sm:inline">
            Seite {Math.min(activePageIdx + 1, totalPages)} von {totalPages}
          </span>
        </div>
      }
    />
  )

  const formId = React.useId()
  const [sidebarTab, setSidebarTab] = React.useState<
    "general" | "content" | "sender"
  >("general")

  const letterInfoTopics: StudioInfoTopic[] = [
    {
      title: "Einzelbrief vs. Massenbrief",
      body: "Ein Einzelbrief geht an genau einen Kunden. Mit einem Massenbrief schreibst du denselben Text einmal und Manduo erstellt daraus für jeden ausgewählten Kunden automatisch einen eigenen Brief mit persönlicher Anschrift.",
    },
    {
      title: "Mehrere Seiten & Grußformel",
      body: "Wenn dein Text länger als eine Seite wird, legt Manduo automatisch eine Folgeseite an und verschiebt „Mit freundlichen Grüßen“ ans Ende. Über „Neue Seite“ kannst du auch selbst eine neue Seite beginnen.",
    },
    {
      title: "Sichtbarkeit im Kundenportal",
      body: "Wenn du „Im Kundenportal anzeigen“ aktivierst, kann der Kunde den Brief nach dem Versenden direkt in seinem Kundenbereich ansehen und als PDF herunterladen.",
    },
    {
      title: "Logo, Falzmarken & Fenster",
      body: "Die Schalter in der Fußzeile blenden dein Firmenlogo, die Knick-Markierungen fürs Falten oder die Hilfs-Markierung für das Sichtfenster eines Briefumschlags ein oder aus.",
    },
  ]

  const sidebar = (
    <ActionForm
      id={formId}
      action={action}
      onSuccess={() => setOpen(false)}
      submit={isEdit ? "Entwurf speichern" : "Brief-Entwurf speichern"}
      className="flex min-h-0 flex-1 flex-col overflow-hidden"
      footer={<></>}
    >
      <input type="hidden" name="kind" value={kind} />
      <input type="hidden" name="batchTitle" value={batchTitle} />
      <input type="hidden" name="customerId" value={customerId} />
      <input
        type="hidden"
        name="customerIdsJson"
        value={JSON.stringify(selectedIds)}
      />
      {allActive && (
        <input type="hidden" name="allActiveCustomers" value="on" />
      )}
      <input type="hidden" name="recipientContact" value={recipientContact} />
      <input type="hidden" name="subject" value={subject} />
      <input type="hidden" name="salutation" value={salutation} />
      <input type="hidden" name="body" value={serializedBody} />
      <input type="hidden" name="closing" value={closing} />
      <input type="hidden" name="senderName" value={senderName} />
      <input type="hidden" name="letterDate" value={letterDate} />
      <input type="hidden" name="ourRef" value={ourRef} />
      <input type="hidden" name="visibility" value={visibility} />

      <StudioSidebarTabs
        value={sidebarTab}
        onChange={setSidebarTab}
        tabs={[
          { id: "general", label: "Allgemein" },
          { id: "content", label: "Inhalt & Vorlage" },
          { id: "sender", label: "Absender" },
        ]}
      />

      <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
        {sidebarTab === "general" && (
          <>
            {!isEdit && (
              <SegmentedSwitch
                value={kind}
                onChange={setKind}
                options={[
                  { value: "single", label: "Einzelbrief" },
                  { value: "bulk", label: "Massenbrief" },
                ]}
              />
            )}

            <StudioSection title="Empfänger">
              {kind === "single" || isEdit ? (
                <>
                  <StudioField label="Kunde">
                    <SearchableCombobox
                      ariaLabel="Empfänger auswählen"
                      options={customers.map((c) => ({
                        value: c.id,
                        label: c.name,
                        sublabel: [c.primaryContact, c.city]
                          .filter(Boolean)
                          .join(" · "),
                        badge: c.number || undefined,
                      }))}
                      value={customerId}
                      onChange={handleCustomerChange}
                      placeholder="Empfänger auswählen …"
                      searchPlaceholder="Kunde, Nummer oder Ort suchen …"
                    />
                  </StudioField>
                  <StudioField
                    label="Ansprechpartner beim Empfänger"
                    htmlFor="letter-studio-contact"
                    optional
                  >
                    <input
                      id="letter-studio-contact"
                      type="text"
                      value={recipientContact}
                      onChange={(e) => setRecipientContact(e.target.value)}
                      placeholder="z. B. Max Mustermann"
                      className={studioInputClass}
                    />
                  </StudioField>
                </>
              ) : (
                <div className="flex flex-col gap-3">
                  <StudioField label="Bezeichnung der Serie">
                    <input
                      type="text"
                      value={batchTitle}
                      onChange={(e) => setBatchTitle(e.target.value)}
                      placeholder="z. B. Kundeninfo Q1"
                      className={studioInputClass}
                    />
                  </StudioField>
                  <SwitchRow
                    label={`Alle aktiven Kunden (${customers.length})`}
                    checked={allActive}
                    onCheckedChange={setAllActive}
                  />
                  {!allActive && (
                    <div className="max-h-36 space-y-1.5 overflow-y-auto rounded-lg border bg-muted/20 p-2.5 text-xs">
                      {customers.map((c) => (
                        <label
                          key={c.id}
                          className="flex cursor-pointer items-center gap-2"
                        >
                          <Checkbox
                            checked={selectedIds.includes(c.id)}
                            onCheckedChange={() => toggleBulkCustomer(c.id)}
                          />
                          <span className="truncate">{c.name}</span>
                        </label>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </StudioSection>
          </>
        )}

        {sidebarTab === "content" && (
          <StudioSection title="Datum, Zeichen &amp; Vorlage">
            <div className="grid grid-cols-2 gap-2.5">
              <StudioField label="Datum" htmlFor="letter-studio-date">
                <DateInput
                  id="letter-studio-date"
                  value={letterDate}
                  onValueChange={setLetterDate}
                  className={studioInputClass}
                />
              </StudioField>
              <StudioField label="Unser Zeichen" htmlFor="letter-studio-ref">
                <input
                  id="letter-studio-ref"
                  type="text"
                  value={ourRef}
                  onChange={(e) => setOurRef(e.target.value)}
                  placeholder="BB-1000"
                  className={`${studioInputClass} font-mono`}
                />
              </StudioField>
            </div>

            {templates.length > 0 && (
              <StudioField label="Textvorlage einfügen" optional>
                <SearchableCombobox
                  ariaLabel="Textvorlage auswählen"
                  options={templates.map((t) => ({
                    value: t.id,
                    label: t.name,
                  }))}
                  value=""
                  onChange={(id) => {
                    const tpl = templates.find((t) => t.id === id)
                    if (tpl) {
                      setPages(splitBodyIntoPages(tpl.body))
                      setActivePageIdx(0)
                    }
                  }}
                  placeholder="Vorlage auswählen …"
                  searchPlaceholder="Vorlage suchen …"
                />
              </StudioField>
            )}

            <SwitchRow
              label="Im Kundenportal anzeigen"
              description="Kunde kann das Schreiben im Portal einsehen"
              checked={visibility === "customer"}
              onCheckedChange={(checked) =>
                setVisibility(checked ? "customer" : "internal")
              }
            />
          </StudioSection>
        )}

        {sidebarTab === "sender" && (
          <HeaderSenderControls
            members={members}
            selectedSenderName={senderName}
            selectedOurRef={ourRef}
            onSelectSender={(name, ref) => {
              setSenderName(name)
              setOurRef(ref)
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

  const closingBlock = (
    <div data-closing-block="true" className="mt-6 flex flex-col gap-2">
      <input
        type="text"
        aria-label="Grußformel"
        value={closing}
        onChange={(e) => setClosing(e.target.value)}
        placeholder="Mit freundlichen Grüßen"
        className={`${paperInputClass} text-[12.5px] text-slate-900`}
      />
      <input
        type="text"
        aria-label="Unterschrift / Name"
        value={senderName}
        onChange={(e) => setSenderName(e.target.value)}
        placeholder="Ihr Name"
        className={`${paperInputClass} text-[12.5px] text-slate-900`}
      />
    </div>
  )

  const recipientNode = (
    <>
      <p className="font-medium">
        {previewRecipient?.name || "Empfänger links wählen …"}
      </p>
      {recipientContact && <p>{recipientContact}</p>}
      {previewRecipient?.street && <p>{previewRecipient.street}</p>}
      {(previewRecipient?.postalCode || previewRecipient?.city) && (
        <p>
          {[previewRecipient.postalCode, previewRecipient.city]
            .filter(Boolean)
            .join(" ")}
        </p>
      )}
      <p>Deutschland</p>
    </>
  )

  const documentNode = (
    <div className="flex flex-col gap-6">
      {pages.map((pageHtml, pageIdx) => {
        const isFirst = pageIdx === 0
        const isLastEditable = pageIdx === pages.length - 1
        return (
          <A4SheetPreview
            key={`letter-page-${pageIdx}`}
            branding={branding}
            profile={profile}
            senderLine={senderLine}
            metaRows={metaRows}
            showLogo={showLogo}
            showFoldMarksOverride={showFoldMarks}
            showEnvelopeWindowOverride={showEnvelopeWindow}
            onEnvelopeWindowChange={setShowEnvelopeWindow}
            pageNumber={pageIdx + 1}
            totalPages={totalPages}
            continuation={!isFirst}
            recipient={recipientNode}
            headerExtra={
              !isFirst ? (
                <button
                  type="button"
                  onClick={() => removePage(pageIdx)}
                  className="inline-flex items-center gap-1 text-xs text-destructive hover:underline"
                >
                  <Trash2Icon className="size-3" />
                  Seite entfernen
                </button>
              ) : undefined
            }
          >
            {/* Auto-height Flow-Wrapper: echte Inhaltshöhe (ohne feste Seitenhöhe & ohne Grußformel) */}
            <div
              ref={(el) => {
                if (el) pageFlowRefs.current.set(pageIdx, el)
                else pageFlowRefs.current.delete(pageIdx)
              }}
            >
              {isFirst && (
                <>
                  <input
                    type="text"
                    aria-label="Betreff"
                    value={subject}
                    onChange={(e) => setSubject(e.target.value)}
                    placeholder="Betreff direkt hier schreiben …"
                    className={`${paperInputClass} text-[19px] font-bold tracking-tight text-slate-900`}
                  />

                  <input
                    type="text"
                    aria-label="Anrede"
                    value={salutation}
                    onChange={(e) => setSalutation(e.target.value)}
                    placeholder="Sehr geehrte Damen und Herren,"
                    className={`${paperInputClass} mt-5 text-[12.5px] text-slate-900`}
                  />
                </>
              )}

              <RichPaperEditor
                onEditorElement={(el) => {
                  if (el) editorRefs.current.set(pageIdx, el)
                  else editorRefs.current.delete(pageIdx)
                }}
                value={pageHtml}
                onChange={(html) => updatePageHtml(pageIdx, html)}
                onFocusEditor={() => setActivePageIdx(pageIdx)}
                onKeyDown={(e) => handlePageKeyDown(pageIdx, e)}
                ariaLabel={`Brieftext Seite ${pageIdx + 1}`}
                placeholder={
                  isFirst
                    ? "Brieftext direkt auf dem DIN-5008-Blatt schreiben …"
                    : `Fortsetzung auf Seite ${pageIdx + 1} …`
                }
                className={`${isFirst ? "mt-3" : ""} text-[12.5px] leading-[1.55] text-slate-900`}
              />
            </div>

            {isLastEditable && !closingOnExtraPage && closingBlock}
          </A4SheetPreview>
        )
      })}

      {closingOnExtraPage && (
        <A4SheetPreview
          key="letter-page-closing"
          branding={branding}
          profile={profile}
          senderLine={senderLine}
          metaRows={metaRows}
          showLogo={showLogo}
          showFoldMarksOverride={showFoldMarks}
          showEnvelopeWindowOverride={showEnvelopeWindow}
          onEnvelopeWindowChange={setShowEnvelopeWindow}
          pageNumber={totalPages}
          totalPages={totalPages}
          continuation
          recipient={recipientNode}
        >
          {closingBlock}
        </A4SheetPreview>
      )}
    </div>
  )

  return (
    <DocumentStudioDialog
      open={open}
      onOpenChange={setOpen}
      trigger={trigger}
      icon={MailIcon}
      title={
        isEdit
          ? `Brief-Entwurf (Ref. ${letter?.number})`
          : "Neuer Geschäftsbrief"
      }
      badge={<Badge variant="outline">Entwurf</Badge>}
      infoTitle="Geschäftsbriefe einfach erklärt"
      infoDescription="Kurze Erklärung aller Optionen – ohne Fachbegriffe."
      infoTopics={letterInfoTopics}
      topBar={topBar}
      footer={
        <>
          <div className="flex flex-wrap items-center gap-2">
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
            <span className="ml-1 text-xs text-muted-foreground tabular-nums">
              {totalPages} {totalPages === 1 ? "Seite" : "Seiten"}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <DialogPrimitive.Close
              render={<Button type="button" variant="ghost" size="sm" />}
            >
              Abbrechen
            </DialogPrimitive.Close>
            <Button type="submit" form={formId} size="sm">
              {isEdit
                ? "Änderungen speichern"
                : kind === "bulk"
                  ? "Massenbrief-Entwürfe anlegen"
                  : "Brief-Entwurf speichern"}
            </Button>
          </div>
        </>
      }
      sidebar={sidebar}
      document={documentNode}
      exactPreview={
        <ServerDocumentPreview
          formId={formId}
          target={
            letter ? { kind: "letter", id: letter.id } : { kind: "letter" }
          }
          title="Geschäftsbrief"
        />
      }
    />
  )
}
