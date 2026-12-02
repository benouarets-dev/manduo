"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export type CustomerAddress = {
  id: string
  customerId: string
  label: string
  kind: "billing" | "shipping" | "site" | "other"
  street: string
  postalCode: string
  city: string
  country: string
  createdAt: string
}

export async function createCustomerAddress(
  customerId: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, [
    "label",
    "kind",
    "street",
    "postalCode",
    "city",
    "country",
  ])
  return submit(values, () =>
    api(`/v1/customers/${encodeURIComponent(customerId)}/addresses`, {
      method: "POST",
      body: values,
    })
  )
}

export async function deleteCustomerAddress(
  customerId: string,
  addressId: string
) {
  return submit({}, () =>
    api(
      `/v1/customers/${encodeURIComponent(customerId)}/addresses/${encodeURIComponent(addressId)}`,
      { method: "DELETE" }
    )
  )
}
