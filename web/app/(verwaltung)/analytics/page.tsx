import { redirect } from "next/navigation"

/** Alte Adresse: Analytics liegt jetzt je Website unter /websites/[site]/analytics. */
export default async function Page({ searchParams }: PageProps<"/analytics">) {
  const { site } = await searchParams
  redirect(
    typeof site === "string"
      ? `/websites/${encodeURIComponent(site)}/analytics`
      : "/websites"
  )
}
