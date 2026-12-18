import Link from "next/link"
import { cache } from "react"

import { portalLegalLabels } from "@/components/legal/portal-legal-kinds"
import {
  publicApi,
  type PortalLegalText,
  type PortalLegalTexts,
} from "@/lib/api"
import { optionalFeature } from "@/lib/roles"
import { NewTabHint } from "@/components/new-tab-hint"

export const bookingLegalTexts = cache((slug: string) =>
  optionalFeature(
    publicApi<PortalLegalTexts>(
      `/v1/public/booking/legal-texts/${encodeURIComponent(slug)}`
    )
  )
)

const kinds: PortalLegalText["kind"][] = ["imprint", "privacy", "terms"]
const manduoLinks: Record<PortalLegalText["kind"], string> = {
  imprint: "/legal#impressum",
  privacy: "/legal#datenschutz-manduo",
  terms: "/legal#agb",
}
const linkClass = "hover:text-foreground hover:underline underline-offset-4"

export async function BookingLegalFooter({
  tenantSlug,
}: {
  tenantSlug: string
}) {
  const legal = await bookingLegalTexts(tenantSlug)

  return (
    <footer className="flex flex-wrap items-start justify-center gap-x-8 gap-y-3 text-xs text-muted-foreground">
      {!!legal?.items.length && (
        <nav
          aria-label="Rechtstexte der Firma"
          className="flex flex-wrap justify-center gap-x-3 gap-y-1.5"
        >
          <span className="font-medium text-foreground">Firma</span>
          {kinds.map((kind) => {
            const item = legal.items.find((item) => item.kind === kind)
            if (!item) return null
            return item.url ? (
              <a
                key={kind}
                href={item.url}
                target="_blank"
                rel="noreferrer"
                className={linkClass}
              >
                {portalLegalLabels[kind]}
                <NewTabHint />
              </a>
            ) : (
              <Link
                key={kind}
                href={`/book/${encodeURIComponent(tenantSlug)}/legal/${kind}`}
                className={linkClass}
              >
                {portalLegalLabels[kind]}
              </Link>
            )
          })}
        </nav>
      )}
      <nav
        aria-label="Rechtstexte von Manduo"
        className="flex flex-wrap justify-center gap-x-3 gap-y-1.5"
      >
        <span className="font-medium text-foreground">Manduo</span>
        {kinds.map((kind) => (
          <Link key={kind} href={manduoLinks[kind]} className={linkClass}>
            {portalLegalLabels[kind]}
          </Link>
        ))}
      </nav>
    </footer>
  )
}
