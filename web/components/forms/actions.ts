"use server"

import { api, type WebFormField } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function saveWebForm(
  formId: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "slug",
    "title",
    "description",
    "submitLabel",
    "successMessage",
    "redirectUrl",
    "fieldsJson",
  ])
  let fields: WebFormField[] = []
  try {
    fields = JSON.parse(values.fieldsJson || "[]") as WebFormField[]
  } catch {
    return {
      ok: false,
      error: "Ungültige Felddefinitionen.",
      values,
    }
  }
  return submit(values, () =>
    api(formId ? `/v1/forms/${encodeURIComponent(formId)}` : "/v1/forms", {
      method: formId ? "PUT" : "POST",
      body: {
        slug: values.slug,
        title: values.title,
        description: values.description,
        submitLabel: values.submitLabel,
        successMessage: values.successMessage,
        redirectUrl: values.redirectUrl,
        createRequest: form.get("createRequest") === "on",
        active: form.get("active") !== "off",
        fields,
      },
    })
  )
}

export async function deleteWebForm(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/forms/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}
