import { formatDate } from "@/lib/dates"

/** Eigener Platzhalter wie {{preis}}: vor dem Versand festgelegt oder beim Signieren ausgefüllt. */
export type ContractVariable = {
  key: string
  label: string
  value: string
  fillBy: "sender" | "signer"
}

/** Eingebaute Platzhalter; Reihenfolge und Bezeichnungen wie im API-Renderer. */
export const BUILTIN_PLACEHOLDERS = [
  { key: "kunde", label: "Kundenname" },
  { key: "kundennummer", label: "Kunden-Nr." },
  { key: "kunde_ansprechpartner", label: "Ansprechpartner" },
  { key: "kunde_strasse", label: "Straße des Kunden" },
  { key: "kunde_plz", label: "PLZ des Kunden" },
  { key: "kunde_ort", label: "Ort des Kunden" },
  { key: "kunde_land", label: "Land des Kunden" },
  { key: "kunde_adresse", label: "Kundenadresse" },
  { key: "anbieter", label: "Unternehmen" },
  { key: "anbieter_strasse", label: "Eigene Straße" },
  { key: "anbieter_plz", label: "Eigene PLZ" },
  { key: "anbieter_ort", label: "Eigener Ort" },
  { key: "anbieter_adresse", label: "Eigene Adresse" },
  { key: "anbieter_email", label: "Eigene E-Mail" },
  { key: "anbieter_telefon", label: "Eigene Telefonnummer" },
  { key: "anbieter_website", label: "Eigene Website" },
  { key: "anbieter_vertreter", label: "Unterzeichner" },
  { key: "rolle_anbieter", label: "Rolle Anbieter" },
  { key: "rolle_kunde", label: "Rolle Kunde" },
  { key: "datum", label: "Vertragsdatum" },
  { key: "vertragsbeginn", label: "Vertragsbeginn" },
  { key: "vertragsende", label: "Vertragsende" },
  { key: "vertragsnummer", label: "Vertrags-Nr." },
  { key: "ort", label: "Ort" },
] as const

export const VARIABLE_KEY_RE = /^[a-z][a-z0-9_]{0,39}$/

export function isBuiltinPlaceholder(key: string) {
  return BUILTIN_PLACEHOLDERS.some((p) => p.key === key)
}

type PlaceholderContext = {
  isTemplate: boolean
  customer?: {
    name: string
    number?: string
    primaryContact?: string
    street?: string
    postalCode?: string
    city?: string
  } | null
  provider: {
    name: string
    street?: string
    postalCode?: string
    city?: string
    email?: string
    phone?: string
    website?: string
    contact?: string
  }
  providerSignerName: string
  providerRoleLabel: string
  customerRoleLabel: string
  contractNumber: string
  contractDate: string
  effectiveDate: string
  validUntil: string
  place: string
  variables: ContractVariable[]
}

/** Anzeige eines Platzhalters: Text wie im PDF oder ein Ausfüllfeld für die unterzeichnende Person. */
export type PlaceholderDisplay = {
  text: string
  label: string
  field?: boolean
}

const dateOrEmpty = (iso: string) => (iso ? formatDate(iso) : "")
const joinParts = (...parts: (string | undefined)[]) =>
  parts
    .map((p) => (p ?? "").trim())
    .filter(Boolean)
    .join(", ")

/** Werte aller Platzhalter wie interpolateContractText im API (Vertragstext). */
export function resolvePlaceholders(
  ctx: PlaceholderContext
): Record<string, PlaceholderDisplay> {
  const c = ctx.customer ?? null
  const p = ctx.provider
  const values: Record<string, string> = {
    kunde: c?.name ?? "",
    kundennummer: c?.number ?? "",
    kunde_ansprechpartner: c?.primaryContact ?? "",
    kunde_strasse: c?.street ?? "",
    kunde_plz: c?.postalCode ?? "",
    kunde_ort: c?.city ?? "",
    kunde_land: c ? "DE" : "",
    kunde_adresse: joinParts(
      c?.street,
      [c?.postalCode, c?.city].filter(Boolean).join(" ")
    ),
    anbieter: p.name,
    anbieter_strasse: p.street ?? "",
    anbieter_plz: p.postalCode ?? "",
    anbieter_ort: p.city ?? "",
    anbieter_adresse: joinParts(
      p.street,
      [p.postalCode, p.city].filter(Boolean).join(" ")
    ),
    anbieter_email: p.email ?? "",
    anbieter_telefon: p.phone ?? "",
    anbieter_website: p.website ?? "",
    anbieter_vertreter: ctx.providerSignerName || p.contact || "",
    rolle_anbieter: ctx.providerRoleLabel,
    rolle_kunde: ctx.customerRoleLabel,
    datum: dateOrEmpty(ctx.contractDate),
    vertragsbeginn: dateOrEmpty(ctx.effectiveDate),
    vertragsende: dateOrEmpty(ctx.validUntil),
    vertragsnummer: ctx.contractNumber,
    ort: ctx.place || p.city || "",
  }
  const out: Record<string, PlaceholderDisplay> = {}
  for (const { key, label } of BUILTIN_PLACEHOLDERS) {
    const value = values[key]
    out[key] = {
      label,
      text: value || (ctx.isTemplate ? `[${label}]` : ""),
    }
  }
  for (const v of ctx.variables) {
    if (!VARIABLE_KEY_RE.test(v.key) || out[v.key]) continue
    const label = v.label.trim() || v.key
    out[v.key] =
      v.fillBy === "signer"
        ? { label, text: "", field: true }
        : { label, text: v.value.trim() || `[${label}]` }
  }
  return out
}
