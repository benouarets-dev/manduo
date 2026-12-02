"use server"

import { revalidatePath } from "next/cache"

import { api, apiMultipart, type Expense, type ExpenseInput } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { submit } from "@/lib/submit"

function revalidateFinance() {
  revalidatePath("/overview")
  revalidatePath("/expenses")
  revalidatePath("/payments")
}

export async function saveExpenseStudio(
  form: FormData
): Promise<{ ok: true; expense: Expense } | { ok: false; error: string }> {
  const rawPayload = form.get("payload")
  if (typeof rawPayload !== "string") {
    return { ok: false, error: "Ungültige Formulardaten." }
  }
  let parsed: { id?: string; input: ExpenseInput }
  try {
    parsed = JSON.parse(rawPayload) as { id?: string; input: ExpenseInput }
  } catch {
    return { ok: false, error: "Ungültiges JSON-Format." }
  }

  let savedExpense: Expense | null = null
  const res = await submit({}, async () => {
    const saved = parsed.id
      ? await api<Expense>(`/v1/expenses/${encodeURIComponent(parsed.id)}`, {
          method: "PUT",
          body: parsed.input,
        })
      : await api<Expense>("/v1/expenses", {
          method: "POST",
          body: parsed.input,
        })

    const file = form.get("file")
    let finalExpense = saved
    if (file instanceof File && file.size > 0) {
      const fd = new FormData()
      fd.set("file", file, file.name)
      finalExpense = await apiMultipart<Expense>(
        `/v1/expenses/${encodeURIComponent(saved.id)}/receipt`,
        fd,
        {},
        "PUT"
      )
    }
    savedExpense = finalExpense
    revalidateFinance()
  })

  if (res.error || !savedExpense) {
    return { ok: false, error: res.error || "Fehler beim Speichern." }
  }
  return { ok: true, expense: savedExpense }
}

export async function deleteExpense(id: string): Promise<FormState> {
  return submit({}, async () => {
    const res = await api(`/v1/expenses/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateFinance()
    return res
  })
}
