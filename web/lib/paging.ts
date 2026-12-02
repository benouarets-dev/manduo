import { fieldName, listFilters, type ListName } from "@/lib/filters"

export const perPage = 25

export type Params = Record<string, string | string[] | undefined>

/** Seitenzahl aus der Adresse; `param` unterscheidet mehrere Listen einer Seite. */
export function pageNumber(params: Params, param = "page") {
  const value = params[param]
  return typeof value === "string" && /^[1-9]\d{0,4}$/.test(value)
    ? Number(value)
    : 1
}

/** Suchbegriff einer Liste aus dem gemeinsamen URL-Format. */
export function listSearch(params: Params, param = "page") {
  const value = params[fieldName(param, "q")]
  return typeof value === "string" && value.length <= 200 ? value.trim() : ""
}

/** Abfrage einer Seite für die API, mit Suche und Filtern der Liste. */
export function pageQuery(params: Params, list: ListName, param = "page") {
  const query = new URLSearchParams({
    limit: String(perPage),
    page: String(pageNumber(params, param)),
  })
  const copy = (name: string, target: string) => {
    const value = params[fieldName(param, name)]
    if (typeof value === "string" && value !== "" && value.length <= 200) {
      query.set(target, value)
    }
  }
  const search = listSearch(params, param)
  if (search) query.set("search", search)
  for (const { name } of listFilters(list).filters) copy(name, name)
  return query.toString()
}
