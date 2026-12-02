import { redirect } from "next/navigation"

export default async function Page({ searchParams }: PageProps<"/mail">) {
  const { tab, ...filters } = await searchParams
  const view = tab === "domains" || tab === "tenants" ? tab : "mailboxes"
  const query = new URLSearchParams()
  for (const [name, values] of Object.entries(filters)) {
    for (const value of [values].flat()) {
      if (value !== undefined) query.append(name, value)
    }
  }
  const suffix = query.size ? `?${query}` : ""
  redirect(`/mail/${view}${suffix}`)
}
