import { notFound } from "next/navigation"
import type { Metadata } from "next"

import {
  BookingBrandShell,
  resolveBookingLogoSrc,
} from "@/components/booking/booking-brand-shell"
import { PublicBookingClient } from "@/components/booking/public-booking-client"
import {
  ApiError,
  load,
  publicApi,
  type BookingSlot,
  type PublicBookingProfile,
} from "@/lib/api"
import { bookingDateInTimezone } from "@/lib/booking-time"

export const metadata: Metadata = { title: "Termin auswählen" }
export const dynamic = "force-dynamic"

export default async function Page({
  params,
}: PageProps<"/book/[slug]/[eventSlug]">) {
  const { slug, eventSlug } = await params
  const path = `/v1/public/booking/${encodeURIComponent(slug)}`
  const profile = await load(publicApi<PublicBookingProfile>(path))
  const eventType = profile.eventTypes.find(
    (event) => event.slug === eventSlug.toLowerCase()
  )
  if (!eventType) notFound()

  const today = bookingDateInTimezone(new Date(), eventType.timezone)
  const month = today.slice(0, 7)
  const [year, monthNumber] = month.split("-").map(Number)
  const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate()
  const initialSlots =
    eventType.timezoneMode === "visitor"
      ? undefined
      : await load(
          publicApi<{ slots: BookingSlot[] }>(
            `${path}/${encodeURIComponent(eventType.slug)}/slots?from=${month}-01&to=${month}-${lastDay}`
          )
        ).then(
          (res) => res.slots,
          (error: unknown) => {
            // Ist der angebundene Kalender nicht erreichbar, lädt und meldet der Client erneut.
            if (error instanceof ApiError && error.problem.status === 503) {
              return undefined
            }
            throw error
          }
        )

  return (
    <BookingBrandShell brand={profile}>
      <PublicBookingClient
        brand={profile}
        logoSrc={resolveBookingLogoSrc(profile)}
        eventType={eventType}
        initialSlots={initialSlots}
        todayISO={today}
      />
    </BookingBrandShell>
  )
}
