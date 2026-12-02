import { redirect } from "next/navigation"

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/invoices">) {
  const query = await searchParams
  const params = new URLSearchParams()
  if (typeof query.q === "string") params.set("q", query.q)
  if (typeof query.page === "string") params.set("page", query.page)
  const suffix = params.toString()
  redirect(suffix ? `/billing/invoices?${suffix}` : "/billing/invoices")
}
