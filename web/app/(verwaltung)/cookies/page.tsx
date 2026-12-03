import { redirect } from "next/navigation"

/** Alte Adresse: DSGVO & Cookies liegt jetzt je Website unter /websites/[site]/cookies. */
export default async function Page({ searchParams }: PageProps<"/cookies">) {
  const { site } = await searchParams
  redirect(
    typeof site === "string"
      ? `/websites/${encodeURIComponent(site)}/cookies`
      : "/websites"
  )
}
