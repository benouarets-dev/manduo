"use client"

import DOMPurify from "dompurify"
import {
  AlignCenterIcon,
  AlignLeftIcon,
  AlignRightIcon,
  BoldIcon,
  ItalicIcon,
  ListIcon,
  ListOrderedIcon,
  PaletteIcon,
  RemoveFormattingIcon,
  StrikethroughIcon,
  UnderlineIcon,
} from "lucide-react"
import * as React from "react"

export const PAGE_BREAK_HTML = '<hr data-page-break="true">'
const PAGE_BREAK_SPLIT_RE = /<hr\b[^>]*>/i

const COLOR_SWATCHES = [
  { label: "Standard", value: "#111827" },
  { label: "Grau", value: "#4B5563" },
  { label: "Blau", value: "#0052CC" },
  { label: "Grün", value: "#15803D" },
  { label: "Rot", value: "#DC2626" },
  { label: "Orange", value: "#D97706" },
  { label: "Violett", value: "#7C3AED" },
]

function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
}

/**
 * Wie die Allowlist im API (pdfstyle.SanitizeRichHTML): Gespeicherter Text wird per innerHTML
 * eingesetzt, darf also nie Skripte, Event-Handler, Links oder Bilder mitbringen.
 */
function sanitizeRichHtml(html: string): string {
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: [
      "b",
      "strong",
      "i",
      "em",
      "u",
      "s",
      "strike",
      "p",
      "div",
      "br",
      "hr",
      "ul",
      "ol",
      "li",
      "span",
      "font",
    ],
    ALLOWED_ATTR: ["style", "color", "data-page-break"],
  })
}

function toInitialHtml(value: string): string {
  const trimmed = value.trim()
  if (!trimmed) return ""
  if (/<(p|div|br|b|strong|i|em|u|s|ul|ol|li|span|font)\b/i.test(trimmed)) {
    return sanitizeRichHtml(value)
  }
  return value
    .replace(/\r\n/g, "\n")
    .split("\n")
    .map((line) => (line === "" ? "<p><br></p>" : `<p>${escapeHtml(line)}</p>`))
    .join("")
}

/** Wie im PDF-Renderer: kurze Absätze, die mit „§ 1“ beginnen, sind Paragrafen-Überschriften. */
const SECTION_HEADING_RE = /^§\s*\d+[a-z]?\b/

export function markSectionHeadings(root: HTMLElement) {
  for (const p of root.querySelectorAll(":scope > p, :scope > div")) {
    const text = (p.textContent ?? "").trim()
    const heading = text.length <= 90 && SECTION_HEADING_RE.test(text)
    if (heading) p.setAttribute("data-section", "true")
    else p.removeAttribute("data-section")
  }
}

/**
 * HTML des Editors ohne reine Anzeigehilfen: Paragrafen-Markierung, Seitenumbruch-Abstände
 * (--push) und Platzhalter-Chips, die wieder zu {{schluessel}} werden.
 */
function cleanEditorHtml(root: HTMLElement): string {
  const copy = root.cloneNode(true) as HTMLElement
  for (const chip of copy.querySelectorAll("[data-ph]")) {
    chip.replaceWith(
      document.createTextNode(`{{${chip.getAttribute("data-ph")}}}`)
    )
  }
  for (const el of copy.querySelectorAll("[data-section]")) {
    el.removeAttribute("data-section")
  }
  for (const el of copy.querySelectorAll<HTMLElement>("[style]")) {
    el.style.removeProperty("--push")
    if (!el.getAttribute("style")?.trim()) el.removeAttribute("style")
  }
  return copy.innerHTML
}

export function isRichHtmlEmpty(html: string): boolean {
  return (
    html
      .replace(/<br\s*\/?>/gi, "")
      .replace(/<[^>]+>/g, "")
      .replace(/&nbsp;/gi, "")
      .trim() === ""
  )
}

export function splitBodyIntoPages(raw: string): string[] {
  if (!raw || !raw.trim()) return [""]
  const parts = raw.split(PAGE_BREAK_SPLIT_RE).map((part) => part.trim())
  return parts.length > 0 ? parts : [""]
}

export function joinPagesToBody(pages: string[]): string {
  const trimmed = [...pages]
  while (
    trimmed.length > 1 &&
    isRichHtmlEmpty(trimmed[trimmed.length - 1] ?? "")
  ) {
    trimmed.pop()
  }
  return trimmed.join(`\n${PAGE_BREAK_HTML}\n`)
}

export function applyRichCommandToElement(
  el: HTMLDivElement | null,
  cmd: string,
  arg?: string
): string | null {
  if (!el) return null
  el.focus()
  try {
    document.execCommand("styleWithCSS", false, "true")
  } catch {
    // Fallback für Browser ohne styleWithCSS
  }
  document.execCommand(cmd, false, arg)
  const textOnly = (el.textContent ?? "").trim()
  return textOnly === "" && !el.querySelector("li") ? "" : el.innerHTML
}

export function focusEditorAtBoundary(
  el: HTMLDivElement | null,
  position: "start" | "end"
) {
  if (!el) return
  el.focus()
  const sel = window.getSelection()
  if (!sel) return
  const range = document.createRange()
  range.selectNodeContents(el)
  range.collapse(position === "start")
  sel.removeAllRanges()
  sel.addRange(range)
}

function selectionIsInside(node: Node): boolean {
  const sel = window.getSelection()
  if (!sel || sel.rangeCount === 0) return false
  const anchor = sel.anchorNode
  return Boolean(anchor && (node === anchor || node.contains(anchor)))
}

/**
 * Prüft, ob der Inhalt einer einzelnen A4-Seite (gemessen an einem auto-height Wrapper
 * ohne feste CSS-Höhe!) seinen zulässigen Inhaltsbereich überschreitet.
 * Falls ja, werden die überstehenden Blöcke (oder das Ende eines überlangen Absatzes) sauber
 * aus dem DOM dieser Seite gelöst und als HTML-String für die nächste Seite zurückgegeben.
 */
export function extractOverflowFromPage(
  measureContainer: HTMLDivElement,
  editorEl: HTMLDivElement,
  maxContentHeight: number
): {
  remainingHtml: string
  movedHtml: string
  caretWasInMoved: boolean
} | null {
  const currentHeight = () =>
    Math.max(measureContainer.offsetHeight, measureContainer.scrollHeight)
  if (currentHeight() <= maxContentHeight) return null

  // Falls direkte Textknoten ohne Block-Wrapper existieren, in <p> einschließen.
  const hasLooseText = Array.from(editorEl.childNodes).some(
    (n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? "").trim() !== ""
  )
  if (hasLooseText && editorEl.children.length === 0) {
    const p = document.createElement("p")
    while (editorEl.firstChild) {
      p.appendChild(editorEl.firstChild)
    }
    editorEl.appendChild(p)
  }

  const movedChunks: string[] = []
  let caretWasInMoved = false
  let guard = 0

  while (currentHeight() > maxContentHeight && guard < 40) {
    guard++
    const lastEl = editorEl.lastElementChild as HTMLElement | null
    if (!lastEl) break

    const tag = lastEl.tagName.toLowerCase()
    if ((tag === "ul" || tag === "ol") && lastEl.children.length > 1) {
      const lastLi = lastEl.lastElementChild as HTMLElement
      if (selectionIsInside(lastLi)) caretWasInMoved = true
      movedChunks.unshift(`<${tag}>${lastLi.outerHTML}</${tag}>`)
      lastLi.remove()
      continue
    }

    if (editorEl.children.length > 1) {
      if (selectionIsInside(lastEl)) caretWasInMoved = true
      movedChunks.unshift(lastEl.outerHTML)
      lastEl.remove()
      continue
    }

    // Einziger Block ist selbst höher als die Seite (z. B. ein extrem langer Absatz ohne Umbruch):
    // letztes Satz-/Wortsegment abspalten, aber mindestens ein Wort auf dieser Seite lassen.
    const fullText = lastEl.textContent ?? ""
    const words = fullText.split(/\s+/).filter(Boolean)
    if (words.length <= 2) break

    if (selectionIsInside(lastEl)) caretWasInMoved = true
    let lo = 1
    let hi = words.length - 1
    let bestKeep = 1
    const origHtml = lastEl.innerHTML

    while (lo <= hi) {
      const mid = Math.floor((lo + hi) / 2)
      lastEl.textContent = words.slice(0, mid).join(" ")
      if (currentHeight() <= maxContentHeight) {
        bestKeep = mid
        lo = mid + 1
      } else {
        hi = mid - 1
      }
    }

    const keptText = words.slice(0, bestKeep).join(" ")
    const spilledText = words.slice(bestKeep).join(" ")
    if (!spilledText) {
      lastEl.innerHTML = origHtml
      break
    }
    lastEl.textContent = keptText
    movedChunks.unshift(`<p>${escapeHtml(spilledText)}</p>`)
    break
  }

  if (movedChunks.length === 0) return null
  const textOnly = (editorEl.textContent ?? "").trim()
  const hasMultipleBlocks =
    Boolean(editorEl.querySelector("li")) ||
    editorEl.querySelectorAll("p, div, br").length > 1
  const remainingHtml =
    textOnly === "" && !hasMultipleBlocks ? "" : editorEl.innerHTML
  return {
    remainingHtml,
    movedHtml: movedChunks.join(""),
    caretWasInMoved,
  }
}

/**
 * Rich-Text-Formatierungsleiste für die obere Studio-Leiste (direkt neben dem X).
 */
export function RichFormatToolbar({
  accentHex,
  onCommand,
  extra,
}: {
  accentHex?: string
  onCommand: (cmd: string, value?: string) => void
  extra?: React.ReactNode
}) {
  const [colorsOpen, setColorsOpen] = React.useState(false)
  const swatches = React.useMemo(() => {
    if (
      accentHex &&
      /^#[0-9a-f]{6}$/i.test(accentHex) &&
      !COLOR_SWATCHES.some(
        (c) => c.value.toLowerCase() === accentHex.toLowerCase()
      )
    ) {
      return [{ label: "Markenfarbe", value: accentHex }, ...COLOR_SWATCHES]
    }
    return COLOR_SWATCHES
  }, [accentHex])

  const btnCls =
    "inline-flex size-7 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"

  const run = (cmd: string, value?: string) => (e: React.MouseEvent) => {
    e.preventDefault()
    onCommand(cmd, value)
    setColorsOpen(false)
  }

  return (
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- Hält die Textauswahl beim Klick auf Werkzeuge; der Editor selbst ist fokussierbar
    <div
      className="no-print flex flex-wrap items-center gap-0.5"
      onMouseDown={(e) => e.preventDefault()}
    >
      <button
        type="button"
        title="Fett (Strg/Cmd+B)"
        aria-label="Fett"
        onMouseDown={run("bold")}
        className={btnCls}
      >
        <BoldIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Kursiv (Strg/Cmd+I)"
        aria-label="Kursiv"
        onMouseDown={run("italic")}
        className={btnCls}
      >
        <ItalicIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Unterstrichen (Strg/Cmd+U)"
        aria-label="Unterstrichen"
        onMouseDown={run("underline")}
        className={btnCls}
      >
        <UnderlineIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Durchgestrichen"
        aria-label="Durchgestrichen"
        onMouseDown={run("strikeThrough")}
        className={btnCls}
      >
        <StrikethroughIcon className="size-3.5" />
      </button>

      <span className="mx-1 h-4 w-px bg-border" aria-hidden />

      <div className="relative">
        <button
          type="button"
          title="Textfarbe"
          aria-label="Textfarbe"
          onMouseDown={(e) => {
            e.preventDefault()
            setColorsOpen((v) => !v)
          }}
          className={btnCls}
        >
          <PaletteIcon className="size-3.5" />
        </button>
        {colorsOpen && (
          // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- Hält die Textauswahl beim Klick auf Werkzeuge; der Editor selbst ist fokussierbar
          <div
            className="absolute top-full left-0 z-50 mt-1.5 flex items-center gap-1.5 rounded-lg border bg-popover p-2 shadow-lg"
            onMouseDown={(e) => e.preventDefault()}
          >
            {swatches.map((sw) => (
              <button
                key={sw.value}
                type="button"
                title={sw.label}
                aria-label={`Farbe ${sw.label}`}
                onMouseDown={run("foreColor", sw.value)}
                className="size-6 rounded-full border border-black/15 transition-transform hover:scale-110"
                style={{ backgroundColor: sw.value }}
              />
            ))}
          </div>
        )}
      </div>

      <span className="mx-1 h-4 w-px bg-border" aria-hidden />

      <button
        type="button"
        title="Aufzählungsliste"
        aria-label="Aufzählungsliste"
        onMouseDown={run("insertUnorderedList")}
        className={btnCls}
      >
        <ListIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Nummerierte Liste"
        aria-label="Nummerierte Liste"
        onMouseDown={run("insertOrderedList")}
        className={btnCls}
      >
        <ListOrderedIcon className="size-3.5" />
      </button>

      <span className="mx-1 h-4 w-px bg-border" aria-hidden />

      <button
        type="button"
        title="Linksbündig"
        aria-label="Linksbündig"
        onMouseDown={run("justifyLeft")}
        className={btnCls}
      >
        <AlignLeftIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Zentriert"
        aria-label="Zentriert"
        onMouseDown={run("justifyCenter")}
        className={btnCls}
      >
        <AlignCenterIcon className="size-3.5" />
      </button>
      <button
        type="button"
        title="Rechtsbündig"
        aria-label="Rechtsbündig"
        onMouseDown={run("justifyRight")}
        className={btnCls}
      >
        <AlignRightIcon className="size-3.5" />
      </button>

      <span className="mx-1 h-4 w-px bg-border" aria-hidden />

      <button
        type="button"
        title="Formatierung entfernen"
        aria-label="Formatierung entfernen"
        onMouseDown={run("removeFormat")}
        className={btnCls}
      >
        <RemoveFormattingIcon className="size-3.5" />
      </button>

      {extra && (
        <>
          <span className="mx-1 h-4 w-px bg-border" aria-hidden />
          {extra}
        </>
      )}
    </div>
  )
}

/**
 * Direkt auf einer einzelnen DIN-5008-A4-Seite bearbeitbarer Rich-Text-Editor.
 * Zeigt keinerlei eigene schwebende Leiste auf dem Papier – die Formatierung liegt sauber
 * in der oberen Studio-Leiste neben dem Schließen-X.
 */
export function RichPaperEditor({
  value,
  onChange,
  onFocusEditor,
  onKeyDown,
  placeholder = "Text direkt auf dem DIN-5008-Dokument schreiben …",
  ariaLabel = "Dokumenttext",
  className = "",
  onEditorElement,
  sectionHeadings = false,
  decorate,
}: {
  value: string
  onChange: (html: string) => void
  onFocusEditor?: () => void
  onKeyDown?: React.KeyboardEventHandler<HTMLDivElement>
  placeholder?: string
  ariaLabel?: string
  className?: string
  onEditorElement?: (el: HTMLDivElement | null) => void
  /** Paragrafen („§ 1 …“) zentriert und fett anzeigen, wie sie im Vertrags-PDF erscheinen. */
  sectionHeadings?: boolean
  /** Anzeige nach dem Laden („load“) oder Tippen („input“) anpassen, etwa Platzhalter-Chips. */
  decorate?: (el: HTMLDivElement, phase: "load" | "input" | "blur") => void
}) {
  const decorateRef = React.useRef(decorate)
  React.useEffect(() => {
    decorateRef.current = decorate
  })
  const innerRef = React.useRef<HTMLDivElement | null>(null)
  const lastEmittedRef = React.useRef<string>("")

  const assignRef = React.useCallback(
    (el: HTMLDivElement | null) => {
      innerRef.current = el
      onEditorElement?.(el)
    },
    [onEditorElement]
  )

  React.useLayoutEffect(() => {
    const el = innerRef.current
    if (!el) return
    if (value === lastEmittedRef.current) return
    const nextHtml = toInitialHtml(value)
    if (el.innerHTML !== nextHtml) {
      el.innerHTML = nextHtml
    }
    if (sectionHeadings) markSectionHeadings(el)
    decorateRef.current?.(el, "load")
    lastEmittedRef.current = value
  }, [value, sectionHeadings])

  const emitChange = (phase: "input" | "blur") => {
    const el = innerRef.current
    if (!el) return
    if (sectionHeadings) markSectionHeadings(el)
    decorateRef.current?.(el, phase)
    const textOnly = (el.textContent ?? "").trim()
    const hasMultipleBlocks =
      Boolean(el.querySelector("li, hr, [data-ph]")) ||
      el.querySelectorAll("p, div, br").length > 1
    const html =
      textOnly === "" && !hasMultipleBlocks ? "" : cleanEditorHtml(el)
    if (html === lastEmittedRef.current) return
    lastEmittedRef.current = html
    onChange(html)
  }

  const isEmpty = isRichHtmlEmpty(value)

  return (
    <div className={`relative ${className}`}>
      {isEmpty && (
        <div
          aria-hidden
          className="pointer-events-none absolute top-0 right-0 left-0 text-slate-500 select-none"
        >
          {placeholder}
        </div>
      )}

      {/* eslint-disable-next-line jsx-a11y/interactive-supports-focus -- Hält die Textauswahl beim Klick auf Werkzeuge; der Editor selbst ist fokussierbar */}
      <div
        ref={assignRef}
        data-rich-root="true"
        contentEditable
        suppressContentEditableWarning
        role="textbox"
        aria-multiline="true"
        aria-label={ariaLabel}
        onInput={() => emitChange("input")}
        onKeyDown={onKeyDown}
        onFocus={() => {
          onFocusEditor?.()
          try {
            document.execCommand("defaultParagraphSeparator", false, "p")
          } catch {
            // ignore
          }
        }}
        onBlur={() => emitChange("blur")}
        className="manduo-rich-editor min-h-[40px] w-full rounded-[2px] transition-shadow outline-none hover:ring-1 hover:ring-sky-400/50 focus:bg-sky-50/20 focus:ring-1 focus:ring-sky-500/70"
      />
    </div>
  )
}
