"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  upload,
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

export type BankImportResult = {
  format: "camt" | "csv"
  imported: number
  duplicates: number
  skipped: number
  invalid: number
  foreign: number
  zero: number
  transfers: number
  matched: number
  accounts: {
    id: string
    name: string
    iban: string
    created: boolean
    imported: number
  }[]
}

/**
 * Kontoauszug als CAMT (camt.052/053/054) oder CSV einlesen. Die IBAN der Datei bestimmt das
 * Konto, fehlende Konten legt die API an; eindeutige Zahlungen werden zugeordnet.
 */
export async function importBankStatement(
  form: FormData
): Promise<
  { ok: true; result: BankImportResult } | { ok: false; error: string }
> {
  const file = form.get("file")
  if (!(file instanceof File) || file.size === 0)
    return { ok: false, error: "Bitte eine CAMT- oder CSV-Datei auswählen." }
  const account = String(form.get("paymentAccountId") ?? "")
  let result: BankImportResult | null = null
  const res = await submit({}, async () => {
    result = await upload<BankImportResult>(
      "/v1/bank-transactions/import",
      {
        ...(account && account !== "auto" ? { paymentAccountId: account } : {}),
        autoMatch: form.get("autoMatch") === "on",
      },
      file
    )
    revalidateBank()
  })
  if (res.error || !result)
    return { ok: false, error: res.error || "Import fehlgeschlagen." }
  return { ok: true, result }
}

/** Alle offenen Umsätze automatisch zuordnen, soweit das Ergebnis eindeutig ist. */
export async function autoMatchBankTransactions(): Promise<
  { ok: true; matched: number } | { ok: false; error: string }
> {
  let matched = 0
  const res = await submit({}, async () => {
    const out = await api<{ matched: number }>(
      "/v1/bank-transactions/auto-match",
      { method: "POST" }
    )
    matched = out.matched
    revalidateBank()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true, matched }
}

/** Buchung als Privateinlage, Privatentnahme oder wieder als normale Zahlung markieren. */
export async function setBankTransactionKind(
  id: string,
  kind: "regular" | "private_deposit" | "private_withdrawal"
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/bank-transactions/${encodeURIComponent(id)}/kind`, {
      method: "PUT",
      body: { kind },
    })
    revalidateBank()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}
