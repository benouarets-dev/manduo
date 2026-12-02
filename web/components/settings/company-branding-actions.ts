"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  upload,
  type Branding,
  type Member,
  type NumberRange,
  type TextTemplate,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { parseDecimal } from "@/lib/money"
import { read, submit } from "@/lib/submit"

const ownerLabelForLegalForm: Record<string, string> = {
  einzelunternehmen: "Inhaber/-in:",
  freiberufler: "Inhaber/-in:",
  gbr: "Gesellschafter:",
  ohg: "Gesellschafter:",
  kg: "Persönlich haftender Gesellschafter:",
  partg: "Partner:",
  ug: "Geschäftsführung:",
  gmbh: "Geschäftsführung:",
  gmbh_co_kg: "Geschäftsführung:",
  ag: "Vorstand:",
  verein: "Vorstand:",
}

export async function saveCompanySettings(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "name",
    "street",
    "postalCode",
    "city",
    "contact",
    "email",
    "phone",
    "website",
    "iban",
    "bankName",
    "bic",
    "legalForm",
    "ownerName",
    "commercialRegister",
    "registerCourt",
    "vatId",
    "taxNumber",
    "taxRegime",
    "defaultVatRate",
    "foundedYear",
    "priorYearExternalTurnoverCents",
    "currentYearExternalTurnoverCents",
  ])
  const legalForm = values.legalForm || "einzelunternehmen"
  const ownerLabel = ownerLabelForLegalForm[legalForm] ?? "Inhaber/-in:"
  const foundedYear =
    values.foundedYear && /^\d{4}$/.test(values.foundedYear)
      ? Number(values.foundedYear)
      : null

  return submit(values, async () => {
    const existing = await api<Record<string, unknown> | null>(
      "/v1/billing-profile"
    ).catch(() => null)
    await api("/v1/billing-profile", {
      method: "PUT",
      body: {
        name: values.name,
        street: values.street,
        postalCode: values.postalCode,
        city: values.city,
        vatId: values.vatId || String(existing?.vatId ?? ""),
        taxNumber: values.taxNumber || String(existing?.taxNumber ?? ""),
        contact: values.contact || values.ownerName,
        email: values.email,
        phone: values.phone,
        iban: values.iban,
        taxRegime:
          values.taxRegime || String(existing?.taxRegime ?? "standard"),
        defaultVatRate: Number(
          values.defaultVatRate || existing?.defaultVatRate || 1900
        ),
        foundedYear:
          foundedYear ??
          (typeof existing?.foundedYear === "number"
            ? existing.foundedYear
            : null),
        priorYearExternalTurnoverCents: Number(
          values.priorYearExternalTurnoverCents ||
            existing?.priorYearExternalTurnoverCents ||
            0
        ),
        currentYearExternalTurnoverCents: Number(
          values.currentYearExternalTurnoverCents ||
            existing?.currentYearExternalTurnoverCents ||
            0
        ),
        registryCourt:
          values.registerCourt || String(existing?.registryCourt ?? ""),
        commercialRegisterNumber:
          values.commercialRegister ||
          String(existing?.commercialRegisterNumber ?? ""),
        profitMethod: String(existing?.profitMethod ?? "eur"),
        chartOfAccounts: String(existing?.chartOfAccounts ?? "SKR04"),
        priceInputMode: String(existing?.priceInputMode ?? "gross"),
      },
    })
    const normalizedWebsite =
      values.website && !/^https?:\/\//i.test(values.website)
        ? `https://${values.website}`
        : values.website
    const curBranding = await api<Branding>("/v1/branding")
    await api<Branding>("/v1/branding", {
      method: "PUT",
      body: {
        accent: curBranding.accent,
        secondary: curBranding.secondary,
        logoUrl: curBranding.logoUrl,
        website: normalizedWebsite,
        bankName: values.bankName,
        bic: values.bic,
        legalForm,
        ownerLabel,
        ownerName: values.ownerName,
        commercialRegister: values.commercialRegister,
        registerCourt: values.registerCourt,
        senderLine: curBranding.senderLine,
        showFoldMarks: curBranding.showFoldMarks,
      },
    })
    revalidatePath("/settings")
    revalidatePath("/letters")
    revalidatePath("/quotes")
    revalidatePath("/invoices")
  })
}

export async function saveEstimatedProfitTax(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["estimatedProfitTaxRate"])
  const estimate = values.estimatedProfitTaxRate.trim()
  const percentage = estimate.replace(/\s*%$/, "").replace(".", ",")
  const bps = estimate ? parseDecimal(percentage, 2) : 0
  if (bps === null || bps < 0 || bps > 10_000) {
    const error = "Gib einen Prozentsatz zwischen 0 und 100 an."
    return { error, errors: { estimatedProfitTaxRate: error }, values }
  }
  return submit(values, async () => {
    await api<void>("/v1/billing-profile/profit-tax", {
      method: "PUT",
      body: { estimatedProfitTaxBps: bps },
    })
    revalidatePath("/settings")
    revalidatePath("/overview")
  })
}

export async function saveTaxSettings(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "name",
    "street",
    "postalCode",
    "city",
    "contact",
    "email",
    "phone",
    "iban",
    "vatId",
    "taxNumber",
    "registryCourt",
    "commercialRegisterNumber",
    "taxRegime",
    "profitMethod",
    "chartOfAccounts",
    "priceInputMode",
    "defaultVatRate",
    "foundedYear",
    "priorYearExternalTurnover",
    "currentYearExternalTurnover",
  ])
  const errors: Record<string, string> = {}
  let foundedYear: number | null = null
  if (values.foundedYear.trim() !== "") {
    if (!/^\d{4}$/.test(values.foundedYear.trim())) {
      errors.foundedYear = "Bitte ein vierstelliges Jahr angeben."
    } else {
      foundedYear = Number(values.foundedYear.trim())
    }
  }
  let priorYearExternalTurnoverCents = 0
  if (values.priorYearExternalTurnover.trim() !== "") {
    const parsed = parseDecimal(values.priorYearExternalTurnover, 2)
    if (parsed === null || parsed < 0) {
      errors.priorYearExternalTurnover =
        "Bitte einen gültigen Euro-Betrag angeben."
    } else {
      priorYearExternalTurnoverCents = parsed
    }
  }
  let currentYearExternalTurnoverCents = 0
  if (values.currentYearExternalTurnover.trim() !== "") {
    const parsed = parseDecimal(values.currentYearExternalTurnover, 2)
    if (parsed === null || parsed < 0) {
      errors.currentYearExternalTurnover =
        "Bitte einen gültigen Euro-Betrag angeben."
    } else {
      currentYearExternalTurnoverCents = parsed
    }
  }
  if (Object.keys(errors).length > 0) {
    return { error: "Bitte prüfe die markierten Felder.", errors, values }
  }
  return submit(values, async () => {
    const existing = await api<Record<string, unknown> | null>(
      "/v1/billing-profile"
    ).catch(() => null)
    await api("/v1/billing-profile", {
      method: "PUT",
      body: {
        name: values.name || String(existing?.name ?? ""),
        street: values.street || String(existing?.street ?? ""),
        postalCode: values.postalCode || String(existing?.postalCode ?? ""),
        city: values.city || String(existing?.city ?? ""),
        vatId: values.vatId,
        taxNumber: values.taxNumber,
        contact: values.contact || String(existing?.contact ?? ""),
        email: values.email || String(existing?.email ?? ""),
        phone: values.phone || String(existing?.phone ?? ""),
        iban: values.iban || String(existing?.iban ?? ""),
        taxRegime: values.taxRegime || "standard",
        defaultVatRate: Number(values.defaultVatRate || 1900),
        registryCourt: values.registryCourt || "",
        commercialRegisterNumber: values.commercialRegisterNumber || "",
        profitMethod: values.profitMethod || "eur",
        chartOfAccounts: values.chartOfAccounts || "SKR04",
        priceInputMode: values.priceInputMode || "gross",
        foundedYear,
        priorYearExternalTurnoverCents,
        currentYearExternalTurnoverCents,
      },
    })
    revalidatePath("/settings")
    revalidatePath("/expenses")
    revalidatePath("/overview")
  })
}

export async function saveBrandingSettings(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["accent", "secondary", "logoUrl", "senderLine"])
  const showFoldMarks = form.get("showFoldMarks") === "on"
  return submit(values, async () => {
    const cur = await api<Branding>("/v1/branding")
    await api<Branding>("/v1/branding", {
      method: "PUT",
      body: {
        accent: values.accent,
        secondary: values.secondary,
        logoUrl: values.logoUrl,
        website: cur.website,
        bankName: cur.bankName,
        bic: cur.bic,
        legalForm: cur.legalForm,
        ownerLabel: cur.ownerLabel,
        ownerName: cur.ownerName,
        commercialRegister: cur.commercialRegister,
        registerCourt: cur.registerCourt,
        senderLine: values.senderLine,
        showFoldMarks,
      },
    })
    revalidatePath("/settings")
    revalidatePath("/letters")
    revalidatePath("/quotes")
    revalidatePath("/invoices")
  })
}

export async function uploadBrandingLogo(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const file = form.get("file")
  if (!(file instanceof File) || file.size === 0) {
    return { error: "Bitte zuerst eine Logo-Datei auswählen." }
  }
  if (file.size > 2 * 1024 * 1024) {
    return { error: "Die Logo-Datei darf maximal 2 MB groß sein." }
  }
  return submit({}, async () => {
    await upload<Branding>("/v1/branding/logo", {}, file)
    revalidatePath("/settings")
    revalidatePath("/letters")
    revalidatePath("/quotes")
    revalidatePath("/invoices")
  })
}

export async function deleteBrandingLogo(): Promise<FormState> {
  return submit({}, async () => {
    await api<Branding>("/v1/branding/logo", { method: "DELETE" })
    revalidatePath("/settings")
    revalidatePath("/letters")
    revalidatePath("/quotes")
    revalidatePath("/invoices")
  })
}

export async function createTextTemplate(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "docType", "body"])
  const isDefault = form.get("isDefault") === "on"
  return submit(values, async () => {
    await api<TextTemplate>("/v1/text-templates", {
      method: "POST",
      body: {
        name: values.name,
        docType: values.docType,
        body: values.body,
        isDefault,
      },
    })
    revalidatePath("/settings")
  })
}

export async function updateTextTemplate(
  id: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "docType", "body"])
  const isDefault = form.get("isDefault") === "on"
  return submit(values, async () => {
    await api<TextTemplate>(`/v1/text-templates/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: {
        name: values.name,
        docType: values.docType,
        body: values.body,
        isDefault,
      },
    })
    revalidatePath("/settings")
  })
}

export async function deleteTextTemplate(id: string): Promise<FormState> {
  return submit({}, async () => {
    await api(`/v1/text-templates/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidatePath("/settings")
  })
}

export async function saveNumberRange(
  kind: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "pattern",
    "minDigits",
    "nextValue",
    "resetPeriod",
  ])
  return submit(values, async () => {
    await api<NumberRange>(`/v1/number-ranges/${encodeURIComponent(kind)}`, {
      method: "PUT",
      body: {
        pattern: values.pattern,
        minDigits: Number(values.minDigits || 4),
        nextValue: Number(values.nextValue || 1),
        resetPeriod: values.resetPeriod || "yearly",
      },
    })
    revalidatePath("/settings")
  })
}

export async function updateMemberExternalRef(
  memberId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["employeeNumber", "externalRef"])
  const empNo = Number.parseInt(values.employeeNumber.trim(), 10)
  if (!Number.isFinite(empNo) || empNo < 1) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: {
        employeeNumber: "Bitte eine gültige Mitarbeiternummer ab 1 angeben.",
      },
      values,
    }
  }
  return submit(values, async () => {
    await api<Member>(`/v1/members/${encodeURIComponent(memberId)}`, {
      method: "PUT",
      body: {
        employeeNumber: empNo,
        externalRef: values.externalRef.trim(),
      },
    })
    revalidatePath("/settings")
    revalidatePath("/letters")
    revalidatePath("/quotes")
    revalidatePath("/invoices")
  })
}
