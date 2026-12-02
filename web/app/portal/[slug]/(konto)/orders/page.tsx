import { redirect } from "next/navigation"

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/orders">) {
  const query = await searchParams
  const params = new URLSearchParams({ kind: "order" })
  if (typeof query.q === "string") params.set("q", query.q)
  if (typeof query.page === "string") params.set("page", query.page)
  redirect(`/billing?${params}`)
}
