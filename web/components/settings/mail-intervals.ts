/** Auswahl für „Eingang mitlesen“; gilt in Server- und Client-Komponenten. */
export const syncIntervals = [1, 2, 5, 10, 15, 30, 60, 120, 240, 720, 1440]

export function intervalLabel(minutes: number) {
  if (minutes < 60)
    return minutes === 1 ? "jede Minute" : `alle ${minutes} Minuten`
  const hours = minutes / 60
  if (!Number.isInteger(hours)) return `alle ${minutes} Minuten`
  if (hours === 1) return "stündlich"
  return hours === 24 ? "täglich" : `alle ${hours} Stunden`
}
