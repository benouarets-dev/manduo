const dateTime = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "medium",
  timeStyle: "short",
  timeZone: "Europe/Berlin",
})
const berlinDate = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "medium",
  timeZone: "Europe/Berlin",
})

const date = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "medium",
  timeZone: "UTC",
})

export const formatDateTime = (value: string) =>
  dateTime.format(new Date(value))
export const formatBerlinDate = (value: string) =>
  berlinDate.format(new Date(value))

/** Datum ohne Uhrzeit, zum Beispiel `2026-12-31`. */
export const formatDate = (value: string) => date.format(new Date(value))

const berlinDay = new Intl.DateTimeFormat("sv-SE", {
  dateStyle: "short",
  timeZone: "Europe/Berlin",
})

export function todayISO() {
  return berlinDay.format(new Date())
}

/** Vorschlag: heute in 30 Tagen. */
export function defaultValidUntil() {
  const date = new Date()
  date.setUTCDate(date.getUTCDate() + 30)
  return date.toISOString().slice(0, 10)
}

/** Tage von heute (Berlin) bis zu einem Datum `YYYY-MM-DD`; negativ heißt vergangen. */
export function daysFromToday(value: string) {
  const day = (iso: string) => Date.parse(`${iso.slice(0, 10)}T00:00:00Z`)
  return Math.round((day(value) - day(todayISO())) / 86_400_000)
}
