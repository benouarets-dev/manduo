import Link from "next/link"
import { ChevronRightIcon, ClipboardCheckIcon, ClockIcon } from "lucide-react"
import type { Metadata } from "next"

import {
  BookingBrandShell,
  BookingWebsiteIcon,
  resolveBookingLogoSrc,
  resolveBookingWebsiteHref,
} from "@/components/booking/booking-brand-shell"
import { Badge } from "@/components/ui/badge"
import { load, publicApi, type PublicBookingProfile } from "@/lib/api"
import { cn } from "@/lib/utils"

export const metadata: Metadata = { title: "Termin buchen" }
export const dynamic = "force-dynamic"

export default async function Page({ params }: PageProps<"/book/[slug]">) {
  const { slug } = await params
  const profile = await load(
    publicApi<PublicBookingProfile>(
      `/v1/public/booking/${encodeURIComponent(slug)}`
    )
  )

  const logoSrc = resolveBookingLogoSrc(profile)
  const websiteHref = resolveBookingWebsiteHref(profile)

  return (
    <BookingBrandShell brand={profile}>
      <h1 className="sr-only">Termin buchen</h1>
      {(logoSrc || websiteHref) && (
        <div className="flex flex-col items-center gap-3">
          {logoSrc && (
            /* eslint-disable-next-line @next/next/no-img-element */
            <img
              src={logoSrc}
              alt={profile.tenantName}
              className="block h-10 w-auto max-w-full object-contain sm:h-12"
            />
          )}
          {websiteHref && <BookingWebsiteIcon href={websiteHref} />}
        </div>
      )}
      {profile.eventTypes.length === 0 ? (
        <p className="rounded-xl border bg-card px-5 py-8 text-center text-sm text-muted-foreground">
          Aktuell sind keine öffentlichen Terminarten freigeschaltet.
        </p>
      ) : (
        <ul aria-label="Terminarten" className="grid gap-3 sm:grid-cols-2">
          {profile.eventTypes.map((event) => (
            <li
              key={event.id}
              className={cn("min-w-0", event.favorite && "col-span-full")}
            >
              <Link
                href={`/book/${encodeURIComponent(profile.tenantSlug)}/${encodeURIComponent(event.slug)}`}
                className={cn(
                  "group flex h-full items-center justify-between gap-4 rounded-xl border bg-card px-5 py-4 transition-colors hover:bg-primary/5 focus-visible:bg-primary/5 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring sm:px-6 sm:py-5",
                  event.favorite && "border-primary/30"
                )}
              >
                <div className="flex min-w-0 flex-col items-start gap-2">
                  <h2 className="text-base font-semibold wrap-anywhere">
                    {event.title}
                  </h2>
                  {event.description && (
                    <p className="text-sm leading-relaxed wrap-anywhere whitespace-pre-line text-muted-foreground">
                      {event.description}
                    </p>
                  )}
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge variant="secondary">
                      <ClockIcon aria-hidden />
                      {event.durationMinutes} Min.
                    </Badge>
                    {event.requiresConfirmation && (
                      <Badge variant="outline">
                        <ClipboardCheckIcon aria-hidden />
                        Erfordert Bestätigung
                      </Badge>
                    )}
                  </div>
                </div>
                <ChevronRightIcon
                  aria-hidden
                  className="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-primary"
                />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </BookingBrandShell>
  )
}
