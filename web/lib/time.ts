/** Genaue Dauer als h:mm:ss. */
export function formatSeconds(seconds: number) {
  const pad = (n: number) => String(n).padStart(2, "0")
  const s = Math.max(0, Math.floor(seconds))
  return `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`
}

/** Abrechenbare Dauer, immer ein Vielfaches von 15 Minuten. */
export function formatMinutes(minutes: number) {
  return `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, "0")} Std.`
}

const parts = new Intl.DateTimeFormat("sv-SE", {
  timeZone: "Europe/Berlin",
  dateStyle: "short",
  timeStyle: "medium",
})

/** Datum und Uhrzeit in Berlin, für Eingabefelder. */
export function berlinParts(value: string | Date) {
  const [date, time] = parts.format(new Date(value)).split(" ")
  return { date, time }
}

/** Wandelt Berliner Ortszeit um. Nicht vorhandene Uhrzeiten (Umstellung) werden verschoben. */
export function berlinToIso(date: string, time: string): string | null {
  const wanted = Date.parse(`${date}T${time}Z`)
  if (Number.isNaN(wanted)) return null
  const local = (instant: number) => {
    const p = berlinParts(new Date(instant))
    return Date.parse(`${p.date}T${p.time}Z`)
  }
  let instant = wanted
  for (let i = 0; i < 2; i++) instant += wanted - local(instant)
  return new Date(instant).toISOString()
}

export function nextDay(date: string) {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + 1)
  return d.toISOString().slice(0, 10)
}
