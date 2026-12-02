"use server"

import { revalidatePath } from "next/cache"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

/** Ändert die eigenen Angaben: Name, E-Mail, Telefon und Position. */
export async function updateProfile(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["displayName", "email", "phone", "jobTitle"])
  const state = await submit(values, () =>
    api("/v1/me", { method: "PUT", body: values })
  )
  if (state.ok) revalidatePath("/", "layout")
  return state
}
