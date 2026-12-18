import type { CRMAddress } from "@/lib/api"

export const ADDRESS_KINDS: { value: CRMAddress["kind"]; label: string }[] = [
  { value: "work", label: "Arbeit" },
  { value: "private", label: "Privat" },
  { value: "billing", label: "Rechnungsanschrift" },
  { value: "shipping", label: "Lieferanschrift" },
  { value: "pickup", label: "Abholanschrift" },
]

export const EMAIL_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "billing", label: "Rechnungsadresse" },
  { value: "private", label: "Privat" },
  { value: "autobox", label: "Autobox" },
  { value: "fax", label: "Fax" },
  { value: "mobile", label: "Mobil" },
  { value: "newsletter", label: "Newsletter" },
] as const

export const PHONE_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "mobile", label: "Mobil" },
  { value: "private", label: "Privat" },
  { value: "fax", label: "Fax" },
] as const

export const WEBSITE_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "shop", label: "Shop" },
  { value: "private", label: "Privat" },
  { value: "other", label: "Sonstiges" },
] as const
