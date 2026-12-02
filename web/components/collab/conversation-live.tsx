"use client"

import { CheckCheckIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"

import { Badge } from "@/components/ui/badge"

import { markConversationRead } from "./actions"

type PresenceUser = {
  userId: string
  name: string
  side: "staff" | "customer"
}

type RealtimeEvent = {
  type: "message" | "read" | "presence"
  messageId?: string
  userId?: string
  name?: string
  side?: "staff" | "customer"
  lastReadMessageId?: string
  users?: PresenceUser[]
}

/**
 * Echtzeit-Verbindung (SSE) mit automatischer Wiederverbindung, Präsenzanzeige und Lesestatus.
 */
export function ConversationLive({
  scope,
  scopeId,
  staff,
  latestMessageId,
  latestOwnMessageId,
}: {
  scope: "ticket" | "project"
  scopeId: string
  staff: boolean
  latestMessageId?: string
  latestOwnMessageId?: string
}) {
  const router = useRouter()
  const [online, setOnline] = React.useState<PresenceUser[]>([])
  const [readByOther, setReadByOther] = React.useState(false)
  const [connected, setConnected] = React.useState(false)
  const lastSentRead = React.useRef<string | undefined>(undefined)

  const ownSide = staff ? "staff" : "customer"

  // Lesestatus senden, sobald neue Nachrichten sichtbar sind.
  React.useEffect(() => {
    if (!latestMessageId || lastSentRead.current === latestMessageId) return
    if (document.visibilityState === "hidden") return
    lastSentRead.current = latestMessageId
    void markConversationRead(scope, scopeId, latestMessageId)
  }, [scope, scopeId, latestMessageId])

  // SSE-Verbindung mit exponentiellem Backoff bei Abbruch.
  React.useEffect(() => {
    let closed = false
    let source: EventSource | null = null
    let retryTimer: ReturnType<typeof setTimeout> | null = null
    let attempt = 0

    const connect = () => {
      if (closed) return
      source = new EventSource(
        `/api/realtime/${scope}/${encodeURIComponent(scopeId)}`
      )
      source.onopen = () => {
        attempt = 0
        setConnected(true)
      }
      source.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data) as RealtimeEvent
          if (data.type === "message") {
            router.refresh()
          } else if (data.type === "presence" && Array.isArray(data.users)) {
            setOnline(data.users.filter((u) => u.side !== ownSide))
          } else if (
            data.type === "read" &&
            data.side &&
            data.side !== ownSide &&
            latestOwnMessageId &&
            data.lastReadMessageId === latestOwnMessageId
          ) {
            setReadByOther(true)
          }
        } catch {
          // Ungültiges Event ignorieren.
        }
      }
      source.onerror = () => {
        setConnected(false)
        source?.close()
        source = null
        if (closed) return
        const delay = Math.min(15_000, 1000 * 2 ** Math.min(attempt, 4))
        attempt++
        retryTimer = setTimeout(connect, delay)
      }
    }

    connect()
    return () => {
      closed = true
      if (retryTimer) clearTimeout(retryTimer)
      source?.close()
    }
  }, [scope, scopeId, ownSide, latestOwnMessageId, router])

  if (!connected && online.length === 0 && !readByOther) return null

  return (
    <div className="flex shrink-0 items-center justify-between gap-3 px-4 pt-4 text-xs text-muted-foreground sm:px-6 sm:pt-6">
      <div className="flex min-w-0 items-center gap-2">
        {connected && (
          <Badge variant="success">
            <span aria-hidden className="size-1.5 rounded-full bg-current" />
            Live
          </Badge>
        )}
        {online.length > 0 && (
          <span className="truncate">
            {online.map((u) => u.name || "Teilnehmer").join(", ")} online
          </span>
        )}
      </div>
      {readByOther && (
        <span className="inline-flex shrink-0 items-center gap-1 text-kumo-link">
          <CheckCheckIcon aria-hidden className="size-3.5" />
          Gelesen
        </span>
      )}
    </div>
  )
}
