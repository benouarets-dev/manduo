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
