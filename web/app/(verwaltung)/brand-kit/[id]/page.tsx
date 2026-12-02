import { redirect } from "next/navigation"

export default async function Page({
  params,
  searchParams,
}: PageProps<"/brand-kit/[id]">) {
  const { id } = await params
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(await searchParams)) {
    for (const item of Array.isArray(value) ? value : [value]) {
      if (item !== undefined) query.append(key, item)
    }
  }
  redirect(
    `/documents/brand-kit/${encodeURIComponent(id)}${query.size > 0 ? `?${query}` : ""}`
  )
}
