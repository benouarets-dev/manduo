"use server"

import { headers } from "next/headers"

import { api } from "@/lib/api"
import { portalSlug } from "@/lib/hosts"
import { submit } from "@/lib/submit"

export type NotificationItem = {
  id: string
  kind: string
  title: string
  body: string
  href: string
  readAt: string | null
  createdAt: string
}

export type NotificationList = {
  items: NotificationItem[]
  unread: number
}

async function prefix() {
  return portalSlug((await headers()).get("host")) ? "/v1/portal" : "/v1"
}

export async function markAllNotificationsRead() {
  const base = await prefix()
  return submit({}, () =>
    api(`${base}/notifications/read-all`, { method: "POST" })
  )
}

export async function markNotificationRead(id: string) {
  const base = await prefix()
  return submit({}, () =>
    api(`${base}/notifications/${encodeURIComponent(id)}/read`, {
      method: "POST",
    })
  )
}

export async function deleteNotification(id: string) {
  const base = await prefix()
  return submit({}, () =>
    api(`${base}/notifications/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

export async function deleteAllNotifications() {
  const base = await prefix()
  return submit({}, () => api(`${base}/notifications`, { method: "DELETE" }))
}

export type NotificationPreference = {
  category: string
  inApp: boolean
  email: boolean
}

export async function listNotificationPreferences(): Promise<
  NotificationPreference[] | null
> {
  try {
    const res = await api<{ items: NotificationPreference[] }>(
      "/v1/notifications/preferences"
    )
    return res.items
  } catch {
    return null
  }
}

export async function saveNotificationPreferences(
  items: NotificationPreference[]
) {
  return submit({}, () =>
    api("/v1/notifications/preferences", { method: "PUT", body: { items } })
  )
}
