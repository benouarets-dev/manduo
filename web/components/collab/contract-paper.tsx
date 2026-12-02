"use client"

import * as React from "react"

import { StationeryFooter } from "@/components/billing/a4-sheet-preview"
import {
  markSectionHeadings,
  RichPaperEditor,
} from "@/components/documents/rich-paper-editor"
import type { BillingProfile, Branding } from "@/lib/api"

import type { PlaceholderDisplay } from "./contract-placeholders"

/*
 * Maße des Vertrags-PDFs (API: buildContractPDF/RenderFlowBody) in CSS-Pixeln, 1 mm = 96/25,4 px.
 * Alle Abstände und der Seitenumbruch folgen denselben Regeln wie der Renderer, damit der
 * Editor Seite für Seite dem gespeicherten PDF entspricht.
 */
const MM = 96 / 25.4
const PAGE_W = 210 * MM
const PAGE_H = 297 * MM
const SHEET_GAP = 28
const PITCH = PAGE_H + SHEET_GAP
const MARGIN_LEFT = 25 * MM
const MARGIN_RIGHT = 20 * MM
const CONTENT_W = 165 * MM
const TOP_FIRST = 36 * MM
const TOP_CONT = 48 * MM
const CONTENT_END = 256 * MM
const LINE = 5.6 * MM
const SECTION_GAP = LINE * 1.2
const FIELD_W = 45 * MM
/** fpdf setzt die Grundlinie um 0,0467 × Schriftgröße höher als der Browser. */
const baseline = (px: number) => `translateY(${(-0.0467 * px).toFixed(3)}px)`

export type ContractPaperHandle = {
  /** Fügt HTML an der zuletzt gesetzten Schreibmarke ein. */
  insertHTML: (html: string) => void
  /** Fügt einen Platzhalter als Chip ein. */
  insertPlaceholder: (key: string) => void
  editor: () => HTMLDivElement | null
}

function applyChip(chip: HTMLElement, key: string, d: PlaceholderDisplay) {
  chip.setAttribute("data-ph", key)
  chip.setAttribute("contenteditable", "false")
  if (d.field) {
    chip.setAttribute("data-field", "true")
    chip.title = `${d.label} – füllt die unterzeichnende Person aus`
    chip.style.width = `${FIELD_W}px`
    if (chip.textContent) chip.textContent = ""
  } else {
    chip.removeAttribute("data-field")
    chip.style.removeProperty("width")
    chip.title = `{{${key}}} · ${d.label}`
    if (chip.textContent !== d.text) chip.textContent = d.text
  }
}

/** Ersetzt {{schluessel}} im Text durch Chips mit dem Wert und hält bestehende Chips aktuell. */
function decoratePlaceholders(
  root: HTMLElement,
  values: Record<string, PlaceholderDisplay>,
  convertText: boolean
) {
  for (const chip of root.querySelectorAll<HTMLElement>("[data-ph]")) {
    const key = chip.getAttribute("data-ph") ?? ""
    const d = values[key]
    if (d) applyChip(chip, key, d)
    else chip.replaceWith(document.createTextNode(`{{${key}}}`))
  }
  if (!convertText) return
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const nodes: Text[] = []
  while (walker.nextNode()) nodes.push(walker.currentNode as Text)
  for (const node of nodes) {
    const text = node.data
    const re = /\{\{([a-z0-9_]+)\}\}/g
    let match: RegExpExecArray | null
    let last = 0
    const parts: (string | HTMLElement)[] = []
    while ((match = re.exec(text))) {
      const d = values[match[1]]
      if (!d) continue
      parts.push(text.slice(last, match.index))
      const chip = document.createElement("span")
      applyChip(chip, match[1], d)
      parts.push(chip)
      last = match.index + match[0].length
    }
    if (parts.length === 0) continue
    parts.push(text.slice(last))
    node.replaceWith(...parts.filter((p) => p !== ""))
  }
}

/** Mehrzeiliges Eingabefeld, das wie Text umbricht und mitwächst. */
function PaperTextarea({
  value,
  onChange,
  className,
  style,
  placeholder,
  ariaLabel,
}: {
  value: string
  onChange: (value: string) => void
  className?: string
  style?: React.CSSProperties
  placeholder?: string
  ariaLabel: string
}) {
  const ref = React.useRef<HTMLTextAreaElement>(null)
  React.useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    el.style.height = "0px"
    el.style.height = `${el.scrollHeight}px`
  })
  return (
    <textarea
      ref={ref}
      rows={1}
      aria-label={ariaLabel}
      value={value}
      placeholder={placeholder}
      onChange={(e) => onChange(e.target.value.replace(/\n/g, " "))}
      className={`block w-full resize-none overflow-hidden border-0 bg-transparent p-0 text-center outline-none placeholder:text-slate-400 hover:ring-1 hover:ring-sky-400/50 focus:ring-1 focus:ring-sky-500/70 ${className ?? ""}`}
      style={style}
    />
  )
}

export const ContractPaper = React.forwardRef<
  ContractPaperHandle,
  {
    body: string
    onBodyChange: (html: string) => void
    title: string
    onTitleChange: (value: string) => void
    subtitle: string
    onSubtitleChange: (value: string) => void
    providerLine: string
    customerLine: string
    partiesIntro: string
    onPartiesIntroChange: (value: string) => void
    providerRoleLabel: string
    customerRoleLabel: string
    placeholders: Record<string, PlaceholderDisplay>
    showSignatureBlock: boolean
    signatureDateLine: string
    providerSigner: string
    customerSigner: string
    footer: { kind: "compact"; lines: string[] } | { kind: "stationery" }
    branding: Branding | null
    profile: BillingProfile | null
    showLogo: boolean
    showFoldMarks: boolean
    onPagesChange?: (pages: number) => void
    onFocusEditor?: () => void
  }
>(function ContractPaper(props, ref) {
  const {
    body,
    onBodyChange,
    placeholders,
    branding,
    profile,
    footer,
    onPagesChange,
  } = props
  const outerRef = React.useRef<HTMLDivElement>(null)
  const containerRef = React.useRef<HTMLDivElement>(null)
  const editorRef = React.useRef<HTMLDivElement | null>(null)
  const rangeRef = React.useRef<Range | null>(null)
  const [width, setWidth] = React.useState(PAGE_W)
  const [pages, setPages] = React.useState(1)
  const [signatureTop, setSignatureTop] = React.useState<number | null>(null)

  const secondary = branding?.secondary || "#111827"
  const scale = Math.min(1, Math.max(0.35, (width - 16) / PAGE_W))
  const logoSrc = branding?.hasUploadedLogo
    ? `/settings/branding/logo?v=${encodeURIComponent(branding.logoMime || "1")}`
    : branding?.logoUrl || null

  React.useEffect(() => {
    const el = outerRef.current
    if (!el) return
    const update = () => el.clientWidth > 0 && setWidth(el.clientWidth)
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  // Letzte Schreibmarke im Vertragstext merken (für Einfügen aus der Seitenleiste).
  React.useEffect(() => {
    const onSelection = () => {
      const sel = window.getSelection()
      const root = editorRef.current
      if (!sel || sel.rangeCount === 0 || !root) return
      const range = sel.getRangeAt(0)
      if (root.contains(range.commonAncestorContainer)) {
        rangeRef.current = range.cloneRange()
      }
    }
    document.addEventListener("selectionchange", onSelection)
    return () => document.removeEventListener("selectionchange", onSelection)
  }, [])

  const placeholdersRef = React.useRef(placeholders)
  React.useEffect(() => {
    placeholdersRef.current = placeholders
  })

  const decorate = React.useCallback(
    (el: HTMLDivElement, phase: "load" | "input" | "blur") => {
      markSectionHeadings(el)
      decoratePlaceholders(el, placeholdersRef.current, phase !== "input")
    },
    []
  )

  /**
   * Seitenumbruch wie im Renderer: Absätze und Listenpunkte bleiben zusammen, eine
   * Paragrafen-Überschrift wandert mit dem folgenden Block. Verschoben wird per --push.
   */
  const paginate = React.useCallback(() => {
    const container = containerRef.current
    const root = editorRef.current
    if (!container || !root) return
    const topOf = (el: HTMLElement) => {
      let y = 0
      let node: HTMLElement | null = el
      while (node && node !== container) {
        y += node.offsetTop
        node = node.offsetParent as HTMLElement | null
      }
      return y
    }
    const blocks: HTMLElement[] = []
    for (const child of Array.from(root.children) as HTMLElement[]) {
      if (child.tagName === "UL" || child.tagName === "OL") {
        blocks.push(...(Array.from(child.children) as HTMLElement[]))
      } else {
        blocks.push(child)
      }
    }
    for (const b of blocks) b.style.removeProperty("--push")
    const pageStart = (k: number) => (k === 0 ? 0 : k * PITCH + TOP_CONT)
    const pageEnd = (k: number) => k * PITCH + CONTENT_END
    const push = (el: HTMLElement, delta: number) => {
      const current = parseFloat(el.style.getPropertyValue("--push")) || 0
      el.style.setProperty("--push", `${(current + delta).toFixed(3)}px`)
    }

    let page = 0
    let forceNext = false
    for (let i = 0; i < blocks.length; i++) {
      const el = blocks[i]
      if (el.tagName === "HR") {
        page++
        forceNext = true
        continue
      }
      const heading = el.hasAttribute("data-section")
      const gap = heading && el !== root.firstElementChild ? SECTION_GAP : 0
      let top = topOf(el)
      if (forceNext) {
        forceNext = false
        push(el, pageStart(page) - gap - top)
        continue
      }
      let need = top + el.offsetHeight
      const next = blocks[i + 1]
      if (heading && next && next.tagName !== "HR") {
        need = topOf(next) + next.offsetHeight
      }
      while (need > pageEnd(page) + 0.01) {
        const contentTop = top + gap
        if (need - contentTop > CONTENT_END - TOP_CONT + 0.01) break
        page++
        const delta = pageStart(page) - gap - top
        push(el, delta)
        top += delta
        need += delta
      }
    }

    const last = blocks[blocks.length - 1]
    let y = last ? topOf(last) + last.offsetHeight : topOf(root)
    if (last?.tagName === "HR") y = pageStart(page)
    while (y > pageEnd(page) + 0.01) page++
    let sigTop: number | null = null
    if (props.showSignatureBlock) {
      if (y + 50 * MM > pageEnd(page) + 0.01) {
        page++
        y = page * PITCH + TOP_CONT
      } else {
        y += 8 * MM
      }
      sigTop = y
    }
    setSignatureTop((cur) =>
      cur === sigTop ||
      (cur !== null && sigTop !== null && Math.abs(cur - sigTop) < 0.01)
        ? cur
        : sigTop
    )
    setPages((cur) => (cur === page + 1 ? cur : page + 1))
  }, [props.showSignatureBlock])

  // Nach jeder Darstellung neu umbrechen (Tippen, Platzhalterwerte, Kopfzeilen).
  React.useLayoutEffect(() => {
    paginate()
  })

  // Neue Werte (Kunde, eigene Platzhalter) in den Chips anzeigen.
  React.useLayoutEffect(() => {
    const root = editorRef.current
    if (root) decoratePlaceholders(root, placeholders, true)
    paginate()
  }, [placeholders, paginate])

  React.useEffect(() => {
    let active = true
    void document.fonts?.ready.then(() => active && paginate())
    return () => {
      active = false
    }
  }, [paginate])

  React.useEffect(() => {
    onPagesChange?.(pages)
  }, [pages, onPagesChange])

  const insertHTML = React.useCallback((html: string) => {
    const root = editorRef.current
    if (!root) return
    root.focus()
    const sel = window.getSelection()
    const range = rangeRef.current
    if (sel && range && root.contains(range.commonAncestorContainer)) {
      sel.removeAllRanges()
      sel.addRange(range)
    } else if (sel) {
      // Ohne gemerkte Schreibmarke am Ende einfügen.
      const end = document.createRange()
      end.selectNodeContents(root)
      end.collapse(false)
      sel.removeAllRanges()
      sel.addRange(end)
    }
    document.execCommand("insertHTML", false, html)
  }, [])

  React.useImperativeHandle(
    ref,
    () => ({
      insertHTML,
      insertPlaceholder: (key: string) => {
        const d = placeholdersRef.current[key]
        if (!d) return
        const chip = document.createElement("span")
        applyChip(chip, key, d)
        insertHTML(chip.outerHTML + "​")
      },
      editor: () => editorRef.current,
    }),
    [insertHTML]
  )

  const colW = (CONTENT_W - 20 * MM) / 2
  const totalHeight = pages * PITCH - SHEET_GAP
  const bodyText: React.CSSProperties = {
    fontSize: 14,
    lineHeight: `${5.4 * MM}px`,
    transform: baseline(14),
  }

  return (
    <div ref={outerRef} className="w-full py-1">
      <div
        className="mx-auto"
        style={{ width: PAGE_W * scale, height: totalHeight * scale }}
      >
        <div
          ref={containerRef}
          className="relative"
          style={{
            width: PAGE_W,
            height: totalHeight,
            transform: `scale(${scale})`,
            transformOrigin: "top left",
            color: secondary,
            fontFamily:
              "Arial, Arimo, 'Liberation Sans', Helvetica, sans-serif",
            fontKerning: "none",
            fontVariantLigatures: "none",
          }}
        >
          {Array.from({ length: pages }, (_, k) => (
            <div
              key={k}
              data-print-sheet="a4"
              className="absolute left-0 bg-white shadow-lg ring-1 ring-slate-900/10"
              style={{ top: k * PITCH, width: PAGE_W, height: PAGE_H }}
            >
              {props.showFoldMarks && (
                <>
                  {[
                    [105, 5],
                    [148.5, 8],
                    [210, 5],
                  ].map(([y, len]) => (
                    <span
                      key={y}
                      aria-hidden
                      className="pointer-events-none absolute left-0 bg-slate-600"
                      style={{
                        top: y * MM,
                        width: len * MM,
                        height: 0.25 * MM,
                      }}
                    />
                  ))}
                </>
              )}
              {props.showLogo && logoSrc && (
                <div
                  className="absolute flex items-center justify-end"
                  style={{ top: 0, right: MARGIN_RIGHT, height: 50 * MM }}
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={logoSrc}
                    alt="Unternehmenslogo"
                    className="object-contain"
                    style={{ maxHeight: 18 * MM, maxWidth: 42 * MM }}
                  />
                </div>
              )}
              {footer.kind === "compact" ? (
                <div
                  className="absolute flex justify-between text-slate-500"
                  style={{
                    left: MARGIN_LEFT,
                    width: CONTENT_W,
                    top: 278 * MM,
                    fontSize: (8 * 96) / 72,
                    lineHeight: `${4 * MM}px`,
                    transform: baseline((8 * 96) / 72),
                  }}
                >
                  <div>
                    {footer.lines.map((line) => (
                      <p key={line}>{line}</p>
                    ))}
                  </div>
                  <p>
                    Seite {k + 1} von {pages}
                  </p>
                </div>
              ) : (
                <StationeryFooter
                  branding={branding}
                  profile={profile}
                  pageNumber={k + 1}
                  totalPages={pages}
                />
              )}
            </div>
          ))}

          {/* Kopf und Vertragstext laufen als eine Spalte über alle Seiten. */}
          <div
            className="absolute"
            style={{ left: MARGIN_LEFT, top: TOP_FIRST, width: CONTENT_W }}
          >
            <PaperTextarea
              ariaLabel="Vertragstitel"
              value={props.title}
              onChange={props.onTitleChange}
              placeholder="Vertragstitel …"
              className="font-bold"
              style={{
                fontSize: 22,
                lineHeight: `${8 * MM}px`,
                transform: baseline(22),
              }}
            />
            {props.subtitle && (
              <PaperTextarea
                ariaLabel="Untertitel"
                value={props.subtitle}
                onChange={props.onSubtitleChange}
                style={{ ...bodyText, marginTop: 1 * MM }}
              />
            )}
            <div className="text-center" style={bodyText}>
              <p style={{ marginTop: 6 * MM }}>zwischen</p>
              <p className="font-bold" style={{ marginTop: 2.5 * MM }}>
                {props.providerLine}
              </p>
              <p className="italic" style={{ marginTop: 1 * MM }}>
                (nachfolgend „{props.providerRoleLabel}“)
              </p>
              <p style={{ marginTop: 3.5 * MM }}>und</p>
              {props.customerLine ? (
                <p className="font-bold" style={{ marginTop: 2.5 * MM }}>
                  {props.customerLine}
                </p>
              ) : (
                <PaperTextarea
                  ariaLabel="Vertragspartner"
                  value={props.partiesIntro}
                  onChange={props.onPartiesIntroChange}
                  placeholder="______________________________"
                  className="font-bold placeholder:text-current"
                  style={{
                    fontSize: 14,
                    lineHeight: `${5.4 * MM}px`,
                    marginTop: 2.5 * MM,
                  }}
                />
              )}
              <p className="italic" style={{ marginTop: 1 * MM }}>
                (nachfolgend „{props.customerRoleLabel}“)
              </p>
            </div>
            <div style={{ marginTop: 10 * MM }}>
              <RichPaperEditor
                onEditorElement={(el) => {
                  editorRef.current = el
                }}
                value={body}
                onChange={onBodyChange}
                onFocusEditor={props.onFocusEditor}
                decorate={decorate}
                ariaLabel="Vertragstext"
                placeholder="Vertragstext schreiben …"
                className="manduo-contract-text"
              />
            </div>
          </div>

          {props.showSignatureBlock && signatureTop !== null && (
            <div
              className="absolute"
              style={{
                left: MARGIN_LEFT,
                top: signatureTop,
                width: CONTENT_W,
                fontSize: 14,
              }}
            >
              <p
                style={{
                  height: props.signatureDateLine ? LINE : 0,
                  lineHeight: `${LINE}px`,
                  transform: baseline(14),
                }}
              >
                {props.signatureDateLine}
              </p>
              <div
                className="grid font-bold"
                style={{
                  marginTop: 4 * MM + 22 * MM,
                  gridTemplateColumns: `${colW}px ${colW}px`,
                  columnGap: 20 * MM,
                  lineHeight: `${5.2 * MM}px`,
                }}
              >
                {[props.providerSigner, props.customerSigner].map((name, i) => (
                  <p
                    key={i}
                    style={{
                      borderTop: `${0.3 * MM}px solid #64748b`,
                      paddingTop: 3 * MM - 0.3 * MM,
                      transform: baseline(14),
                    }}
                  >
                    {name}
                  </p>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
})
