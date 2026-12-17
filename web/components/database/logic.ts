import type { DbRecord, Filter, Property, ViewConfig } from "./types"

const collator = new Intl.Collator("de", { numeric: true, sensitivity: "base" })

export function isEmpty(value: unknown) {
  return (
    value === undefined ||
    value === null ||
    value === "" ||
    (Array.isArray(value) && value.length === 0)
  )
}

/** Text eines Werts für Suche und Filter. */
export function valueText(property: Property | undefined, value: unknown) {
  if (isEmpty(value)) return ""
  if (Array.isArray(value))
    return value.map((v) => property?.labels?.[v] ?? v).join(", ")
  const s = String(value)
  return property?.labels?.[s] ?? s
}

function matches(record: DbRecord, filter: Filter, property?: Property) {
  const value =
    filter.field === "title" ? record.title : record.props[filter.field]
  switch (filter.op) {
    case "empty":
      return isEmpty(value)
    case "not_empty":
      return !isEmpty(value)
    case "is":
      return Array.isArray(value)
        ? value.includes(filter.value)
        : String(value ?? "") === filter.value
    case "is_not":
      return Array.isArray(value)
        ? !value.includes(filter.value)
        : String(value ?? "") !== filter.value
    case "contains":
      return valueText(property, value)
        .toLowerCase()
        .includes((filter.value ?? "").toLowerCase())
  }
}

function compare(a: unknown, b: unknown) {
  if (isEmpty(a) && isEmpty(b)) return 0
  if (isEmpty(a)) return 1
  if (isEmpty(b)) return -1
  if (typeof a === "number" && typeof b === "number") return a - b
  if (typeof a === "boolean" && typeof b === "boolean")
    return Number(b) - Number(a)
  return collator.compare(String(a), String(b))
}

/** Suche, Filter und Sortierung einer Ansicht, wie Notion sie anwendet. */
export function apply(
  records: DbRecord[],
  properties: Property[],
  config: ViewConfig
) {
  const byKey = new Map(properties.map((p) => [p.key, p]))
  const q = (config.search ?? "").trim().toLowerCase()
  let out = records.filter(
    (r) =>
      (!q ||
        r.title.toLowerCase().includes(q) ||
        properties.some((p) =>
          valueText(p, r.props[p.key]).toLowerCase().includes(q)
        )) &&
      (config.filters ?? []).every((f) => matches(r, f, byKey.get(f.field)))
  )
  const sorts = config.sorts ?? []
  if (sorts.length) {
    out = [...out].sort((a, b) => {
      for (const s of sorts) {
        const av = s.field === "title" ? a.title : a.props[s.field]
        const bv = s.field === "title" ? b.title : b.props[s.field]
        const c = compare(av, bv)
        if (c !== 0) return s.dir === "desc" ? -c : c
      }
      return 0
    })
  }
  return out
}

/** Spalten eines Boards: Optionen in ihrer Reihenfolge, dazu „Ohne …“ für leere Werte. */
export function groups(
  records: DbRecord[],
  property: Property
): { value: string | null; label: string; records: DbRecord[] }[] {
  const values = property.options ?? [
    ...new Set(
      records
        .map((r) => r.props[property.key])
        .filter((v) => !isEmpty(v))
        .map(String)
    ),
  ]
  const out: { value: string | null; label: string; records: DbRecord[] }[] =
    values.map((value) => ({
      value,
      label: property.labels?.[value] ?? value,
      records: records.filter((r) => {
        const v = r.props[property.key]
        return Array.isArray(v) ? v.includes(value) : String(v ?? "") === value
      }),
    }))
  const none = records.filter((r) => isEmpty(r.props[property.key]))
  if (none.length || property.custom) {
    out.push({ value: null, label: `Ohne ${property.name}`, records: none })
  }
  return out
}
