import { NewTabHint } from "@/components/new-tab-hint"
import { ExternalLinkIcon, ScaleIcon } from "lucide-react"
import type { Metadata } from "next"

import { LegalMarkdown } from "@/components/legal/legal-markdown"
import { ManduoLegalDocuments } from "@/components/legal/manduo-legal-documents"
import { portalLegalLabels } from "@/components/legal/portal-legal-kinds"
import { PageHeader } from "@/components/page-header"
import { api, type PortalLegalTexts } from "@/lib/api"
import { getPortalMe } from "@/lib/portal"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Rechtstexte" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null

  const legal = await optionalFeature(
    api<PortalLegalTexts>("/v1/portal/legal-texts")
  )

  return (
    <>
      <PageHeader icon={ScaleIcon} title="Rechtstexte" />
      {legal?.items.length ? (
        <section className="space-y-3" aria-labelledby="tenant-legal">
          <h2 id="tenant-legal" className="text-base font-semibold">
            {me.tenant}
          </h2>
          {Object.entries(portalLegalLabels).map(([kind, label]) => {
            const item = legal.items.find((item) => item.kind === kind)
            return item?.url ? (
              <a
                key={kind}
                id={kind}
                href={item.url}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-2 rounded-xl border bg-card p-4 text-sm font-medium hover:underline"
              >
                {label}
                <ExternalLinkIcon
                  aria-hidden
                  className="size-3.5 text-muted-foreground"
                />
                <NewTabHint />
              </a>
            ) : item ? (
              <details
                key={kind}
                id={kind}
                className="rounded-xl border bg-card p-4"
              >
                <summary className="cursor-pointer text-sm font-medium">
                  {label}
                </summary>
                <LegalMarkdown text={item.content} />
              </details>
            ) : null
          })}
        </section>
      ) : null}
      <ManduoLegalDocuments />
    </>
  )
}
