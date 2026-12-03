import { SettingsPageContent } from "@/components/settings/settings-page-content"

export default async function SettingsModalPage({
  searchParams,
}: {
  searchParams: Promise<{ tab?: string | string[] }>
}) {
  const query = await searchParams
  return <SettingsPageContent tabParam={query.tab} isModal query={query} />
}
