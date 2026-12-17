import type * as React from "react"

/** #RRGGBB oder der Ersatzwert. */
export function normalizeHex(
  hex: string | null | undefined,
  fallback: string
): string {
  const v = (hex ?? "").trim()
  return /^#[0-9a-f]{6}$/i.test(v) ? v : fallback
}

/** Lesbare Schriftfarbe auf der Markenfarbe (YIQ). */
export function contrastForeground(hex: string): string {
  const clean = hex.replace("#", "")
  const r = Number.parseInt(clean.slice(0, 2), 16)
  const g = Number.parseInt(clean.slice(2, 4), 16)
  const b = Number.parseInt(clean.slice(4, 6), 16)
  const yiq = (r * 299 + g * 587 + b * 114) / 1000
  return yiq >= 165 ? "#111827" : "#ffffff"
}

/**
 * Mandantenfarbe als Hauptaktion und Fokus („The Tenant Leads Rule“). Ohne gültige Farbe bleibt es
 * bei den neutralen Manduo-Farben.
 */
export function tenantAccentVars(
  accent: string | null | undefined
): React.CSSProperties | undefined {
  const hex = normalizeHex(accent, "")
  if (!hex) return undefined
  return {
    "--primary": hex,
    "--primary-hover": `color-mix(in oklch, ${hex}, black 10%)`,
    "--primary-foreground": contrastForeground(hex),
    "--ring": hex,
  } as React.CSSProperties
}
