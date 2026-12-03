import { redirect } from "next/navigation"

/** Eine Website öffnet mit ihrer Analytics. */
export default async function Page({ params }: PageProps<"/websites/[site]">) {
  const { site } = await params
  redirect(`/websites/${encodeURIComponent(site)}/analytics`)
}
