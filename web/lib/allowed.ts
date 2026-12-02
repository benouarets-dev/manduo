/**
 * Server Actions sind öffentlich aufrufbar, TypeScript-Unions gelten zur Laufzeit nicht. Werte,
 * die in API-Pfade einfließen, deshalb gegen die erlaubte Liste prüfen (sonst z. B. „../“).
 */
export function allowed<const T extends string>(
  value: unknown,
  values: readonly T[]
): T {
  if (
    typeof value === "string" &&
    (values as readonly string[]).includes(value)
  ) {
    return value as T
  }
  throw new Error("Ungültiger Wert.")
}
