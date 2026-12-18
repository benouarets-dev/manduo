"use client"

import { RequiredMark } from "@/components/required-mark"
import {
  CalendarIcon,
  CaseUpperIcon,
  CheckCheckIcon,
  CheckIcon,
  CheckSquareIcon,
  ChevronDownIcon,
  CircleDotIcon,
  Columns3Icon,
  HashIcon,
  ImageIcon,
  MapPinIcon,
  PaperclipIcon,
  PencilIcon,
  PlusIcon,
  SignatureIcon,
  SquareChevronDownIcon,
  StampIcon,
  TypeIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import type { PDFDocumentProxy } from "pdfjs-dist"
import * as React from "react"
import { toast } from "sonner"

import { saveSignatureFields } from "./actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import type { SignatureField } from "@/lib/api"
import { cn, scrollBehavior } from "@/lib/utils"

type FieldType = SignatureField["type"]

/** Feldtypen wie bei DocuSeal, in derselben Reihenfolge. */
const FIELD_TYPES: {
  type: FieldType
  label: string
  w: number
  h: number
  icon: LucideIcon
}[] = [
  { type: "text", label: "Text", w: 24, h: 4.5, icon: TypeIcon },
  {
    type: "signature",
    label: "Unterschrift",
    w: 26,
    h: 7,
    icon: SignatureIcon,
  },
  { type: "initials", label: "Initialen", w: 12, h: 6, icon: CaseUpperIcon },
  { type: "date", label: "Datum", w: 18, h: 4.5, icon: CalendarIcon },
  { type: "number", label: "Zahl", w: 14, h: 4.5, icon: HashIcon },
  { type: "image", label: "Bild", w: 22, h: 12, icon: ImageIcon },
  {
    type: "checkbox",
    label: "Checkbox",
    w: 4.5,
    h: 3.5,
    icon: CheckSquareIcon,
  },
  { type: "multiple", label: "Mehrfach", w: 22, h: 10, icon: CheckCheckIcon },
  { type: "file", label: "Datei", w: 22, h: 6, icon: PaperclipIcon },
  { type: "radio", label: "Radio", w: 22, h: 10, icon: CircleDotIcon },
  {
    type: "select",
    label: "Auswahl",
    w: 22,
    h: 4.5,
    icon: SquareChevronDownIcon,
  },
  { type: "cells", label: "Zellen", w: 30, h: 4.5, icon: Columns3Icon },
  { type: "stamp", label: "Stempel", w: 20, h: 12, icon: StampIcon },
  { type: "location", label: "Ort", w: 20, h: 4.5, icon: MapPinIcon },
]

/** Typen mit Auswahlliste. */
const hasOptions = (type: FieldType) =>
  type === "multiple" || type === "radio" || type === "select"

type Area = Pick<SignatureField, "page" | "xPct" | "yPct" | "wPct" | "hPct">

/** Radio, Mehrfach und Auswahl: jede Option hat wie bei DocuSeal ihren eigenen Bereich auf der Seite. */
const hasAreas = hasOptions
const OPTION_W = 3
const OPTION_H = 2.15
const OPTION_GAP = 1.2

/** Das Feld selbst umfasst alle Bereiche seiner Optionen. */
function withBox(field: SignatureField): SignatureField {
  const areas = field.optionAreas
  if (!areas?.length) return field
  const x = Math.min(...areas.map((a) => a.xPct))
  const y = Math.min(...areas.map((a) => a.yPct))
  const right = Math.max(...areas.map((a) => a.xPct + a.wPct))
  const bottom = Math.max(...areas.map((a) => a.yPct + a.hPct))
  return {
    ...field,
    page: areas[0].page,
    xPct: round2(x),
    yPct: round2(y),
    wPct: round2(Math.max(right - x, 1)),
    hPct: round2(Math.max(bottom - y, 1)),
  }
}

/** Je Rolle eine Farbe, wie bei DocuSeal: Felder zeigen, wer sie ausfüllt. */
const ROLE_COLORS = [
  {
    dot: "bg-rose-500",
    field: "border-rose-400 bg-rose-50/85 text-rose-700",
    tag: "bg-rose-500",
  },
  {
    dot: "bg-sky-500",
    field: "border-sky-400 bg-sky-50/85 text-sky-700",
    tag: "bg-sky-500",
  },
  {
    dot: "bg-emerald-500",
    field: "border-emerald-400 bg-emerald-50/85 text-emerald-700",
    tag: "bg-emerald-500",
  },
  {
    dot: "bg-amber-500",
    field: "border-amber-400 bg-amber-50/85 text-amber-700",
    tag: "bg-amber-500",
  },
  {
    dot: "bg-violet-500",
    field: "border-violet-400 bg-violet-50/85 text-violet-700",
    tag: "bg-violet-500",
  },
]

/** Oft unterschreibt nur der Kunde: Start mit einer Partei, weitere bei Bedarf. */
const DEFAULT_ROLES = ["Partei 1"]
const DRAG_TYPE = "application/x-manduo-field"

const meta = (type: FieldType) =>
  FIELD_TYPES.find((t) => t.type === type) ?? FIELD_TYPES[0]
const clamp = (v: number, min: number, max: number) =>
  Math.max(min, Math.min(max, v))
const round2 = (v: number) => Math.round(v * 100) / 100

function newId() {
  return `f-${crypto.randomUUID().slice(0, 8)}`
}

/** Lädt das PDF einmal mit pdf.js (Seiten werden selbst gezeichnet, kein eingebetteter Viewer). */
function usePdf(src: string) {
  const [pdf, setPdf] = React.useState<PDFDocumentProxy | null>(null)
  const [failed, setFailed] = React.useState(false)
  React.useEffect(() => {
    let active = true
    let destroy: (() => void) | undefined
    void (async () => {
      try {
        const { getDocument, GlobalWorkerOptions } = await import("pdfjs-dist")
        GlobalWorkerOptions.workerSrc = new URL(
          "pdfjs-dist/build/pdf.worker.min.mjs",
          import.meta.url
        ).toString()
        const task = getDocument({ url: src, useWasm: false })
        destroy = () => void task.destroy().catch(() => {})
        const loaded = await task.promise
        if (active) setPdf(loaded)
      } catch {
        if (active) setFailed(true)
      }
    })()
    return () => {
      active = false
      destroy?.()
    }
  }, [src])
  return { pdf, failed }
}

function PdfPage({
  pdf,
  page,
  width,
  onRatio,
}: {
  pdf: PDFDocumentProxy
  page: number
  width: number
  onRatio?: (ratio: number) => void
}) {
  const canvas = React.useRef<HTMLCanvasElement>(null)
  React.useEffect(() => {
    const element = canvas.current
    if (!element || !width) return
    let active = true
    let cancel: (() => void) | undefined
    void (async () => {
      const sheet = await pdf.getPage(page)
      if (!active) return
      const base = sheet.getViewport({ scale: 1 })
      onRatio?.(base.height / base.width)
      const viewport = sheet.getViewport({ scale: width / base.width })
      const pixels = Math.min(window.devicePixelRatio || 1, 2)
      element.width = Math.ceil(viewport.width * pixels)
      element.height = Math.ceil(viewport.height * pixels)
      const task = sheet.render({
        canvas: element,
        viewport,
        transform: pixels === 1 ? undefined : [pixels, 0, 0, pixels, 0, 0],
      })
      cancel = () => task.cancel()
      await task.promise.catch(() => {})
    })()
    return () => {
      active = false
      cancel?.()
    }
  }, [pdf, page, width, onRatio])
  return <canvas ref={canvas} className="block h-full w-full" />
}

/** Breite eines Elements (für die Auflösung der gezeichneten Seiten). */
function useWidth<T extends HTMLElement>() {
  const ref = React.useRef<T>(null)
  const [width, setWidth] = React.useState(0)
  React.useEffect(() => {
    const element = ref.current
    if (!element) return
    const observer = new ResizeObserver(([entry]) =>
      setWidth(Math.round(entry.contentRect.width))
    )
    observer.observe(element)
    return () => observer.disconnect()
  }, [])
  return [ref, width] as const
}

type Editor = {
  documentId: string
  fields: SignatureField[]
  setFields: React.Dispatch<React.SetStateAction<SignatureField[]>>
  dirty: boolean
  setDirty: (dirty: boolean) => void
}

const EditorContext = React.createContext<Editor | null>(null)

function useEditor() {
  const editor = React.useContext(EditorContext)
  if (!editor) throw new Error("SignatureEditorProvider fehlt")
  return editor
}

/** Hält die Felder, damit Builder und Speichern-Knopf im Seitenkopf denselben Stand teilen. */
export function SignatureEditorProvider({
  documentId,
  initialFields,
  children,
}: {
  documentId: string
  initialFields: SignatureField[]
  children: React.ReactNode
}) {
  const [fields, setFields] = React.useState(initialFields)
  const [dirty, setDirty] = React.useState(false)
  return (
    <EditorContext.Provider
      value={{ documentId, fields, setFields, dirty, setDirty }}
    >
      {children}
    </EditorContext.Provider>
  )
}

/** Speichern der Felder für Knöpfe außerhalb des Builders (Seitenkopf, Senden-Dialog). */
export function useSignatureFields() {
  const { documentId, fields, dirty, setDirty } = useEditor()
  const [saving, setSaving] = React.useState(false)

  async function save() {
    setSaving(true)
    const res = await saveSignatureFields(documentId, fields)
    setSaving(false)
    if (res.error) {
      toast.error(res.error)
      return false
    }
    setDirty(false)
    toast.success("Felder gespeichert.")
    return true
  }

  return { fields, dirty, saving, save }
}

export function SignatureBuilder({ readOnly }: { readOnly?: boolean }) {
  const { documentId, fields, setFields, setDirty } = useEditor()
  const { pdf, failed } = usePdf(
    `/documents/${encodeURIComponent(documentId)}/pdf`
  )
  const [roles, setRoles] = React.useState(() =>
    fields.length > 0 ? [...new Set(fields.map((f) => f.role))] : DEFAULT_ROLES
  )
  const [role, setRole] = React.useState(
    () => fields[0]?.role ?? DEFAULT_ROLES[0]
  )
  const [roleEdit, setRoleEdit] = React.useState<{
    mode: "add" | "rename"
    value: string
  } | null>(null)
  const [selectedId, setSelectedId] = React.useState<string | null>(null)
  const [placing, setPlacing] = React.useState<FieldType | null>(null)
  const [currentPage, setCurrentPage] = React.useState(1)
  const [ratio, setRatio] = React.useState(297 / 210)
  const [pagesRef, pageWidth] = useWidth<HTMLDivElement>()
  const idPrefix = React.useId()
  const pageId = (page: number) => `${idPrefix}-page-${page}`
  const [drag, setDrag] = React.useState<{
    id: string
    mode: "move" | "resize"
    /** Index der Option bei Radio und Mehrfach, sonst das ganze Feld. */
    option: number | null
    rect: DOMRect
    x: number
    y: number
    orig: Area
  } | null>(null)

  const pages = pdf?.numPages ?? 0
  const colorOf = (name: string) =>
    ROLE_COLORS[Math.max(0, roles.indexOf(name)) % ROLE_COLORS.length]
  const roleFields = fields.filter((f) => f.role === role)

  // Aktuelle Seite für die Miniaturen hervorheben.
  React.useEffect(() => {
    if (!pages) return
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => b.intersectionRatio - a.intersectionRatio)[0]
        if (visible)
          setCurrentPage(Number(visible.target.getAttribute("data-page")))
      },
      { threshold: [0.25, 0.5, 0.75] }
    )
    for (const element of pagesRef.current?.querySelectorAll("[data-page]") ??
      [])
      observer.observe(element)
    return () => observer.disconnect()
  }, [pages, pagesRef])

  function change(next: (prev: SignatureField[]) => SignatureField[]) {
    setFields(next)
    setDirty(true)
  }

  function update(id: string, patch: Partial<SignatureField>) {
    change((prev) => prev.map((f) => (f.id === id ? { ...f, ...patch } : f)))
  }

  function add(type: FieldType, page: number, xPct: number, yPct: number) {
    const m = meta(type)
    const count = fields.filter((f) => f.type === type).length + 1
    let field: SignatureField = {
      id: newId(),
      type,
      label: count > 1 ? `${m.label} ${count}` : m.label,
      role,
      page,
      xPct: round2(clamp(xPct - m.w / 2, 0, 100 - m.w)),
      yPct: round2(clamp(yPct - m.h / 2, 0, 100 - m.h)),
      wPct: m.w,
      hPct: m.h,
      required: type !== "checkbox",
      ...(hasOptions(type) ? { options: ["Option 1", "Option 2"] } : {}),
    }
    if (hasAreas(type)) {
      field = withBox({
        ...field,
        optionAreas: [0, 1].map((i) => ({
          page,
          xPct: round2(clamp(xPct - OPTION_W / 2, 0, 98)),
          yPct: round2(
            clamp(yPct - OPTION_H / 2 + i * (OPTION_H + OPTION_GAP), 0, 98)
          ),
          wPct: OPTION_W,
          hPct: OPTION_H,
        })),
      })
    }
    change((prev) => [...prev, field])
    setSelectedId(field.id)
    setPlacing(null)
  }

  function updateArea(id: string, option: number, patch: Partial<Area>) {
    change((prev) =>
      prev.map((f) =>
        f.id === id
          ? withBox({
              ...f,
              optionAreas: f.optionAreas?.map((a, i) =>
                i === option ? { ...a, ...patch } : a
              ),
            })
          : f
      )
    )
  }

  function setOption(field: SignatureField, option: number, value: string) {
    update(field.id, {
      options: (field.options ?? []).map((o, i) => (i === option ? value : o)),
    })
  }

  function addOption(field: SignatureField) {
    const options = [
      ...(field.options ?? []),
      `Option ${(field.options?.length ?? 0) + 1}`,
    ]
    const last = field.optionAreas?.at(-1)
    change((prev) =>
      prev.map((f) =>
        f.id !== field.id
          ? f
          : withBox({
              ...f,
              options,
              ...(last && {
                optionAreas: [
                  ...(f.optionAreas ?? []),
                  {
                    ...last,
                    yPct: round2(
                      clamp(
                        last.yPct + last.hPct + OPTION_GAP,
                        0,
                        98 - last.hPct
                      )
                    ),
                  },
                ],
              }),
            })
      )
    )
  }

  function removeOption(field: SignatureField, option: number) {
    change((prev) =>
      prev.map((f) =>
        f.id !== field.id
          ? f
          : withBox({
              ...f,
              options: f.options?.filter((_, i) => i !== option),
              optionAreas: f.optionAreas?.filter((_, i) => i !== option),
            })
      )
    )
  }

  function remove(id: string) {
    change((prev) => prev.filter((f) => f.id !== id))
    if (selectedId === id) setSelectedId(null)
  }

  function position(e: React.MouseEvent<HTMLElement>) {
    const rect = e.currentTarget.getBoundingClientRect()
    return {
      x: ((e.clientX - rect.left) / rect.width) * 100,
      y: ((e.clientY - rect.top) / rect.height) * 100,
    }
  }

  function scrollTo(page: number) {
    document
      .getElementById(pageId(page))
      ?.scrollIntoView({ behavior: scrollBehavior(), block: "start" })
  }

  function startDrag(
    e: React.PointerEvent,
    field: SignatureField,
    mode: "move" | "resize",
    option: number | null = null
  ) {
    if (readOnly) return
    e.stopPropagation()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    setSelectedId(field.id)
    setRole(field.role)
    setDrag({
      id: field.id,
      mode,
      rect: (e.currentTarget as HTMLElement)
        .closest("[data-page]")!
        .getBoundingClientRect(),
      x: e.clientX,
      y: e.clientY,
      option,
      orig: (option !== null && field.optionAreas?.[option]) || field,
    })
  }

  function onDrag(e: React.PointerEvent) {
    const d = drag
    if (!d) return
    const dx = ((e.clientX - d.x) / d.rect.width) * 100
    const dy = ((e.clientY - d.y) / d.rect.height) * 100
    const o = d.orig
    const small = d.option !== null
    const patch =
      d.mode === "move"
        ? {
            xPct: round2(clamp(o.xPct + dx, 0, 98)),
            yPct: round2(clamp(o.yPct + dy, 0, 98)),
          }
        : {
            wPct: round2(clamp(o.wPct + dx, small ? 1.5 : 3, 100 - o.xPct)),
            hPct: round2(clamp(o.hPct + dy, small ? 1.2 : 2, 100 - o.yPct)),
          }
    if (d.option === null) update(d.id, patch)
    else updateArea(d.id, d.option, patch)
  }

  function saveRole() {
    const name = roleEdit?.value.trim()
    const mode = roleEdit?.mode
    setRoleEdit(null)
    if (!name || name === role) return
    if (roles.includes(name)) {
      toast.error(`Die Rolle „${name}“ gibt es schon.`)
      return
    }
    if (mode === "rename") {
      const from = role
      setRoles((prev) => prev.map((r) => (r === from ? name : r)))
      if (fields.some((f) => f.role === from))
        change((prev) =>
          prev.map((f) => (f.role === from ? { ...f, role: name } : f))
        )
    } else {
      setRoles((prev) => [...prev, name])
    }
    setRole(name)
  }

  return (
    <section className="lg:-my-8">
      {failed ? (
        <p className="p-6 text-sm text-muted-foreground">
          Das PDF konnte nicht geladen werden.
        </p>
      ) : (
        <div className="grid lg:h-[calc(100dvh-9.25rem)] lg:min-h-[36rem] lg:grid-cols-[9rem_minmax(0,1fr)_19rem]">
          {/* Seitenminiaturen */}
          <nav
            aria-label="Seiten"
            className="hidden flex-col gap-3 overflow-y-auto p-3 lg:flex lg:pt-6"
          >
            {pdf
              ? Array.from({ length: pages }, (_, i) => i + 1).map((page) => {
                  const count = fields.filter((f) => f.page === page).length
                  return (
                    <button
                      key={page}
                      type="button"
                      onClick={() => scrollTo(page)}
                      className="group flex flex-col items-center gap-1 text-xs text-muted-foreground"
                    >
                      <span
                        className={cn(
                          "relative block w-full overflow-hidden rounded-md border bg-white transition-shadow",
                          currentPage === page
                            ? "ring-2 ring-primary"
                            : "group-hover:ring-1 group-hover:ring-foreground/20"
                        )}
                        style={{ aspectRatio: `1 / ${ratio}` }}
                      >
                        <PdfPage pdf={pdf} page={page} width={120} />
                        {count > 0 && (
                          <Badge className="absolute top-1 right-1 px-1.5">
                            {count}
                          </Badge>
                        )}
                      </span>
                      Seite {page}
                    </button>
                  )
                })
              : Array.from({ length: 2 }, (_, i) => (
                  <Skeleton key={i} className="aspect-[210/297] w-full" />
                ))}
          </nav>

          {/* Seiten mit Feldern */}
          <div
            className="[scrollbar-gutter:stable_both-edges] overflow-y-auto bg-muted/40 p-4 sm:p-6"
            onPointerMove={onDrag}
            onPointerUp={() => setDrag(null)}
          >
            <div
              ref={pagesRef}
              className="mx-auto flex max-w-[52rem] flex-col gap-6"
            >
              {!pdf && <Skeleton className="aspect-[210/297] w-full" />}
              {pdf &&
                Array.from({ length: pages }, (_, i) => i + 1).map((page) => (
                  // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Platzieren per Klick; Tastatur nutzt die Feldliste
                  <div
                    key={page}
                    data-page={page}
                    id={pageId(page)}
                    className={cn(
                      "relative scroll-mt-4 bg-white shadow-sm ring-1 ring-foreground/10 select-none",
                      placing && "cursor-crosshair"
                    )}
                    style={{ aspectRatio: `1 / ${ratio}` }}
                    onClick={(e) => {
                      if (!placing || readOnly) return
                      const { x, y } = position(e)
                      add(placing, page, x, y)
                    }}
                    onDragOver={(e) => {
                      if (!readOnly && e.dataTransfer.types.includes(DRAG_TYPE))
                        e.preventDefault()
                    }}
                    onDrop={(e) => {
                      const type = e.dataTransfer.getData(
                        DRAG_TYPE
                      ) as FieldType
                      if (!type || readOnly) return
                      e.preventDefault()
                      const { x, y } = position(e)
                      add(type, page, x, y)
                    }}
                  >
                    <PdfPage
                      pdf={pdf}
                      page={page}
                      width={pageWidth}
                      onRatio={page === 1 ? setRatio : undefined}
                    />
                    {fields
                      .flatMap((field) =>
                        hasAreas(field.type) && field.optionAreas?.length
                          ? field.optionAreas.map((area, option) => ({
                              field,
                              area,
                              option: option as number | null,
                            }))
                          : [{ field, area: field as Area, option: null }]
                      )
                      .filter(({ area }) => area.page === page)
                      .map(({ field, area, option }) => {
                        const m = meta(field.type)
                        const Icon = m.icon
                        const selected = field.id === selectedId
                        const withTag = option === null || option === 0
                        return (
                          <div
                            key={`${field.id}-${option ?? "feld"}`}
                            role="button"
                            tabIndex={0}
                            aria-label={
                              option === null
                                ? `${field.label} (${field.role})`
                                : `${field.label}: ${field.options?.[option] ?? ""} (${field.role})`
                            }
                            title={
                              option === null
                                ? undefined
                                : field.options?.[option]
                            }
                            onClick={(e) => {
                              e.stopPropagation()
                              setSelectedId(field.id)
                              setRole(field.role)
                            }}
                            onKeyDown={(e) => {
                              if (
                                !readOnly &&
                                (e.key === "Delete" || e.key === "Backspace")
                              )
                                remove(field.id)
                            }}
                            onPointerDown={(e) =>
                              startDrag(e, field, "move", option)
                            }
                            style={{
                              left: `${area.xPct}%`,
                              top: `${area.yPct}%`,
                              width: `${area.wPct}%`,
                              height: `${area.hPct}%`,
                            }}
                            className={cn(
                              "group/field absolute rounded-[3px] border select-none",
                              colorOf(field.role).field,
                              selected
                                ? "z-20 border-solid shadow-md"
                                : "z-10 border-dashed hover:border-solid hover:shadow-sm",
                              readOnly ? "cursor-default" : "cursor-move"
                            )}
                          >
                            <span
                              className={cn(
                                "flex size-full items-center justify-center gap-1 overflow-hidden text-[11px] leading-none font-medium",
                                option === null && "px-1"
                              )}
                            >
                              <Icon aria-hidden className="size-3.5 shrink-0" />
                              {option === null && field.wPct >= 8 && (
                                <span className="truncate">
                                  {field.autoDate
                                    ? "Unterschriftsdatum"
                                    : field.label}
                                  {field.required && !field.autoDate && " *"}
                                </span>
                              )}
                            </span>
                            {/* Etikett über dem Feld: Partei und Typ, beim Auswählen mit Entfernen. */}
                            {withTag && (
                              <span
                                className={cn(
                                  "absolute bottom-full left-[-1px] mb-1 flex max-w-[16rem] items-center gap-1 rounded-[3px] py-0.5 pr-0.5 pl-1.5 text-[10px] leading-4 font-medium whitespace-nowrap text-white shadow-sm",
                                  colorOf(field.role).tag,
                                  selected
                                    ? "flex"
                                    : "hidden group-hover/field:flex"
                                )}
                              >
                                <span className="truncate">
                                  {field.role} ·{" "}
                                  {option === null ? m.label : field.label}
                                </span>
                                {selected && !readOnly && (
                                  <button
                                    type="button"
                                    aria-label={`${field.label} entfernen`}
                                    onPointerDown={(e) => e.stopPropagation()}
                                    onClick={(e) => {
                                      e.stopPropagation()
                                      remove(field.id)
                                    }}
                                    className="grid size-4 place-items-center rounded-[2px] hover:bg-white/25"
                                  >
                                    <XIcon className="size-3" />
                                  </button>
                                )}
                              </span>
                            )}
                            {selected && !readOnly && (
                              <span
                                aria-hidden
                                onPointerDown={(e) =>
                                  startDrag(e, field, "resize", option)
                                }
                                className={cn(
                                  "absolute right-0 bottom-0 size-2.5 translate-x-1/2 translate-y-1/2 cursor-nwse-resize rounded-[2px] border-2 border-white shadow-sm",
                                  colorOf(field.role).tag
                                )}
                              />
                            )}
                          </div>
                        )
                      })}
                  </div>
                ))}
            </div>
          </div>

          {/* Rolle, Felder der Rolle, Palette */}
          <aside className="flex flex-col gap-3 overflow-y-auto border-t p-3 lg:border-t-0 lg:border-l lg:pt-6">
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    variant="outline"
                    className="w-full justify-between"
                  />
                }
              >
                <span className="flex min-w-0 items-center gap-2">
                  <span
                    className={cn(
                      "size-2.5 shrink-0 rounded-full",
                      colorOf(role).dot
                    )}
                  />
                  <span className="truncate">{role}</span>
                </span>
                <ChevronDownIcon aria-hidden />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="min-w-56">
                {roles.map((name) => (
                  <DropdownMenuItem key={name} onClick={() => setRole(name)}>
                    <span
                      className={cn("size-2.5 rounded-full", colorOf(name).dot)}
                    />
                    {name}
                    <span className="ml-auto text-xs text-muted-foreground">
                      {fields.filter((f) => f.role === name).length}
                    </span>
                  </DropdownMenuItem>
                ))}
                {!readOnly && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      onClick={() =>
                        setRoleEdit({ mode: "rename", value: role })
                      }
                    >
                      <PencilIcon aria-hidden />„{role}“ umbenennen
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onClick={() =>
                        setRoleEdit({
                          mode: "add",
                          value: `Partei ${roles.length + 1}`,
                        })
                      }
                    >
                      <PlusIcon aria-hidden />
                      Partei hinzufügen
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
            {roleEdit && (
              <form
                className="flex gap-1"
                onSubmit={(e) => {
                  e.preventDefault()
                  saveRole()
                }}
              >
                <Input
                  autoFocus
                  aria-label={
                    roleEdit.mode === "rename"
                      ? "Neuer Name"
                      : "Name der Partei"
                  }
                  value={roleEdit.value}
                  maxLength={60}
                  placeholder="z. B. Kunde, Bürge"
                  onFocus={(e) => e.currentTarget.select()}
                  onKeyDown={(e) => e.key === "Escape" && setRoleEdit(null)}
                  onChange={(e) =>
                    setRoleEdit({ ...roleEdit, value: e.target.value })
                  }
                />
                <Button
                  type="submit"
                  size="icon"
                  aria-label={
                    roleEdit.mode === "rename" ? "Umbenennen" : "Hinzufügen"
                  }
                >
                  <CheckIcon aria-hidden />
                </Button>
              </form>
            )}

            <ul className="flex flex-col gap-1.5">
              {roleFields.length === 0 && (
                <li className="rounded-lg border border-dashed px-3 py-4 text-center text-xs text-muted-foreground">
                  Noch keine Felder für „{role}“.
                </li>
              )}
              {roleFields.map((field) => {
                const Icon = meta(field.type).icon
                const selected = field.id === selectedId
                return (
                  <li
                    key={field.id}
                    className={cn(
                      "rounded-lg border bg-card transition-colors",
                      selected
                        ? "border-foreground/20 shadow-xs"
                        : "hover:bg-muted/40"
                    )}
                  >
                    <div className="flex items-center gap-2 px-3 py-2">
                      <Icon
                        aria-hidden
                        className="size-4 shrink-0 text-muted-foreground"
                      />
                      <button
                        type="button"
                        className="min-w-0 flex-1 truncate text-left text-sm"
                        onClick={() => {
                          setSelectedId(field.id)
                          scrollTo(field.page)
                        }}
                      >
                        {field.label}
                        {field.required && (
                          <RequiredMark className="text-destructive" />
                        )}
                      </button>
                      <span className="text-xs text-muted-foreground tabular-nums">
                        S. {field.page}
                      </span>
                    </div>
                    {selected && !readOnly && (
                      <div className="flex flex-col gap-3 border-t p-3">
                        <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">
                          Bezeichnung
                          <Input
                            value={field.label}
                            maxLength={100}
                            onChange={(e) =>
                              update(field.id, { label: e.target.value })
                            }
                          />
                        </label>
                        {hasOptions(field.type) && (
                          <div className="flex flex-col gap-1.5">
                            <span className="text-xs font-medium text-muted-foreground">
                              Optionen
                            </span>
                            <ol className="flex flex-col gap-1.5">
                              {(field.options ?? []).map((option, i) => (
                                <li
                                  key={i}
                                  className="flex items-center gap-1.5"
                                >
                                  <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">
                                    {i + 1}.
                                  </span>
                                  <Input
                                    aria-label={`Option ${i + 1}`}
                                    value={option}
                                    maxLength={100}
                                    onChange={(e) =>
                                      setOption(field, i, e.target.value)
                                    }
                                  />
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={`Option ${i + 1} entfernen`}
                                    disabled={(field.options?.length ?? 0) <= 1}
                                    onClick={() => removeOption(field, i)}
                                  >
                                    <XIcon />
                                  </Button>
                                </li>
                              ))}
                            </ol>
                            <Button
                              variant="ghost"
                              size="sm"
                              className="self-start"
                              disabled={(field.options?.length ?? 0) >= 50}
                              onClick={() => addOption(field)}
                            >
                              <PlusIcon />
                              Option hinzufügen
                            </Button>
                          </div>
                        )}
                        {field.type === "date" && (
                          <label className="flex cursor-pointer items-start gap-2 text-sm">
                            <Switch
                              size="sm"
                              className="mt-0.5"
                              checked={Boolean(field.autoDate)}
                              onCheckedChange={(checked) =>
                                update(field.id, { autoDate: checked })
                              }
                            />
                            <span className="flex flex-col gap-0.5">
                              Datum der Unterschrift eintragen
                              <span className="text-xs text-muted-foreground">
                                Wird beim Signieren automatisch gesetzt, nicht
                                abgefragt.
                              </span>
                            </span>
                          </label>
                        )}
                        {field.type === "location" && (
                          <p className="text-xs text-muted-foreground">
                            Wird beim Signieren abgefragt und, wenn der Standort
                            freigegeben ist, per GPS vorausgefüllt. Gespeichert
                            wird nur der Ortsname.
                          </p>
                        )}
                        <div className="flex items-center justify-between gap-2">
                          {field.autoDate ? (
                            <span />
                          ) : (
                            <label className="flex cursor-pointer items-center gap-2 text-sm">
                              <Switch
                                size="sm"
                                checked={field.required}
                                onCheckedChange={(checked) =>
                                  update(field.id, { required: checked })
                                }
                              />
                              Pflichtfeld
                            </label>
                          )}
                          <DropdownMenu>
                            <DropdownMenuTrigger
                              render={<Button variant="ghost" size="xs" />}
                            >
                              Partei ändern
                              <ChevronDownIcon aria-hidden />
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                              {roles.map((name) => (
                                <DropdownMenuItem
                                  key={name}
                                  onClick={() => {
                                    update(field.id, { role: name })
                                    setRole(name)
                                  }}
                                >
                                  <span
                                    className={cn(
                                      "size-2.5 rounded-full",
                                      colorOf(name).dot
                                    )}
                                  />
                                  {name}
                                </DropdownMenuItem>
                              ))}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>

            {!readOnly && (
              <div className="grid grid-cols-3 gap-1.5 pt-2">
                {FIELD_TYPES.map((item) => {
                  const Icon = item.icon
                  const active = placing === item.type
                  return (
                    <button
                      key={item.type}
                      type="button"
                      draggable
                      onDragStart={(e) => {
                        e.dataTransfer.setData(DRAG_TYPE, item.type)
                        e.dataTransfer.effectAllowed = "copy"
                      }}
                      onClick={() => setPlacing(active ? null : item.type)}
                      aria-pressed={active}
                      className={cn(
                        "relative flex flex-col items-center gap-1 rounded-lg border border-dashed px-1 py-2.5 text-xs transition-colors",
                        active
                          ? "border-primary bg-primary/10 text-primary"
                          : "hover:border-foreground/30 hover:bg-muted/40"
                      )}
                    >
                      <Icon aria-hidden className="size-5" />
                      {item.label}
                    </button>
                  )
                })}
              </div>
            )}
            {placing && (
              <p className="text-xs text-muted-foreground">
                Auf die Seite klicken, um „{meta(placing).label}“ für {role} zu
                platzieren.
              </p>
            )}
          </aside>
        </div>
      )}
    </section>
  )
}
