import { redirect } from "next/navigation"

export default async function Page({ searchParams }: PageProps<"/requests">) {
  const params = await searchParams
  const query = new URLSearchParams({ view: "leads", requests: "1" })
  for (const name of ["q", "status"]) {
    const value = params[name]
    if (typeof value === "string" && value) query.set(`requests_${name}`, value)
  }
  if (typeof params.page === "string") query.set("requests", params.page)
  redirect(`/customers?${query}`)
}
