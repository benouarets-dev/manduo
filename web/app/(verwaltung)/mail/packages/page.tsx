import { permanentRedirect } from "next/navigation"

export default async function Page({
  searchParams,
}: PageProps<"/mail/packages">) {
  const query = new URLSearchParams()
  for (const [key, values] of Object.entries(await searchParams)) {
    for (const value of [values].flat()) {
      if (value !== undefined) query.append(key, value)
    }
  }
  permanentRedirect(query.size ? `/packages?${query}` : "/packages")
}
