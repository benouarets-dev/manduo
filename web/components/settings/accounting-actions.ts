"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  type AccountingParty,
  type AccountingPartyInput,
  type CostCenter,
  type CostCenterInput,
  type PaymentAccount,
  type PaymentAccountInput,
  type PaymentMethod,
  type PaymentMethodInput,
} from "@/lib/api"
import { submit } from "@/lib/submit"

function revalidateAccounting() {
  revalidatePath("/settings")
  revalidatePath("/overview")
  revalidatePath("/payments")
  revalidatePath("/expenses")
}

export async function createPaymentAccount(
  input: PaymentAccountInput
): Promise<{ ok: true; item: PaymentAccount } | { ok: false; error: string }> {
  let saved: PaymentAccount | null = null
  const res = await submit({}, async () => {
    saved = await api<PaymentAccount>("/v1/payment-accounts", {
      method: "POST",
      body: input,
    })
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function updatePaymentAccount(
  id: string,
  input: PaymentAccountInput
): Promise<{ ok: true; item: PaymentAccount } | { ok: false; error: string }> {
  let saved: PaymentAccount | null = null
  const res = await submit({}, async () => {
    saved = await api<PaymentAccount>(
      `/v1/payment-accounts/${encodeURIComponent(id)}`,
      { method: "PUT", body: input }
    )
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function setDefaultPaymentAccount(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/payment-accounts/${encodeURIComponent(id)}/default`, {
      method: "POST",
    })
    revalidateAccounting()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function deletePaymentAccount(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/payment-accounts/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateAccounting()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function createPaymentMethod(
  input: PaymentMethodInput
): Promise<{ ok: true; item: PaymentMethod } | { ok: false; error: string }> {
  let saved: PaymentMethod | null = null
  const res = await submit({}, async () => {
    saved = await api<PaymentMethod>("/v1/payment-methods", {
      method: "POST",
      body: input,
    })
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function setDefaultPaymentMethod(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/payment-methods/${encodeURIComponent(id)}/default`, {
      method: "POST",
    })
    revalidateAccounting()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function deletePaymentMethod(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/payment-methods/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateAccounting()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function createCostCenter(
  input: CostCenterInput
): Promise<{ ok: true; item: CostCenter } | { ok: false; error: string }> {
  let saved: CostCenter | null = null
  const res = await submit({}, async () => {
    saved = await api<CostCenter>("/v1/cost-centers", {
      method: "POST",
      body: input,
    })
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function updateCostCenter(
  id: string,
  input: CostCenterInput
): Promise<{ ok: true; item: CostCenter } | { ok: false; error: string }> {
  let saved: CostCenter | null = null
  const res = await submit({}, async () => {
    saved = await api<CostCenter>(
      `/v1/cost-centers/${encodeURIComponent(id)}`,
      { method: "PUT", body: input }
    )
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function deleteCostCenter(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/cost-centers/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateAccounting()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function updateAccountingParty(
  id: string,
  input: AccountingPartyInput
): Promise<{ ok: true; item: AccountingParty } | { ok: false; error: string }> {
  let saved: AccountingParty | null = null
  const res = await submit({}, async () => {
    saved = await api<AccountingParty>(
      `/v1/accounting/parties/${encodeURIComponent(id)}`,
      { method: "PUT", body: input }
    )
    revalidateAccounting()
  })
  if (res.error || !saved) return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}
