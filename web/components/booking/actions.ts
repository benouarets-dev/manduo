"use server"

import { revalidatePath } from "next/cache"

import { api, type BookingEventType } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

function parseMinutes(hhmm: string): number {
  const [h, m] = hhmm.split(":").map((n) => Number.parseInt(n, 10))
  if (!Number.isFinite(h) || !Number.isFinite(m)) return -1
  return h * 60 + m
}

type EventTypeRevision = Pick<
  BookingEventType,
  | "id"
  | "updatedAt"
  | "questions"
  | "color"
  | "outlookCalendarId"
  | "teamsMeeting"
>

const eventTextFields = [
  "slug",
  "title",
  "description",
  "locationType",
  "locationValue",
  "timezone",
  "timezoneMode",
]
const eventNumberDefaults = {
  durationMinutes: 30,
  bufferBeforeMinutes: 0,
  bufferAfterMinutes: 0,
  minNoticeMinutes: 60,
  maxAdvanceDays: 60,
  slotIntervalMinutes: 15,
}

export async function saveEventType(
  existing: EventTypeRevision | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const numbers = Object.keys(eventNumberDefaults)
  const values = read(form, [...eventTextFields, ...numbers])
  const flags = {
    requiresConfirmation: form.get("requiresConfirmation") === "on",
    createRequest: form.get("createRequest") === "on",
    active: existing === null || form.get("active") === "on",
  }
  // Ohne Kalenderauswahl im Formular (keine Kalender angebunden) bleibt die Zuordnung bestehen.
  const calendar = form.get("outlookCalendarId")
  const outlook =
    typeof calendar === "string"
      ? {
          outlookCalendarId: calendar === "none" ? null : calendar,
          teamsMeeting: form.get("teamsMeeting") === "on",
        }
      : {
          outlookCalendarId: existing?.outlookCalendarId ?? null,
          teamsMeeting: existing?.teamsMeeting ?? true,
        }
  // Mitarbeiter nur übernehmen, wenn das Formular die Auswahl enthält; sonst bleiben sie unverändert.
  const hostUserIds = form.has("hostsField")
    ? form.getAll("hostUserIds").map(String)
    : undefined
  if (hostUserIds) values.hostUserIds = hostUserIds.join(",")
  for (const [name, checked] of Object.entries(flags)) {
    values[name] = checked ? "on" : "off"
  }
  if (typeof calendar === "string") {
    values.outlookCalendarId = calendar
    values.teamsMeeting = outlook.teamsMeeting ? "on" : "off"
  }
  const body = {
    ...Object.fromEntries(eventTextFields.map((name) => [name, values[name]])),
    ...Object.fromEntries(
      Object.entries(eventNumberDefaults).map(([name, fallback]) => [
        name,
        values[name] ? Number(values[name]) : fallback,
      ])
    ),
    ...flags,
    ...outlook,
    hostUserIds,
    questions: existing?.questions,
    color: existing?.color,
  }
  return submit(values, () =>
    api(
      existing
        ? `/v1/booking/event-types/${encodeURIComponent(existing.id)}`
        : "/v1/booking/event-types",
      {
        method: existing ? "PUT" : "POST",
        headers: existing
          ? { "If-Match": `"${existing.updatedAt}"` }
          : undefined,
        body,
      }
    )
  )
}

export async function deleteEventType(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/booking/event-types/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

export async function setEventTypeFavorite(
  id: string,
  favorite: boolean
): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/booking/event-types/${encodeURIComponent(id)}/favorite`, {
      method: "PUT",
      body: { favorite },
    })
  )
}

export async function saveAvailability(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const items: { weekday: number; startMinute: number; endMinute: number }[] =
    []
  for (const weekday of [1, 2, 3, 4, 5, 6, 0]) {
    if (form.get(`day_${weekday}_on`) !== "on") continue
    const start = parseMinutes(
      String(form.get(`day_${weekday}_start`) ?? "09:00")
    )
    const end = parseMinutes(String(form.get(`day_${weekday}_end`) ?? "17:00"))
    if (start >= 0 && end > start) {
      items.push({ weekday, startMinute: start, endMinute: end })
    }
  }
  return submit({}, async () => {
    const res = await api("/v1/booking/availability", {
      method: "PUT",
      body: { items },
    })
    revalidatePath("/settings")
    revalidatePath("/bookings")
    return res
  })
}

export async function upsertOverride(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["date", "note"])
  return submit(values, async () => {
    const res = await api("/v1/booking/overrides", {
      method: "POST",
      body: {
        date: values.date,
        isUnavailable: true,
        note: values.note,
      },
    })
    revalidatePath("/settings")
    revalidatePath("/bookings")
    return res
  })
}

export async function deleteOverride(id: string): Promise<FormState> {
  return submit({}, async () => {
    const res = await api(`/v1/booking/overrides/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidatePath("/settings")
    revalidatePath("/bookings")
    return res
  })
}

export async function confirmBooking(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/bookings/${encodeURIComponent(id)}/confirm`, { method: "POST" })
  )
}

export async function cancelBooking(
  id: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["reason"])
  return submit(values, () =>
    api(`/v1/bookings/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
      body: { reason: values.reason },
    })
  )
}

export async function rotateBookingFeed(): Promise<
  FormState & { feedPath?: string }
> {
  let feedPath = ""
  const state = await submit({}, async () => {
    const res = await api<{ feedPath: string }>("/v1/booking/feed/rotate", {
      method: "POST",
    })
    feedPath = res.feedPath
    return res
  })
  return state.ok ? { ...state, feedPath } : state
}
