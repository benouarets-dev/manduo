"use client"

import Link from "next/link"
import {
  ArrowLeftIcon,
  CheckCircle2Icon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ClockIcon,
  DownloadIcon,
  GlobeIcon,
  MapPinIcon,
  PhoneIcon,
  VideoIcon,
} from "lucide-react"
import * as React from "react"

import { type BookingBrandInfo } from "@/components/booking/booking-brand-shell"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type {
  BookingEventType,
  BookingSlot,
  PublicBookingReceipt,
} from "@/lib/api"
import {
  bookingDateInTimezone,
  formatBookingDateTime,
} from "@/lib/booking-time"

const calendarUnavailableMessage =
  "Die freien Termine können gerade nicht geprüft werden. Bitte versuche es in ein paar Minuten erneut."

const WEEKDAYS_DE = ["Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"] as const

const monthFormatter = new Intl.DateTimeFormat("de-DE", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
})

const fullDayFormatter = new Intl.DateTimeFormat("de-DE", {
  weekday: "long",
  day: "numeric",
  month: "long",
  timeZone: "UTC",
})

const slotDayFormatter = new Intl.DateTimeFormat("de-DE", {
  weekday: "short",
  day: "numeric",
  month: "short",
  timeZone: "UTC",
})

function slotTimeLabel(label: string, twelveHour: boolean) {
  if (!twelveHour) return label
  const [hours, minutes] = label.split(":")
  const hour = Number(hours)
  return `${hour % 12 || 12}:${minutes} ${hour < 12 ? "AM" : "PM"}`
}

function parseMonthKey(key: string): { year: number; month: number } {
  const [y, m] = key.split("-").map(Number)
  return { year: y || new Date().getUTCFullYear(), month: m || 1 }
}

function formatMonthKey(year: number, month: number): string {
  return `${year}-${String(month).padStart(2, "0")}`
}

function shiftMonth(key: string, delta: number): string {
  const { year, month } = parseMonthKey(key)
  const d = new Date(Date.UTC(year, month - 1 + delta, 1))
  return formatMonthKey(d.getUTCFullYear(), d.getUTCMonth() + 1)
}

function monthBounds(key: string): {
  year: number
  month: number
  from: string
  to: string
  daysCount: number
  firstWeekdayOffset: number
} {
  const { year, month } = parseMonthKey(key)
  const daysCount = new Date(Date.UTC(year, month, 0)).getUTCDate()
  // Montag = 0 .. Sonntag = 6
  const firstWeekdayOffset =
    (new Date(Date.UTC(year, month - 1, 1)).getUTCDay() + 6) % 7
  return {
    year,
    month,
    from: `${key}-01`,
    to: `${key}-${String(daysCount).padStart(2, "0")}`,
    daysCount,
    firstWeekdayOffset,
  }
}

function dateISO(year: number, month: number, day: number): string {
  return `${year}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`
}

function maxBookableMonth(todayISO: string, maxAdvanceDays: number): string {
  const [y, m, d] = todayISO.split("-").map(Number)
  const end = new Date(Date.UTC(y, m - 1, d + Math.max(1, maxAdvanceDays)))
  return formatMonthKey(end.getUTCFullYear(), end.getUTCMonth() + 1)
}

const subscribeTimezone = () => () => {}
const browserTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone
const serverTimezone = () => null

function BookingOverviewLink({ slug }: { slug: string }) {
  return (
    <Link
      href={`/book/${encodeURIComponent(slug)}`}
      className="inline-flex w-fit items-center gap-1.5 rounded-sm text-xs font-medium text-muted-foreground transition-colors hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <ArrowLeftIcon aria-hidden className="size-3.5" />
      Alle Terminarten
    </Link>
  )
}

export function PublicBookingClient({
  brand,
  logoSrc,
  eventType,
  initialSlots,
  todayISO,
}: {
  brand: BookingBrandInfo
  logoSrc: string | null
  eventType: BookingEventType
  initialSlots?: BookingSlot[]
  todayISO: string
}) {
  const visitorTimezone = React.useSyncExternalStore(
    subscribeTimezone,
    browserTimezone,
    serverTimezone
  )
  const useVisitorTimezone = eventType.timezoneMode === "visitor"
  if (useVisitorTimezone && visitorTimezone === null) {
    return (
      <p
        role="status"
        className="rounded-xl border bg-card p-6 text-sm text-muted-foreground"
      >
        Zeitzone und verfügbare Termine werden geladen …
      </p>
    )
  }
  const timezone = (useVisitorTimezone && visitorTimezone) || eventType.timezone
  const today = useVisitorTimezone
    ? bookingDateInTimezone(new Date(), timezone)
    : todayISO

  return (
    <BookingCalendar
      key={`${eventType.id}/${timezone}`}
      brand={brand}
      logoSrc={logoSrc}
      eventType={eventType}
      initialSlots={initialSlots}
      todayISO={today}
      timezone={timezone}
    />
  )
}

function BookingCalendar({
  brand,
  logoSrc,
  eventType,
  initialSlots,
  todayISO,
  timezone,
}: {
  brand: BookingBrandInfo
  logoSrc: string | null
  eventType: BookingEventType
  initialSlots?: BookingSlot[]
  todayISO: string
  timezone: string
}) {
  const initialMonth = todayISO.slice(0, 7)
  const [slotsByMonth, setSlotsByMonth] = React.useState<
    Record<string, BookingSlot[]>
  >(() => (initialSlots ? { [initialMonth]: initialSlots } : {}))
  const [viewMonth, setViewMonth] = React.useState(initialMonth)
  const [loadingMonth, setLoadingMonth] = React.useState(!initialSlots?.length)
  // Der angebundene Kalender (z. B. Outlook) war nicht erreichbar; ohne Abgleich gibt es keine Zeiten.
  const [calendarUnavailable, setCalendarUnavailable] = React.useState(false)
  const [timeFormat, setTimeFormat] = React.useState("24")

  const minMonth = todayISO.slice(0, 7)
  const maxMonth = maxBookableMonth(todayISO, eventType.maxAdvanceDays || 60)

  const currentMonthSlots = React.useMemo(
    () => slotsByMonth[viewMonth] ?? [],
    [slotsByMonth, viewMonth]
  )

  const slotsByDate = React.useMemo(() => {
    const map = new Map<string, BookingSlot[]>()
    for (const s of currentMonthSlots) {
      const list = map.get(s.date) ?? []
      list.push(s)
      map.set(s.date, list)
    }
    return map
  }, [currentMonthSlots])

  const [selectedDate, setSelectedDate] = React.useState<string>(() => {
    const first = initialSlots?.[0]?.date ?? ""
    return first
  })
  const [selectedSlot, setSelectedSlot] = React.useState<BookingSlot | null>(
    null
  )
  const [guestName, setGuestName] = React.useState("")
  const [guestEmail, setGuestEmail] = React.useState("")
  const [guestCompany, setGuestCompany] = React.useState("")
  const [guestPhone, setGuestPhone] = React.useState("")
  const [notes, setNotes] = React.useState("")
  const [submitting, setSubmitting] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)
  const [receipt, setReceipt] = React.useState<PublicBookingReceipt | null>(
    null
  )

  const fetchRange = React.useCallback(
    async (from: string, to: string, signal?: AbortSignal) => {
      const query = new URLSearchParams({ from, to, tz: timezone })
      const res = await fetch(
        `/api/public/booking/${encodeURIComponent(brand.tenantSlug)}/${encodeURIComponent(eventType.slug)}/slots?${query}`,
        { cache: "no-store", signal }
      )
      if (!res.ok) {
        const problem = (await res.json().catch(() => null)) as {
          code?: string
        } | null
        setCalendarUnavailable(problem?.code === "calendar_unavailable")
        return []
      }
      setCalendarUnavailable(false)
      const data = (await res.json()) as { slots?: BookingSlot[] }
      return data.slots ?? []
    },
    [brand.tenantSlug, eventType.slug, timezone]
  )

  const fetchMonth = React.useCallback(
    (month: string, signal?: AbortSignal) => {
      const { from, to } = monthBounds(month)
      return fetchRange(from, to, signal)
    },
    [fetchRange]
  )

  // Beim Öffnen eines Tages die Verfügbarkeit frisch laden, etwa weil inzwischen gebucht wurde
  // oder im Outlook-Kalender ein Termin hinzukam.
  const [refreshedDate, setRefreshedDate] = React.useState("")
  React.useEffect(() => {
    if (!selectedDate) return
    const controller = new AbortController()
    const { signal } = controller

    async function refresh(date: string) {
      try {
        const fresh = await fetchRange(date, date, signal)
        if (signal.aborted) return
        const month = date.slice(0, 7)
        setSlotsByMonth((previous) => ({
          ...previous,
          [month]: [
            ...(previous[month] ?? []).filter((s) => s.date !== date),
            ...fresh.filter((s) => s.date === date),
          ].sort((a, b) => a.startsAt.localeCompare(b.startsAt)),
        }))
        // Ein inzwischen vergebener Zeitslot darf nicht ausgewählt bleiben.
        setSelectedSlot((slot) =>
          slot &&
          slot.date === date &&
          !fresh.some((s) => s.startsAt === slot.startsAt)
            ? null
            : slot
        )
      } catch {
        // Bei einem Fehler bleiben die zuletzt geladenen Zeiten stehen.
      } finally {
        if (!signal.aborted) setRefreshedDate(date)
      }
    }

    void refresh(selectedDate)
    return () => controller.abort()
  }, [selectedDate, fetchRange])
  const refreshing = selectedDate !== "" && refreshedDate !== selectedDate

  async function loadMonth(targetMonth: string) {
    setViewMonth(targetMonth)
    const cached = slotsByMonth[targetMonth]
    if (cached !== undefined) {
      setSelectedDate(cached[0]?.date ?? "")
      return
    }
    setLoadingMonth(true)
    try {
      const slots = await fetchMonth(targetMonth)
      setSlotsByMonth((previous) => ({ ...previous, [targetMonth]: slots }))
      setSelectedDate(slots[0]?.date ?? "")
    } catch {
      setSelectedDate("")
    } finally {
      setLoadingMonth(false)
    }
  }

  React.useEffect(() => {
    if (initialSlots?.length) return
    const controller = new AbortController()
    const { signal } = controller

    async function start() {
      try {
        const slots = initialSlots ?? (await fetchMonth(initialMonth, signal))
        if (signal.aborted) return
        setSlotsByMonth((previous) => ({ ...previous, [initialMonth]: slots }))
        if (slots.length > 0) {
          setSelectedDate(slots[0].date)
          return
        }
        const nextMonth = shiftMonth(initialMonth, 1)
        if (nextMonth > maxMonth) return
        const nextSlots = await fetchMonth(nextMonth, signal)
        if (signal.aborted) return
        setSlotsByMonth((previous) => ({ ...previous, [nextMonth]: nextSlots }))
        setViewMonth(nextMonth)
        setSelectedDate(nextSlots[0]?.date ?? "")
      } catch {
        // Month navigation can retry a failed request.
      } finally {
        if (!signal.aborted) setLoadingMonth(false)
      }
    }

    void start()
    return () => controller.abort()
  }, [fetchMonth, initialMonth, initialSlots, maxMonth])

  const daySlots = selectedDate ? (slotsByDate.get(selectedDate) ?? []) : []

  const bounds = monthBounds(viewMonth)
  const monthLabel = monthFormatter.format(
    new Date(Date.UTC(bounds.year, bounds.month - 1, 1))
  )
  const canPrevMonth = viewMonth > minMonth
  const canNextMonth = viewMonth < maxMonth

  async function handleBook(e: React.FormEvent) {
    e.preventDefault()
    if (!selectedSlot) return
    setSubmitting(true)
    setError(null)
    try {
      const res = await fetch(
        `/api/public/booking/${encodeURIComponent(brand.tenantSlug)}/${encodeURIComponent(eventType.slug)}/book`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            startsAt: selectedSlot.startsAt,
            timezone,
            guestName,
            guestEmail,
            guestCompany,
            guestPhone,
            notes,
          }),
        }
      )
      const data = await res.json()
      if (!res.ok) {
        if (data?.code === "slot_unavailable") {
          setError(
            "Dieser Zeitslot wurde gerade vergeben. Bitte wähle eine andere Uhrzeit."
          )
          setSlotsByMonth((prev) => ({
            ...prev,
            [viewMonth]: (prev[viewMonth] ?? []).filter(
              (s) => s.startsAt !== selectedSlot.startsAt
            ),
          }))
          setSelectedSlot(null)
        } else if (data?.code === "calendar_unavailable") {
          setError(calendarUnavailableMessage)
        } else {
          setError(
            "Buchung konnte nicht abgeschlossen werden. Bitte prüfe deine Angaben."
          )
        }
        return
      }
      setReceipt(data as PublicBookingReceipt)
    } catch {
      setError("Verbindungsfehler beim Buchen. Bitte versuche es erneut.")
    } finally {
      setSubmitting(false)
    }
  }

  if (receipt) {
    return (
      <div className="mx-auto w-full max-w-xl rounded-2xl border bg-card p-8 shadow-sm">
        <div className="flex flex-col items-center gap-3 text-center">
          <CheckCircle2Icon aria-hidden className="size-12 text-primary" />
          <h1 className="text-2xl font-semibold text-foreground">
            {receipt.status === "pending"
              ? "Terminanfrage eingegangen"
              : "Termin bestätigt"}
          </h1>
          <p className="text-sm text-muted-foreground">
            {receipt.eventTitle} mit {receipt.tenantName} ({receipt.number})
          </p>
        </div>

        <dl className="mt-6 space-y-3 rounded-xl border bg-muted/30 p-4 text-sm">
          <div className="flex justify-between gap-4">
            <dt className="text-muted-foreground">Zeitpunkt</dt>
            <dd className="font-medium">
              {formatBookingDateTime(
                receipt.startsAt,
                receipt.timezone || timezone
              )}
            </dd>
          </div>
          <div className="flex justify-between gap-4">
            <dt className="text-muted-foreground">Teilnehmer</dt>
            <dd className="font-medium">
              {receipt.guestName} ({receipt.guestEmail})
            </dd>
          </div>
          {receipt.location && (
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">Treffpunkt</dt>
              <dd className="font-medium">{receipt.location}</dd>
            </div>
          )}
        </dl>

        <div className="mt-6 flex flex-wrap justify-center gap-3">
          <Button
            className="text-primary-foreground!"
            nativeButton={false}
            render={
              <a
                href={`/book/appointment/${encodeURIComponent(receipt.manageToken)}/ics`}
              />
            }
          >
            <DownloadIcon aria-hidden className="size-4" />
            In Kalender speichern (.ics)
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <Link
                href={`/book/appointment/${encodeURIComponent(receipt.manageToken)}`}
              />
            }
          >
            Termin verwalten / stornieren
          </Button>
        </div>
        <div className="mt-4 flex justify-center">
          <BookingOverviewLink slug={brand.tenantSlug} />
        </div>
      </div>
    )
  }

  return (
    <div className="grid overflow-hidden rounded-xl border bg-card shadow-xs lg:grid-cols-[minmax(13.5rem,0.95fr)_minmax(0,3fr)]">
      <aside
        aria-label="Termindetails"
        className="flex min-w-0 flex-col gap-3 border-b bg-muted/35 p-5 sm:p-6 lg:border-r lg:border-b-0"
      >
        {logoSrc ? (
          /* eslint-disable-next-line @next/next/no-img-element */
          <img
            src={logoSrc}
            alt={brand.tenantName}
            className="my-1 h-9 w-auto max-w-full self-start object-contain object-left"
          />
        ) : (
          <div className="flex items-center gap-2">
            <span aria-hidden className="size-2.5 rounded-full bg-primary" />
            <span className="text-xs font-medium text-muted-foreground">
              {brand.tenantName}
            </span>
          </div>
        )}
        <h1 className="text-xl font-semibold tracking-tight wrap-anywhere text-foreground">
          {eventType.title}
        </h1>
        {eventType.description && (
          <p className="text-sm leading-relaxed wrap-anywhere whitespace-pre-line text-muted-foreground">
            {eventType.description}
          </p>
        )}
        <div className="mt-2 flex flex-col gap-2.5 text-sm text-muted-foreground">
          <div className="flex items-center gap-2">
            <ClockIcon aria-hidden className="size-4 shrink-0" />
            <span>{eventType.durationMinutes} Minuten</span>
          </div>
          <div className="flex items-center gap-2">
            {eventType.locationType === "video" ? (
              <VideoIcon aria-hidden className="size-4 shrink-0" />
            ) : eventType.locationType === "phone" ? (
              <PhoneIcon aria-hidden className="size-4 shrink-0" />
            ) : (
              <MapPinIcon aria-hidden className="size-4 shrink-0" />
            )}
            <span>
              {eventType.locationValue ||
                (eventType.locationType === "video"
                  ? "Videokonferenz"
                  : eventType.locationType === "phone"
                    ? "Telefonat"
                    : "Vor Ort")}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <GlobeIcon aria-hidden className="size-4 shrink-0" />
            <span>{timezone}</span>
          </div>
        </div>
        {eventType.requiresConfirmation && (
          <Badge variant="outline" className="w-fit">
            Erfordert Bestätigung
          </Badge>
        )}
        <div className="mt-auto pt-2">
          <BookingOverviewLink slug={brand.tenantSlug} />
        </div>
      </aside>

      <div className="min-w-0">
        {selectedSlot ? (
          <form
            onSubmit={handleBook}
            className="flex flex-col gap-4 p-5 sm:p-6"
          >
            <div className="flex items-center justify-between gap-2 border-b pb-3">
              <div>
                <h2 className="font-semibold text-foreground">Deine Angaben</h2>
                <p className="text-sm text-muted-foreground">
                  {fullDayFormatter.format(
                    new Date(`${selectedSlot.date}T12:00:00Z`)
                  )}{" "}
                  · {slotTimeLabel(selectedSlot.label, timeFormat === "12")}
                  {timeFormat === "24" && " Uhr"} ({eventType.durationMinutes}{" "}
                  Min)
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setSelectedSlot(null)}
              >
                Zeit ändern
              </Button>
            </div>

            {error && (
              <div
                role="alert"
                className="rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
              >
                {error}
              </div>
            )}

            <div className="grid gap-4 md:grid-cols-2">
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                Name *
                <Input
                  required
                  autoComplete="name"
                  value={guestName}
                  onChange={(e) => setGuestName(e.target.value)}
                  placeholder="Vor- und Nachname"
                />
              </label>
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                E-Mail-Adresse *
                <Input
                  type="email"
                  required
                  autoComplete="email"
                  value={guestEmail}
                  onChange={(e) => setGuestEmail(e.target.value)}
                  placeholder="name@unternehmen.de"
                />
              </label>
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                Unternehmen (optional)
                <Input
                  autoComplete="organization"
                  value={guestCompany}
                  onChange={(e) => setGuestCompany(e.target.value)}
                  placeholder="Firma GmbH"
                />
              </label>
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                Telefon (optional)
                <Input
                  type="tel"
                  autoComplete="tel"
                  value={guestPhone}
                  onChange={(e) => setGuestPhone(e.target.value)}
                  placeholder="+49 …"
                />
              </label>
            </div>

            <label className="flex flex-col gap-1.5 text-sm font-medium">
              Worum geht es? (optional)
              <Textarea
                rows={3}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Kurze Infos zum Anliegen oder Projekt"
              />
            </label>

            <div className="flex justify-end gap-2 pt-2">
              <Button
                type="submit"
                disabled={submitting}
                aria-busy={submitting}
                className="text-primary-foreground!"
              >
                {submitting ? "Wird gebucht …" : "Termin verbindlich buchen"}
              </Button>
            </div>
          </form>
        ) : (
          <div className="grid min-w-0 md:grid-cols-[minmax(0,1.8fr)_minmax(12rem,1fr)]">
            <section
              aria-label="Datum auswählen"
              className="min-w-0 p-5 sm:p-6"
            >
              <div className="mb-4 flex items-center justify-between gap-2">
                <h2 className="text-base font-semibold text-foreground">
                  {monthLabel}
                </h2>
                <div className="flex items-center gap-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    disabled={!canPrevMonth || loadingMonth}
                    aria-label="Vorheriger Monat"
                    onClick={() => void loadMonth(shiftMonth(viewMonth, -1))}
                  >
                    <ChevronLeftIcon className="size-4" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    disabled={!canNextMonth || loadingMonth}
                    aria-label="Nächster Monat"
                    onClick={() => void loadMonth(shiftMonth(viewMonth, 1))}
                  >
                    <ChevronRightIcon className="size-4" />
                  </Button>
                </div>
              </div>

              {calendarUnavailable && (
                <div
                  role="alert"
                  className="mb-3 rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
                >
                  {calendarUnavailableMessage}
                </div>
              )}

              <div className="grid grid-cols-7 gap-1 text-center text-xs font-medium text-muted-foreground">
                {WEEKDAYS_DE.map((wd) => (
                  <div key={wd} className="py-1.5">
                    {wd}
                  </div>
                ))}
              </div>

              <div className="relative mt-1 grid grid-cols-7 gap-1">
                {loadingMonth && (
                  <div className="absolute inset-0 z-10 flex items-center justify-center rounded-lg bg-card/70 backdrop-blur-[1px]">
                    <Spinner className="size-5 text-primary" />
                  </div>
                )}

                {Array.from({ length: bounds.firstWeekdayOffset }).map(
                  (_, idx) => (
                    <div key={`pad-${idx}`} aria-hidden />
                  )
                )}

                {Array.from({ length: bounds.daysCount }).map((_, idx) => {
                  const day = idx + 1
                  const iso = dateISO(bounds.year, bounds.month, day)
                  const available = slotsByDate.has(iso)
                  const active = iso === selectedDate
                  const isToday = iso === todayISO
                  return (
                    <button
                      key={iso}
                      type="button"
                      disabled={!available}
                      aria-pressed={active}
                      aria-label={fullDayFormatter.format(
                        new Date(`${iso}T12:00:00Z`)
                      )}
                      onClick={() => setSelectedDate(iso)}
                      className={`relative flex aspect-[1.15] max-h-14 min-h-8 items-center justify-center rounded-md text-sm tabular-nums transition-colors focus-visible:outline-2 focus-visible:outline-ring ${
                        active
                          ? "bg-primary font-semibold text-primary-foreground shadow-xs"
                          : available
                            ? "bg-primary/10 font-medium text-foreground hover:bg-primary/20 dark:bg-primary/20 dark:hover:bg-primary/30"
                            : "cursor-not-allowed text-muted-foreground/45"
                      }`}
                    >
                      <span>{day}</span>
                      {isToday && (
                        <span
                          aria-hidden
                          className={`absolute bottom-1 size-1 rounded-full ${
                            active ? "bg-primary-foreground" : "bg-primary"
                          }`}
                        />
                      )}
                    </button>
                  )
                })}
              </div>
            </section>

            <section
              aria-label="Uhrzeit auswählen"
              className="min-w-0 border-t bg-muted/15 p-5 sm:p-6 md:border-t-0 md:border-l"
            >
              <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-sm font-semibold text-foreground">
                  {selectedDate
                    ? slotDayFormatter.format(
                        new Date(`${selectedDate}T12:00:00Z`)
                      )
                    : "Uhrzeit wählen"}
                </h2>
                <ToggleGroup
                  aria-label="Uhrzeitformat"
                  variant="outline"
                  size="sm"
                  spacing={0}
                  value={[timeFormat]}
                  onValueChange={(values) => {
                    const next = values[0]
                    if (next === "12" || next === "24") setTimeFormat(next)
                  }}
                >
                  <ToggleGroupItem value="12">12 Std.</ToggleGroupItem>
                  <ToggleGroupItem value="24">24 Std.</ToggleGroupItem>
                </ToggleGroup>
              </div>
              {error && (
                <p role="alert" className="mb-3 text-sm text-destructive">
                  {error}
                </p>
              )}

              {daySlots.length === 0 ? (
                <p className="py-6 text-sm text-muted-foreground">
                  {loadingMonth || refreshing
                    ? "Verfügbare Zeiten werden geladen …"
                    : "Für diesen Tag sind keine Termine verfügbar. Wähle einen markierten Tag im Kalender."}
                </p>
              ) : (
                <div
                  aria-busy={refreshing}
                  className={`grid max-h-[25rem] grid-cols-2 gap-2 overflow-y-auto px-1 py-1 transition-opacity md:grid-cols-1 ${
                    refreshing ? "pointer-events-none opacity-50" : ""
                  }`}
                >
                  {daySlots.map((slot) => (
                    <Button
                      key={slot.startsAt}
                      type="button"
                      variant="outline"
                      className="w-full justify-center bg-card tabular-nums hover:bg-primary/10 hover:ring-primary/40"
                      onClick={() => {
                        setError(null)
                        setSelectedSlot(slot)
                      }}
                    >
                      {slotTimeLabel(slot.label, timeFormat === "12")}
                    </Button>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}
      </div>
    </div>
  )
}
