import {
  CalendarIcon,
  CaseUpperIcon,
  CheckCheckIcon,
  CheckSquareIcon,
  CircleDotIcon,
  Columns3Icon,
  HashIcon,
  ImageIcon,
  MapPinIcon,
  PaperclipIcon,
  SignatureIcon,
  SquareChevronDownIcon,
  StampIcon,
  TypeIcon,
  type LucideIcon,
} from "lucide-react"

import type { SignatureField } from "@/lib/api"

export type FieldType = SignatureField["type"]

/** Feldtypen wie bei DocuSeal, in derselben Reihenfolge. */
export const FIELD_TYPES: {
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
export const hasOptions = (type: FieldType) =>
  type === "multiple" || type === "radio" || type === "select"

export type Area = Pick<
  SignatureField,
  "page" | "xPct" | "yPct" | "wPct" | "hPct"
>

/** Radio, Mehrfach und Auswahl: jede Option hat wie bei DocuSeal ihren eigenen Bereich auf der Seite. */
export const hasAreas = hasOptions
export const OPTION_W = 3
export const OPTION_H = 2.15
export const OPTION_GAP = 1.2

/** Das Feld selbst umfasst alle Bereiche seiner Optionen. */
export function withBox(field: SignatureField): SignatureField {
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
export const ROLE_COLORS = [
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
export const DEFAULT_ROLES = ["Partei 1"]
export const DRAG_TYPE = "application/x-manduo-field"

export const meta = (type: FieldType) =>
  FIELD_TYPES.find((t) => t.type === type) ?? FIELD_TYPES[0]
export const clamp = (v: number, min: number, max: number) =>
  Math.max(min, Math.min(max, v))
export const round2 = (v: number) => Math.round(v * 100) / 100

export function newId() {
  return `f-${crypto.randomUUID().slice(0, 8)}`
}
