"use server"

import {
  api,
  type Customer,
  type CustomerCreateInput,
  type CustomerInput,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { idempotency, read, submit } from "@/lib/submit"

const shared = [
  "kind",
  "number",
  "email",
  "phone",
  "street",
  "postalCode",
  "city",
  "country",
]

function customerValues(form: FormData) {
  const own =
    form.get("kind") === "person"
      ? ["firstName", "lastName"]
      : ["name", "vatId", "leitwegId"]
  return read(form, [...shared, ...own])
}

export async function createCustomer(_: FormState, form: FormData) {
  const values = { ...customerValues(form), ...read(form, ["customerType"]) }
  return submit(values, () =>
    api<Customer>("/v1/customers", {
      method: "POST",
      body: values as CustomerCreateInput,
      headers: idempotency(form),
    })
  )
}

export async function updateCustomer(
  id: string,
  version: number,
  _: FormState,
  form: FormData
) {
  const values = customerValues(form)
  return submit(values, () =>
    api<Customer>(`/v1/customers/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: values as CustomerInput,
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function setArchived(id: string, archived: boolean) {
  const action = archived ? "archive" : "restore"
  return submit({}, () =>
    api<Customer>(`/v1/customers/${encodeURIComponent(id)}/${action}`, {
      method: "POST",
    })
  )
}
