import { NewTabHint } from "@/components/new-tab-hint"
import { ArrowLeftIcon, ExternalLinkIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { BookingBrandShell } from "@/components/booking/booking-brand-shell"
import { bookingLegalTexts } from "@/components/booking/booking-legal-footer"
import { LegalMarkdown } from "@/components/legal/legal-markdown"
import { portalLegalLabels } from "@/components/legal/portal-legal-kinds"
import { load, publicApi, type PublicBookingProfile } from "@/lib/api"

export const metadata: Metadata = { title: "Rechtstexte" }

export default async function Page({
  params,
}: PageProps<"/book/[slug]/legal/[kind]">) {
  const { slug, kind } = await params
  const legal = await bookingLegalTexts(slug)
  const item = legal?.items.find((item) => item.kind === kind)
  if (!item) notFound()

  const bookingPath = `/book/${encodeURIComponent(slug)}`
  const profile = await load(
    publicApi<PublicBookingProfile>(
      `/v1/public/booking/${encodeURIComponent(slug)}`
    )
  )

  return (
    <BookingBrandShell brand={profile} maxWidthClass="max-w-3xl">
      <Link
        href={bookingPath}
        className="inline-flex w-fit items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeftIcon aria-hidden className="size-4" />
        Alle Terminarten
      </Link>
      <article className="min-w-0 rounded-xl border bg-card p-6">
        <p className="text-sm text-muted-foreground">{profile.tenantName}</p>
        <h1 className="mt-1 text-2xl font-semibold">
          {portalLegalLabels[item.kind]}
        </h1>
        {item.url ? (
          <a
            href={item.url}
            target="_blank"
            rel="noreferrer"
            className="mt-4 inline-flex items-center gap-2 text-sm text-primary hover:underline"
          >
            Auf der Website öffnen
            <ExternalLinkIcon aria-hidden className="size-3.5" />
            <NewTabHint />
          </a>
        ) : (
          <LegalMarkdown text={item.content} />
        )}
      </article>
    </BookingBrandShell>
  )
}
