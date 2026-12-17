import {
  AlignLeftIcon,
  ArrowUpRightIcon,
  AtSignIcon,
  CalendarIcon,
  CircleChevronDownIcon,
  EuroIcon,
  HashIcon,
  LinkIcon,
  ListChecksIcon,
  PhoneIcon,
  SquareCheckIcon,
  TypeIcon,
  type LucideIcon,
} from "lucide-react"

export type FieldType =
  | "text"
  | "long_text"
  | "number"
  | "currency"
  | "boolean"
  | "date"
  | "select"
  | "multi_select"
  | "email"
  | "url"
  | "phone"
  | "relation"

/** Feldtypen mit Namen, Symbol und kurzer Erklärung, wie in Notion-Eigenschaften. */
export const fieldTypes: {
  value: FieldType
  label: string
  hint: string
  icon: LucideIcon
}[] = [
  { value: "text", label: "Text", hint: "Kurzer Text", icon: TypeIcon },
  {
    value: "long_text",
    label: "Langer Text",
    hint: "Mehrere Zeilen",
    icon: AlignLeftIcon,
  },
  { value: "number", label: "Zahl", hint: "Auch mit Komma", icon: HashIcon },
  { value: "currency", label: "Betrag", hint: "In Euro", icon: EuroIcon },
  {
    value: "boolean",
    label: "Ja/Nein",
    hint: "Kontrollkästchen",
    icon: SquareCheckIcon,
  },
  { value: "date", label: "Datum", hint: "Tag", icon: CalendarIcon },
  {
    value: "select",
    label: "Auswahl",
    hint: "Eine Option",
    icon: CircleChevronDownIcon,
  },
  {
    value: "multi_select",
    label: "Mehrfachauswahl",
    hint: "Mehrere Optionen",
    icon: ListChecksIcon,
  },
  { value: "email", label: "E-Mail", hint: "Adresse", icon: AtSignIcon },
  { value: "url", label: "Link", hint: "Webadresse", icon: LinkIcon },
  { value: "phone", label: "Telefon", hint: "Nummer", icon: PhoneIcon },
  {
    value: "relation",
    label: "Verknüpfung",
    hint: "Mit einem anderen Datensatz",
    icon: ArrowUpRightIcon,
  },
]

export function fieldType(type: string) {
  return fieldTypes.find((t) => t.value === type) ?? fieldTypes[0]
}

/** Schlüssel aus dem Namen: „Größe (m²)“ → „groesse_m2“. */
export function keyFromName(name: string) {
  let key = name
    .toLowerCase()
    .replace(/ä/g, "ae")
    .replace(/ö/g, "oe")
    .replace(/ü/g, "ue")
    .replace(/ß/g, "ss")
    .normalize("NFKD")
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
  if (!/^[a-z]/.test(key)) key = `f_${key}`
  return key.slice(0, 48).replace(/_+$/, "") || "feld"
}
