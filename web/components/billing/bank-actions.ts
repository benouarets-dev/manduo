"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  type BankTransaction,
  type BankTransactionInput,
  type BankTransactionMatchInput,
} from "@/lib/api"
import { submit } from "@/lib/submit"

function revalidateBank() {
  revalidatePath("/payments")
  revalidatePath("/overview")
  revalidatePath("/invoices")
  revalidatePath("/expenses")
}

export async function createBankTransaction(
  input: BankTransactionInput
): Promise<{ ok: true; item: BankTransaction } | { ok: false; error: string }> {
  let saved: BankTransaction | null = null
  const res = await submit({}, async () => {
    saved = await api<BankTransaction>("/v1/bank-transactions", {
      method: "POST",
      body: input,
    })
    revalidateBank()
  })
  if (res.error || !saved)
    return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

/** Umbuchung zwischen zwei eigenen Konten, etwa Bargeld vom Geschäftskonto in die Kasse. */
export async function createBankTransfer(input: {
  fromAccountId: string
  toAccountId: string
  bookingDate: string
  amountCents: number
  purpose: string
}): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api("/v1/bank-transactions/transfer", {
      method: "POST",
      body: input,
    })
    revalidateBank()
  })
  if (res.error || res.errors) {
    return {
      ok: false,
      error:
        res.error ||
        Object.values(res.errors ?? {})[0] ||
        "Umbuchung konnte nicht gespeichert werden.",
    }
  }
  return { ok: true }
}

/** Noch keinem Beleg und keiner Rechnung zugeordnete Bank-Transaktionen, etwa für den Beleg-Scan. */
export async function listUnmatchedBankTransactions(): Promise<
  BankTransaction[]
> {
  try {
    const res = await api<{ items: BankTransaction[] }>(
      "/v1/bank-transactions?limit=200"
    )
    return res.items.filter((tx) => !tx.matched)
  } catch {
    return []
  }
}

export async function matchBankTransaction(
  id: string,
  input: BankTransactionMatchInput
): Promise<{ ok: true; item: BankTransaction } | { ok: false; error: string }> {
  let saved: BankTransaction | null = null
  const res = await submit({}, async () => {
    saved = await api<BankTransaction>(
      `/v1/bank-transactions/${encodeURIComponent(id)}/match`,
      {
        method: "POST",
        body: input,
      }
    )
    revalidateBank()
  })
  if (res.error || !saved)
    return { ok: false, error: res.error || "Fehler beim Zuordnen." }
  return { ok: true, item: saved }
}

export async function deleteBankTransaction(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/bank-transactions/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateBank()
    return true
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}
