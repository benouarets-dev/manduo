import { TabLinks } from "@/components/ui/tabs"

/** Reiter einer Website (/websites/[site]/…): Analytics und DSGVO & Cookie-Banner. */
export function WebsiteTabs({
  active,
  site,
}: {
  active: "analytics" | "cookies"
  site: string
}) {
  const base = `/websites/${encodeURIComponent(site)}`
  return (
    <TabLinks
      label="Website"
      items={[
        {
          href: `${base}/analytics`,
          label: "Analytics",
          active: active === "analytics",
        },
        {
          href: `${base}/cookies`,
          label: "DSGVO & Cookie-Banner",
          active: active === "cookies",
        },
      ]}
    />
  )
}
