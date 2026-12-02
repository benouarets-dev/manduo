import { redirect } from "next/navigation"

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/brand-kit">) {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(await searchParams)) {
    for (const item of Array.isArray(value) ? value : [value]) {
      if (item !== undefined) query.append(key, item)
    }
  }
  redirect(`/documents/brand-kit${query.size > 0 ? `?${query}` : ""}`)
}
