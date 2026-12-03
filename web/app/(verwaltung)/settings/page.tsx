import type { Metadata } from "next"

import { SettingsPageContent } from "@/components/settings/settings-page-content"

export const metadata: Metadata = { title: "Einstellungen" }

export default async function Page({ searchParams }: PageProps<"/settings">) {
  const query = await searchParams
  return (
    <SettingsPageContent tabParam={query.tab} isModal={false} query={query} />
  )
}
