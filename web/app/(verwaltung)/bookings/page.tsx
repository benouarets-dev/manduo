import { NewTabHint } from "@/components/new-tab-hint"
import Link from "next/link"
import {
  CalendarClockIcon,
  CalendarDaysIcon,
  CalendarIcon,
  DownloadIcon,
  ExternalLinkIcon,
  RefreshCwIcon,
  SlidersHorizontalIcon,
  StarIcon,
  Trash2Icon,
} from "lucide-react"
import type { Metadata } from "next"

import { ActionForm } from "@/components/action-form"
import {
  cancelBooking,
  confirmBooking,
  deleteEventType,
  setEventTypeFavorite,
} from "@/components/booking/actions"
import { BookingHeaderActions } from "@/components/booking/booking-header-actions"
import { EventTypeDialog } from "@/components/booking/event-type-dialog"
import {
  WeekCalendar,
  weekRange,
  weekStart,
} from "@/components/booking/week-calendar"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { TextField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { syncBookingToOutlook } from "@/components/settings/outlook-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type Booking,
  type BookingEventType,
  type Me,
  type Members,
  type OutlookOverview,
} from "@/lib/api"
import { formatDateTime, todayISO } from "@/lib/dates"
import { listSearch } from "@/lib/paging"
import { canWriteSales, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Termine" }

const statusMeta: Record<
  Booking["status"],
  { label: string; variant: "success" | "warning" | "outline" }
> = {
  confirmed: { label: "Bestätigt", variant: "success" },
  pending: { label: "Ausstehend", variant: "warning" },
  cancelled: { label: "Storniert", variant: "outline" },
}

export default async function Page({ searchParams }: PageProps<"/bookings">) {
  const query = await searchParams
  const bookingSearch = listSearch(query)
  const eventSearch = listSearch(query, "event-types").toLowerCase()
  const bookingsPath = bookingSearch
    ? `/v1/bookings?${new URLSearchParams({ search: bookingSearch })}`
    : "/v1/bookings"
  const today = todayISO()
  const week =
    typeof query.week === "string" && /^\d{4}-\d{2}-\d{2}$/.test(query.week)
      ? weekStart(query.week)
      : weekStart(today)
  const range = weekRange(week)
  const weekPath = `/v1/bookings?${new URLSearchParams({
    from: range.from.toISOString(),
    to: range.to.toISOString(),
  })}`
  const [me, bookings, weekBookings, eventTypes, outlook, members] =
    await Promise.all([
      api<Me>("/v1/me"),
      api<{ items: Booking[] }>(bookingsPath),
      api<{ items: Booking[] }>(weekPath),
      api<{ items: BookingEventType[] }>("/v1/booking/event-types"),
      optionalFeature(api<OutlookOverview>("/v1/integrations/outlook")),
      optionalFeature(api<Members>("/v1/members")),
    ])
  const memberName = new Map((members?.items ?? []).map((m) => [m.id, m.name]))
  const calendars = outlook?.calendars
  const calendarName = new Map(
    (calendars ?? []).map((c) => [c.id, c.displayName])
  )
  const matchingEventTypes = eventSearch
    ? eventTypes.items.filter((event) =>
        [event.title, event.description, event.slug]
          .join(" ")
          .toLowerCase()
          .includes(eventSearch)
      )
    : eventTypes.items
  const writable = canWriteSales(me)
  const tabs = ["calendar", "bookings", "event-types"]
  const tab = tabs.find((t) => t === query.tab) ?? "calendar"
  const weekHref = (monday: string) =>
    `/bookings?${new URLSearchParams({ tab: "calendar", week: monday })}`

  return (
    <>
      <PageHeader icon={CalendarIcon} title="Termine">
        {writable && (
          <Button
            variant="outline"
            nativeButton={false}
            render={<Link href="/settings?tab=booking-page" />}
          >
            <CalendarClockIcon aria-hidden className="size-4" />
            Verfügbarkeit &amp; Sperrtage
          </Button>
        )}
        <BookingHeaderActions
          tenantSlug={me.tenantSlug}
          writable={writable}
          calendars={calendars}
          members={members?.items}
        />
      </PageHeader>

      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="calendar">
            <CalendarDaysIcon aria-hidden className="size-4" />
            Kalender
          </TabsTrigger>
          <TabsTrigger value="bookings">
            <CalendarIcon aria-hidden className="size-4" />
            Buchungen ({bookings.items.length})
          </TabsTrigger>
          <TabsTrigger value="event-types">
            <SlidersHorizontalIcon aria-hidden className="size-4" />
            Terminarten ({matchingEventTypes.length})
          </TabsTrigger>
        </TabsList>

        <TabsContent value="calendar" className="w-full pt-4">
          <WeekCalendar
            monday={week}
            today={today}
            bookings={weekBookings.items}
            eventTypes={eventTypes.items}
            hrefFor={weekHref}
          />
        </TabsContent>

        <TabsContent value="bookings" className="w-full pt-4">
          <SettingsSection
            title="Gebuchte Termine"
            description="Eingehende Website- und Portal-Buchungen inklusive automatischer Kunden- und Anfrage-Verknüpfung."
          >
            <ListView>
              <ListToolbar list="bookings" />
              <DataTable
                columns={[
                  "Nummer",
                  "Terminart",
                  "Zeitpunkt",
                  "Gast",
                  "Mitarbeiter",
                  "Status",
                  "",
                ]}
                empty={
                  bookingSearch
                    ? "Keine passenden Buchungen gefunden."
                    : "Noch keine Terminbuchungen vorhanden."
                }
                rows={bookings.items.map((b) => {
                  const meta = statusMeta[b.status]
                  return [
                    <span key="n" className="font-mono text-xs font-medium">
                      {b.number}
                    </span>,
                    <div key="e" className="flex flex-col">
                      <span className="font-medium">{b.eventTitle}</span>
                      {b.teamsJoinUrl ? (
                        <a
                          href={b.teamsJoinUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="text-xs text-link hover:underline"
                        >
                          Teams-Besprechung
                          <NewTabHint />
                        </a>
                      ) : (
                        b.location && (
                          <span className="text-xs text-muted-foreground">
                            {b.location}
                          </span>
                        )
                      )}
                    </div>,
                    formatDateTime(b.startsAt),
                    <div key="g" className="flex flex-col">
                      <span className="font-medium">
                        {b.customerId ? (
                          <Link
                            href={`/customers/${b.customerId}`}
                            className="underline-offset-4 hover:underline"
                          >
                            {b.guestName}
                          </Link>
                        ) : (
                          b.guestName
                        )}
                      </span>
                      <span className="text-xs text-muted-foreground">
                        {b.guestEmail}
                        {b.guestCompany ? ` · ${b.guestCompany}` : ""}
                      </span>
                    </div>,
                    b.hostName || "–",
                    <div key="s" className="flex flex-col items-start gap-1">
                      <Badge variant={meta.variant}>{meta.label}</Badge>
                      {b.outlookSyncStatus === "failed" ? (
                        <Badge variant="destructive">Outlook-Fehler</Badge>
                      ) : (
                        b.outlookSyncStatus === "synced" && (
                          <Badge variant="outline">In Outlook</Badge>
                        )
                      )}
                      {b.outlookSyncError && (
                        <span className="max-w-64 text-xs text-muted-foreground">
                          {b.outlookSyncError}
                        </span>
                      )}
                    </div>,
                    <div
                      key="a"
                      className="flex items-center justify-end gap-2"
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        nativeButton={false}
                        render={<a href={`/bookings/${b.id}/ics`} />}
                      >
                        <DownloadIcon aria-hidden className="size-4" />
                        .ics
                      </Button>
                      {writable && b.outlookSyncStatus === "failed" && (
                        <ActionForm
                          action={syncBookingToOutlook.bind(null, b.id)}
                          submit="Erneut nach Outlook übertragen"
                          icon={<RefreshCwIcon aria-hidden />}
                        />
                      )}
                      {writable && b.status === "pending" && (
                        <ActionForm
                          action={confirmBooking.bind(null, b.id)}
                          submit="Bestätigen"
                          size="sm"
                        />
                      )}
                      {writable && b.status !== "cancelled" && (
                        <CreateDialog
                          compact
                          trigger="Stornieren"
                          title={`Termin ${b.number} stornieren`}
                          action={cancelBooking.bind(null, b.id)}
                          submit="Termin stornieren"
                          submitVariant="destructive"
                          outline
                        >
                          <TextField
                            name="reason"
                            label="Grund (optional)"
                            placeholder="z. B. Terminwunsch verschoben"
                            maxLength={500}
                          />
                        </CreateDialog>
                      )}
                    </div>,
                  ]
                })}
              />
            </ListView>
          </SettingsSection>
        </TabsContent>

        <TabsContent value="event-types" className="w-full pt-4">
          <SettingsSection
            title="Terminarten"
            description="Jede aktive Terminart erhält eine eigene öffentliche Buchungs-URL unter /book/<mandant>/<slug>."
          >
            <ListView>
              <ListToolbar list="bookingEventTypes" param="event-types" />
              <DataTable
                columns={[
                  "Terminart",
                  "Dauer / Puffer",
                  "Buchungslink",
                  "Status",
                  "",
                ]}
                empty={
                  eventSearch
                    ? "Keine passenden Terminarten gefunden."
                    : "Noch keine Terminarten angelegt."
                }
                rows={matchingEventTypes.map((ev) => [
                  <div key="t" className="flex flex-col">
                    <span className="font-medium">{ev.title}</span>
                    {ev.description && (
                      <span className="text-xs text-muted-foreground">
                        {ev.description}
                      </span>
                    )}
                    {(ev.hostUserIds?.length ?? 0) > 0 && (
                      <span className="text-xs text-muted-foreground">
                        Mitarbeiter:{" "}
                        {ev
                          .hostUserIds!.map(
                            (id) =>
                              memberName.get(id) ?? "Ehemaliger Mitarbeiter"
                          )
                          .join(", ")}
                      </span>
                    )}
                    {ev.outlookCalendarId && (
                      <span className="text-xs text-muted-foreground">
                        Outlook:{" "}
                        {calendarName.get(ev.outlookCalendarId) ?? "Kalender"}
                        {ev.teamsMeeting ? " · mit Teams" : ""}
                      </span>
                    )}
                  </div>,
                  `${ev.durationMinutes} Min (+${ev.bufferAfterMinutes} Min Puffer)`,
                  <a
                    key="l"
                    href={`/book/${me.tenantSlug}/${ev.slug}`}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-mono text-xs text-link hover:underline"
                  >
                    /book/{me.tenantSlug}/{ev.slug}
                    <ExternalLinkIcon aria-hidden className="size-3" />
                    <NewTabHint />
                  </a>,
                  <Badge key="s" variant={ev.active ? "success" : "outline"}>
                    {ev.active ? "Aktiv" : "Inaktiv"}
                  </Badge>,
                  writable ? (
                    <div key={ev.id} className="flex items-center gap-1">
                      <ActionForm
                        action={setEventTypeFavorite.bind(
                          null,
                          ev.id,
                          !ev.favorite
                        )}
                        submit={
                          ev.favorite
                            ? "Favorit entfernen"
                            : "Als Favorit markieren"
                        }
                        icon={
                          <StarIcon
                            aria-hidden
                            className={
                              ev.favorite
                                ? "fill-current text-primary"
                                : undefined
                            }
                          />
                        }
                      />
                      <EventTypeDialog
                        event={ev}
                        tenantSlug={me.tenantSlug}
                        calendars={calendars}
                        members={members?.items}
                      />
                      <ActionForm
                        action={deleteEventType.bind(null, ev.id)}
                        submit="Terminart löschen"
                        icon={<Trash2Icon aria-hidden />}
                        confirm="Die Terminart wird gelöscht (nur möglich ohne bestehende Buchungen)."
                      />
                    </div>
                  ) : null,
                ])}
              />
            </ListView>
          </SettingsSection>
        </TabsContent>
      </UrlTabs>
    </>
  )
}
