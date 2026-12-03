import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import Link from "next/link"

import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import type { Booking, BookingEventType } from "@/lib/api"
import { cn } from "@/lib/utils"

const zone = "Europe/Berlin"
const hourHeight = 48
const parts = new Intl.DateTimeFormat("en-CA", {
  timeZone: zone,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
})
const weekdayLabel = new Intl.DateTimeFormat("de-DE", {
  weekday: "short",
  timeZone: "UTC",
})
const dateLabel = new Intl.DateTimeFormat("de-DE", {
  day: "numeric",
  timeZone: "UTC",
})
const rangeLabel = new Intl.DateTimeFormat("de-DE", {
  day: "numeric",
  month: "short",
  year: "numeric",
  timeZone: "UTC",
})
const timeLabel = new Intl.DateTimeFormat("de-DE", {
  hour: "2-digit",
  minute: "2-digit",
  timeZone: zone,
})

/** Datum und Uhrzeit in Berlin, z. B. { date: "2026-12-02", minute: 600 }. */
function berlin(at: Date) {
  const p = Object.fromEntries(
    parts.formatToParts(at).map((x) => [x.type, x.value])
  )
  return {
    date: `${p.year}-${p.month}-${p.day}`,
    minute: Number(p.hour) * 60 + Number(p.minute),
  }
}

/** Mitternacht eines Berliner Kalendertags als Zeitpunkt. */
function berlinMidnight(date: string) {
  const guess = Date.parse(`${date}T00:00:00Z`)
  const local = berlin(new Date(guess))
  const offset =
    Date.parse(`${local.date}T00:00:00Z`) + local.minute * 60_000 - guess
  return new Date(guess - offset)
}

function addDays(date: string, days: number) {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

/** Montag der Woche, in der `date` liegt. */
export function weekStart(date: string) {
  const weekday = (new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7
  return addDays(date, -weekday)
}

/** Zeitraum einer Woche für die Abfrage der Termine. */
export function weekRange(monday: string) {
  return {
    from: berlinMidnight(monday),
    to: berlinMidnight(addDays(monday, 7)),
  }
}

/** ISO-Kalenderwoche. */
function isoWeek(monday: string) {
  const d = new Date(`${monday}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + 3)
  const firstThursday = new Date(Date.UTC(d.getUTCFullYear(), 0, 4))
  return (
    1 +
    Math.round(
      ((d.getTime() - firstThursday.getTime()) / 86_400_000 -
        3 +
        ((firstThursday.getUTCDay() + 6) % 7)) /
        7
    )
  )
}

type Placed = {
  booking: Booking
  start: number
  end: number
  lane: number
  lanes: number
}

/** Verteilt sich überschneidende Termine eines Tages nebeneinander. */
function place(items: { booking: Booking; start: number; end: number }[]) {
  const sorted = [...items].sort((a, b) => a.start - b.start || b.end - a.end)
  const placed: Placed[] = []
  let group: Placed[] = []
  let groupEnd = -1
  const close = () => {
    const lanes = Math.max(1, ...group.map((p) => p.lane + 1))
    for (const p of group) p.lanes = lanes
    placed.push(...group)
    group = []
  }
  for (const item of sorted) {
    if (item.start >= groupEnd && group.length > 0) close()
    const taken = new Set(
      group.filter((p) => p.end > item.start).map((p) => p.lane)
    )
    let lane = 0
    while (taken.has(lane)) lane++
    group.push({ ...item, lane, lanes: 1 })
    groupEnd = Math.max(groupEnd, item.end)
  }
  if (group.length > 0) close()
  return placed
}

/** Wochenansicht aller Termine aller Terminarten, Zeiten in Europe/Berlin. */
export function WeekCalendar({
  monday,
  bookings,
  eventTypes,
  today,
  hrefFor,
}: {
  monday: string
  bookings: Booking[]
  eventTypes: BookingEventType[]
  /** Heutiges Datum in Berlin (YYYY-MM-DD). */
  today: string
  hrefFor: (monday: string) => string
}) {
  const days = Array.from({ length: 7 }, (_, i) => addDays(monday, i))
  const color = new Map(eventTypes.map((e) => [e.id, e.color]))
  const visible = bookings.filter((b) => b.status !== "cancelled")

  // Termine auf die Tage verteilen; über Mitternacht reichende werden je Tag abgeschnitten.
  const byDay = new Map<
    string,
    { booking: Booking; start: number; end: number }[]
  >(days.map((d) => [d, []]))
  for (const b of visible) {
    const start = berlin(new Date(b.startsAt))
    const end = berlin(new Date(b.endsAt))
    for (const day of days) {
      if (day < start.date || day > end.date) continue
      const from = day === start.date ? start.minute : 0
      const to = day === end.date ? end.minute : 1440
      if (to > from) byDay.get(day)!.push({ booking: b, start: from, end: to })
    }
  }

  // Sichtbarer Bereich: 7–19 Uhr, erweitert um frühere oder spätere Termine.
  const all = [...byDay.values()].flat()
  const firstHour = Math.min(7, ...all.map((i) => Math.floor(i.start / 60)))
  const lastHour = Math.max(19, ...all.map((i) => Math.ceil(i.end / 60)))
  const hours = Array.from(
    { length: lastHour - firstHour },
    (_, i) => firstHour + i
  )
  const top = (minute: number) => ((minute - firstHour * 60) / 60) * hourHeight
  const now = berlin(new Date())

  const nowVisible =
    days.includes(now.date) &&
    now.minute >= firstHour * 60 &&
    now.minute <= lastHour * 60
  const height = hours.length * hourHeight
  // Liegt eine volle Stunde dicht an der Uhrzeit der Jetzt-Linie, rückt ihre Beschriftung
  // so weit weg, dass beide lesbar bleiben.
  const labelGap = 16
  const labelTop = (h: number) => {
    const at = top(h * 60)
    if (!nowVisible) return at
    const distance = at - top(now.minute)
    if (Math.abs(distance) >= labelGap) return at
    return top(now.minute) + (distance < 0 ? -labelGap : labelGap)
  }

  return (
    <section aria-label="Wochenkalender" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="flex items-baseline gap-2 text-base font-semibold">
          {rangeLabel.format(new Date(`${monday}T00:00:00Z`))} –{" "}
          {rangeLabel.format(new Date(`${days[6]}T00:00:00Z`))}
          <span className="rounded-md bg-muted px-1.5 py-0.5 text-xs font-medium text-muted-foreground">
            KW {isoWeek(monday)}
          </span>
        </h2>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            nativeButton={false}
            render={<Link href={hrefFor(weekStart(today))} scroll={false} />}
          >
            Heute
          </Button>
          <ButtonGroup aria-label="Woche wechseln">
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Vorherige Woche"
              nativeButton={false}
              render={
                <Link href={hrefFor(addDays(monday, -7))} scroll={false} />
              }
            >
              <ChevronLeftIcon />
            </Button>
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Nächste Woche"
              nativeButton={false}
              render={
                <Link href={hrefFor(addDays(monday, 7))} scroll={false} />
              }
            >
              <ChevronRightIcon />
            </Button>
          </ButtonGroup>
        </div>
      </div>

      <div className="overflow-x-auto rounded-xl border bg-card">
        <div className="grid min-w-[760px] grid-cols-[3.5rem_repeat(7,minmax(0,1fr))]">
          <div className="border-b" />
          {days.map((day, i) => {
            const date = new Date(`${day}T00:00:00Z`)
            const isToday = day === today
            return (
              <div
                key={day}
                aria-current={isToday ? "date" : undefined}
                className={cn(
                  "flex flex-col items-center gap-0.5 border-b border-l py-2",
                  i >= 5 && "bg-muted/30"
                )}
              >
                <span
                  className={cn(
                    "text-[11px] font-medium tracking-wide uppercase",
                    isToday ? "text-primary" : "text-muted-foreground"
                  )}
                >
                  {weekdayLabel.format(date)}
                </span>
                <span
                  className={cn(
                    "flex size-7 items-center justify-center rounded-full text-sm font-semibold tabular-nums",
                    isToday && "bg-primary text-primary-foreground"
                  )}
                >
                  {dateLabel.format(date)}
                </span>
              </div>
            )
          })}

          {/* Zeitspalte: Beschriftung mittig auf der Stundenlinie, die erste entfällt. */}
          <div className="relative" style={{ height }}>
            {hours.slice(1).map((h) => (
              <span
                key={h}
                style={{ top: labelTop(h) }}
                className="absolute right-2 -translate-y-1/2 text-[11px] text-muted-foreground tabular-nums"
              >
                {String(h).padStart(2, "0")}:00
              </span>
            ))}
            {nowVisible && (
              <span
                style={{ top: top(now.minute) }}
                className="absolute right-0 z-10 -translate-y-1/2 rounded-l-full bg-destructive py-0.5 pr-1.5 pl-2 text-[11px] leading-none font-semibold text-white tabular-nums shadow-sm"
              >
                {String(Math.floor(now.minute / 60)).padStart(2, "0")}:
                {String(now.minute % 60).padStart(2, "0")}
              </span>
            )}
          </div>

          {days.map((day, i) => (
            <div
              key={day}
              className={cn(
                "relative border-l",
                i >= 5 && "bg-muted/30",
                day === today && "bg-primary/[0.04]"
              )}
              style={{ height }}
            >
              {hours.map((h) => (
                <div key={h}>
                  {h > firstHour && (
                    <div
                      style={{ top: (h - firstHour) * hourHeight }}
                      className="absolute inset-x-0 border-t border-border/70"
                    />
                  )}
                  <div
                    style={{ top: (h - firstHour + 0.5) * hourHeight }}
                    className="absolute inset-x-0 border-t border-dashed border-border/40"
                  />
                </div>
              ))}
              {/* Jetzt-Linie: kräftig am heutigen Tag, dezent über die übrige Woche. */}
              {nowVisible &&
                (day === now.date ? (
                  <div
                    aria-hidden
                    style={{ top: top(now.minute) }}
                    className="absolute inset-x-0 z-10 -translate-y-1/2 border-t-2 border-destructive"
                  >
                    <span className="absolute top-1/2 -left-[5px] size-2.5 -translate-y-1/2 rounded-full bg-destructive ring-2 ring-card" />
                  </div>
                ) : (
                  <div
                    aria-hidden
                    style={{ top: top(now.minute) }}
                    className="absolute inset-x-0 z-10 border-t border-destructive/35"
                  />
                ))}
              {place(byDay.get(day)!).map((p) => {
                const b = p.booking
                const accent = color.get(b.eventTypeId) ?? "#0052CC"
                const pending = b.status === "pending"
                const label = `${timeLabel.format(new Date(b.startsAt))}–${timeLabel.format(new Date(b.endsAt))}`
                return (
                  <div
                    key={`${b.id}-${day}`}
                    title={[
                      `${b.eventTitle} · ${label}`,
                      b.guestName,
                      b.hostName && `Mitarbeiter: ${b.hostName}`,
                      pending && "Wartet auf Bestätigung",
                    ]
                      .filter(Boolean)
                      .join("\n")}
                    style={{
                      top: top(p.start) + 1,
                      height: Math.max(
                        ((p.end - p.start) / 60) * hourHeight - 2,
                        18
                      ),
                      left: `calc(${(p.lane / p.lanes) * 100}% + 2px)`,
                      width: `calc(${100 / p.lanes}% - 4px)`,
                      borderColor: accent,
                      backgroundColor: `color-mix(in oklab, ${accent} 14%, var(--card))`,
                    }}
                    className={cn(
                      "absolute z-[5] overflow-hidden rounded-md border-l-[3px] px-1.5 py-1 text-[11px] leading-tight shadow-xs",
                      pending && "border-dashed opacity-80"
                    )}
                  >
                    <div className="truncate font-medium">{b.eventTitle}</div>
                    <div className="truncate text-muted-foreground tabular-nums">
                      {label}
                    </div>
                    <div className="truncate">{b.guestName}</div>
                    {b.hostName && (
                      <div className="truncate text-muted-foreground">
                        {b.hostName}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          ))}
        </div>
      </div>
      <p className="text-xs text-muted-foreground">
        Zeiten in Europe/Berlin. Gestrichelte Termine warten auf Bestätigung,
        stornierte werden nicht angezeigt.
      </p>
    </section>
  )
}
