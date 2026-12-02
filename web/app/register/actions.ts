"use server"

import { authApi, type SignupResult } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function signupTenant(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "name",
    "slug",
    "planCode",
    "email",
    "displayName",
  ])
  let createdSlug = ""
  const state = await submit(values, async () => {
    const res = await authApi<SignupResult>("/v1/signup", {
      method: "POST",
      body: {
        name: values.name,
        slug: values.slug,
        planCode: values.planCode || "pro",
        email: values.email,
        displayName: values.displayName,
      },
    })
    createdSlug = res.slug
    return res
  })
  return state.ok
    ? {
        ...state,
        secret: `Mandant erstellt: ${createdSlug}.manduo.app (14-tägige Testphase aktiv)`,
      }
    : state
}
