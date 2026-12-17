/** Eigenschaft einer Datenbank-Ansicht: Systemfeld des Objekts oder eigenes Feld. */
export type Property = {
  key: string
  name: string
  type:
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
  options?: string[]
  /** Lesbare Namen für Optionswerte (Systemstatus wie "open" → "Offen"). */
  labels?: Record<string, string>
  /** Eigenes Feld: auf dem Board per Ziehen änderbar. */
  custom?: boolean
}

/** Ein Datensatz in der Ansicht. */
export type DbRecord = {
  id: string
  title: string
  href: string
  props: Record<string, unknown>
}

export type Sort = { field: string; dir: "asc" | "desc" }
export type Filter = {
  field: string
  op: "is" | "is_not" | "contains" | "empty" | "not_empty"
  value?: string
}

export type ViewConfig = {
  groupBy?: string
  dateField?: string
  search?: string
  hidden?: string[]
  sorts?: Sort[]
  filters?: Filter[]
}

export type ViewDef = {
  /** Gespeicherte Ansichten haben eine UUID, eingebaute beginnen mit "default-". */
  id: string
  name: string
  layout: "table" | "board" | "calendar"
  config: ViewConfig
}
