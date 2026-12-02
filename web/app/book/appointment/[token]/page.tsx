import Link from "next/link"
import { CalendarIcon, DownloadIcon } from "lucide-react"
import type { Metadata } from "next"

import { cancelGuestBooking, rescheduleGuestBooking } from "./actions"
import { ActionForm } from "@/components/action-form"
import {
  BookingBrandShell,
  type BookingBrandInfo,
} from "@/components/booking/booking-brand-shell"
import { TextField } from "@/components/field"
import { SelectMenuField } from "@/components/select-menu-field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  load,
  publicApi,
  type BookingSlot,
  type PublicBookingProfile,
  type PublicManagedBooking,
} from "@/lib/api"
import { formatBookingDateTime } from "@/lib/booking-time"

export const metadata: Metadata = { title: "Termin verwalten" }
export const dynamic = "force-dynamic"

export default async function Page({
  params,
}: PageProps<"/book/appointment/[token]">) {
  const { token } = await params
  const booking = await load(
    publicApi<PublicManagedBooking>(
      `/v1/public/booking/manage/${encodeURIComponent(token)}`
    )
  )
  const [profile, slotsRes] = await Promise.all([
    publicApi<PublicBookingProfile>(
      `/v1/public/booking/${encodeURIComponent(booking.tenantSlug)}`
    ).catch(() => null),
    booking.status !== "cancelled"
      ? publicApi<{ slots: BookingSlot[] }>(
          `/v1/public/booking/${encodeURIComponent(booking.tenantSlug)}/${encodeURIComponent(booking.eventSlug)}/slots?tz=${encodeURIComponent(booking.timezone || "Europe/Berlin")}`
        ).catch(() => ({ slots: [] as BookingSlot[] }))
      : Promise.resolve({ slots: [] as BookingSlot[] }),
  ])

  const timezone = booking.timezone || "Europe/Berlin"
  const brand: BookingBrandInfo = profile ?? {
    tenantSlug: booking.tenantSlug,
    tenantName: booking.tenantName,
  }

  return (
    <BookingBrandShell brand={brand} maxWidthClass="max-w-xl">
      <div className="rounded-2xl border border-border/80 bg-card p-8 shadow-sm">
        <div className="flex items-start justify-between gap-4">
          <div>
            <p className="text-sm text-muted-foreground">
              {booking.tenantName}
            </p>
            <h1 className="text-2xl font-semibold text-foreground">
              {booking.eventTitle}
            </h1>
            <p className="font-mono text-xs text-muted-foreground">
              {booking.number}
            </p>
          </div>
          <Badge
            variant={
              booking.status === "confirmed"
                ? "success"
                : booking.status === "pending"
                  ? "warning"
                  : "outline"
            }
          >
            {booking.status === "confirmed"
              ? "Bestätigt"
              : booking.status === "pending"
                ? "Ausstehend"
                : "Storniert"}
          </Badge>
        </div>

        <dl className="mt-6 space-y-3 rounded-xl border bg-muted/30 p-4 text-sm">
          <div className="flex justify-between gap-4">
            <dt className="text-muted-foreground">Zeitpunkt</dt>
            <dd className="font-medium">
              {formatBookingDateTime(booking.startsAt, timezone)}
            </dd>
          </div>
          <div className="flex justify-between gap-4">
            <dt className="text-muted-foreground">Gast</dt>
            <dd className="font-medium">
              {booking.guestName} ({booking.guestEmail})
            </dd>
          </div>
          {booking.location && (
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">Treffpunkt</dt>
              <dd className="font-medium">{booking.location}</dd>
            </div>
          )}
        </dl>

        <div className="mt-6 flex flex-wrap gap-3">
          {booking.status !== "cancelled" && (
            <Button
              className="text-primary-foreground!"
              nativeButton={false}
              render={
                <a href={`/book/appointment/${encodeURIComponent(token)}/ics`} />
              }
            >
              <DownloadIcon aria-hidden className="size-4" />
              Kalenderdatei (.ics)
            </Button>
          )}
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <Link
                href={`/book/${encodeURIComponent(booking.tenantSlug)}`}
              />
            }
          >
            <CalendarIcon aria-hidden className="size-4" />
            Neuen Termin buchen
          </Button>
        </div>

        {booking.status !== "cancelled" && slotsRes.slots.length > 0 && (
          <div className="mt-8 border-t pt-6">
            <h2 className="mb-3 text-base font-semibold text-foreground">
              Termin umbuchen
            </h2>
            <ActionForm
              action={rescheduleGuestBooking.bind(null, token)}
              submit="Auf neuen Zeitpunkt umbuchen"
            >
              <SelectMenuField
                name="startsAt"
                label="Neuer Zeitslot"
                defaultValue={slotsRes.slots[0]?.startsAt}
                options={slotsRes.slots
                  .slice(0, 60)
                  .map((slot) => [
                    slot.startsAt,
                    formatBookingDateTime(slot.startsAt, timezone),
                  ])}
              />
            </ActionForm>
          </div>
        )}

        {booking.status !== "cancelled" && (
          <div className="mt-8 border-t pt-6">
            <h2 className="mb-3 text-base font-semibold text-foreground">
              Termin stornieren
            </h2>
            <ActionForm
              action={cancelGuestBooking.bind(null, token)}
              submit="Termin verbindlich stornieren"
              variant="destructive"
              confirm="Möchtest du diesen Termin wirklich stornieren?"
            >
              <TextField
                name="reason"
                label="Grund (optional)"
                placeholder="z. B. Termin passt leider nicht mehr"
                maxLength={500}
              />
            </ActionForm>
          </div>
        )}
      </div>
    </BookingBrandShell>
  )
}
