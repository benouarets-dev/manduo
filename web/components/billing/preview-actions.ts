"use server"

import { createNativeInvoice, updateNativeInvoice } from "./actions"
import {
  composeContract,
  updateComposedContract,
} from "@/components/collab/actions"
import {
  createBusinessLetters,
  updateBusinessLetter,
} from "@/components/collab/letter-actions"
import { createQuote, updateQuote } from "@/components/sales/actions"
import { capturePreview, type PreviewResult } from "@/lib/preview"

export type PreviewTarget =
  | { kind: "invoice"; id?: string }
  | { kind: "quote"; id?: string; version?: number }
  | { kind: "letter"; id?: string }
  | { kind: "contract"; id?: string }

/** Rendert das Formular über dieselbe Speicher-Aktion als PDF, ohne etwas zu speichern. */
export async function previewDocument(
  target: PreviewTarget,
  form: FormData
): Promise<PreviewResult> {
  return capturePreview(() => {
    switch (target.kind) {
      case "invoice":
        return target.id
          ? updateNativeInvoice(target.id, {}, form)
          : createNativeInvoice({}, form)
      case "quote":
        return target.id && target.version !== undefined
          ? updateQuote(target.id, target.version, {}, form)
          : createQuote({}, form)
      case "letter":
        return target.id
          ? updateBusinessLetter(target.id, {}, form)
          : createBusinessLetters({}, form)
      case "contract":
        return target.id
          ? updateComposedContract(target.id, {}, form)
          : composeContract({}, form)
    }
  })
}
