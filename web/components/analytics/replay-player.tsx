"use client"

import {
  MousePointerClickIcon,
  PauseIcon,
  PlayIcon,
  RotateCcwIcon,
  ShieldCheckIcon,
} from "lucide-react"
import { useEffect, useMemo, useState } from "react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  AnalyticsReplayDetail,
  AnalyticsReplayEvent,
  AnalyticsReplaySummary,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

function formatDuration(ms: number) {
  const totalSec = Math.max(0, Math.round(ms / 1000))
  const min = Math.floor(totalSec / 60)
  const sec = totalSec % 60
  return `${String(min).padStart(2, "0")}:${String(sec).padStart(2, "0")}`
}

const eventTypeLabels: Record<string, string> = {
  navigate: "Seitenaufruf",
  click: "Klick",
  scroll: "Scroll",
  move: "Mausbewegung",
  resize: "Viewport",
}

export function ReplayPlayer({
  siteId,
  replays,
}: {
  siteId: string
  replays: AnalyticsReplaySummary[]
}) {
  const [selectedId, setSelectedId] = useState<string>(replays[0]?.id ?? "")
  const [loaded, setLoaded] = useState<{
    id: string
    detail: AnalyticsReplayDetail | null
    error: string | null
  }>({ id: "", detail: null, error: null })

  const [playing, setPlaying] = useState(false)
  const [speed, setSpeed] = useState<1 | 2 | 4>(1)
  const [currentMs, setCurrentMs] = useState(0)

  const loading = Boolean(selectedId) && loaded.id !== selectedId
  const detail = loaded.id === selectedId ? loaded.detail : null
  const error = loaded.id === selectedId ? loaded.error : null

  useEffect(() => {
    if (!selectedId) return
    let cancelled = false
    fetch(
      `/analytics/replays/${encodeURIComponent(siteId)}/${encodeURIComponent(selectedId)}`
    )
      .then(async (res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        return (await res.json()) as AnalyticsReplayDetail
      })
      .then((data) => {
        if (!cancelled) setLoaded({ id: selectedId, detail: data, error: null })
      })
      .catch(() => {
        if (!cancelled)
          setLoaded({
            id: selectedId,
            detail: null,
            error: "Replay-Daten konnten nicht geladen werden.",
          })
      })
    return () => {
      cancelled = true
    }
  }, [siteId, selectedId])

  const selectReplay = (id: string) => {
    setSelectedId(id)
    setPlaying(false)
    setCurrentMs(0)
  }

  const maxDurationMs = useMemo(() => {
    if (!detail) return 0
    const lastT = detail.events.reduce((max, ev) => Math.max(max, ev.t), 0)
    return Math.max(detail.durationMs || 0, lastT, 1000)
  }, [detail])

  useEffect(() => {
    if (!playing || !detail) return
    let lastTick = performance.now()
    let frameId = 0
    const step = (now: number) => {
      const delta = (now - lastTick) * speed
      lastTick = now
      setCurrentMs((prev) => {
        const next = prev + delta
        if (next >= maxDurationMs) {
          setPlaying(false)
          return maxDurationMs
        }
        return next
      })
      frameId = requestAnimationFrame(step)
    }
    frameId = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frameId)
  }, [playing, speed, detail, maxDurationMs])

  const playbackState = useMemo(() => {
    const events: AnalyticsReplayEvent[] = detail?.events ?? []
    let cursorX = (detail?.viewportWidth || 1280) / 2
    let cursorY = (detail?.viewportHeight || 720) / 2
    let scrollY = 0
    let path = detail?.entryPath || "/"
    let activeIndex = -1
    const recentClicks: { x: number; y: number; key: string }[] = []

    for (let i = 0; i < events.length; i++) {
      const ev = events[i]
      if (ev.t > currentMs) break
      activeIndex = i
      if (ev.path) path = ev.path
      if (typeof ev.x === "number" && ev.x > 0) cursorX = ev.x
      if (typeof ev.y === "number" && ev.y > 0) cursorY = ev.y
      if (typeof ev.scrollY === "number" && ev.type === "scroll") {
        scrollY = ev.scrollY
      }
      if (ev.type === "click" && currentMs - ev.t <= 900) {
        recentClicks.push({
          x: ev.x ?? cursorX,
          y: ev.y ?? cursorY,
          key: `${i}-${ev.t}`,
        })
      }
    }

    const vw = Math.max(detail?.viewportWidth || 1280, 320)
    const vh = Math.max(detail?.viewportHeight || 720, 320)
    const xPct = Math.min(100, Math.max(0, (cursorX / vw) * 100))
    const yPct = Math.min(100, Math.max(0, (cursorY / vh) * 100))
    return { path, scrollY, xPct, yPct, activeIndex, recentClicks, vw, vh }
  }, [detail, currentMs])

  if (replays.length === 0) {
    return (
      <div className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
        Noch keine Session Replays aufgezeichnet. Aktiviere Session Replays in
        den Website-Einstellungen und hole über das Cookie-Banner die
        Einwilligung ein.
      </div>
    )
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
      <div className="flex flex-col gap-2">
        <h3 className="text-sm font-medium text-muted-foreground">
          Aufgezeichnete Sessions ({replays.length})
        </h3>
        <div className="flex max-h-[540px] flex-col gap-2 overflow-y-auto pr-1">
          {replays.map((item) => {
            const active = item.id === selectedId
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => selectReplay(item.id)}
                className={`flex flex-col gap-1 rounded-lg border p-3 text-left transition-colors ${
                  active
                    ? "border-primary bg-primary/5"
                    : "bg-card hover:bg-muted/50"
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs font-medium">
                    {item.entryPath || "/"}
                  </span>
                  <Badge variant="outline" className="shrink-0 text-[11px]">
                    {formatDuration(item.durationMs)}
                  </Badge>
                </div>
                <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <span>{item.deviceType}</span>
                  <span>·</span>
                  <span>{item.browser}</span>
                  <span>·</span>
                  <span>{item.eventCount} Events</span>
                </div>
                <div className="text-[11px] text-muted-foreground">
                  {formatDateTime(item.startedAt)}
                </div>
              </button>
            )
          })}
        </div>
      </div>

      <div className="flex flex-col gap-4 rounded-xl border bg-card p-4">
        {loading && (
          <div className="py-12 text-center text-sm text-muted-foreground">
            Lade Session-Replay …
          </div>
        )}
        {error && (
          <div className="py-8 text-center text-sm text-destructive">
            {error}
          </div>
        )}
        {!loading && !error && detail && (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-3">
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary" className="font-mono text-xs">
                  {playbackState.path}
                </Badge>
                <span className="text-xs text-muted-foreground">
                  {playbackState.vw}×{playbackState.vh}px · {detail.deviceType}{" "}
                  · {detail.browser}
                </span>
              </div>
              <Badge variant="outline" className="gap-1 text-xs">
                <ShieldCheckIcon aria-hidden className="size-3.5" />
                DSGVO: Formular-Eingaben maskiert
              </Badge>
            </div>

            {/* Virtueller Viewport */}
            <div className="relative aspect-[16/10] w-full overflow-hidden rounded-md border bg-muted/30">
              {/* Browser-Adressleiste */}
              <div className="flex items-center justify-between border-b bg-muted/70 px-3 py-1.5 text-[11px] text-muted-foreground">
                <span className="truncate font-mono">{playbackState.path}</span>
                <span>Scroll Y: {playbackState.scrollY}px</span>
              </div>

              {/* Raster-Hintergrund */}
              <div
                className="relative h-[calc(100%-28px)] w-full"
                style={{
                  backgroundImage:
                    "radial-gradient(circle, color-mix(in oklab, currentColor 14%, transparent) 1px, transparent 1px)",
                  backgroundSize: "24px 24px",
                  backgroundPositionY: `${-(playbackState.scrollY % 24)}px`,
                }}
              >
                {/* Klick-Markierungen */}
                {playbackState.recentClicks.map((click) => (
                  <span
                    key={click.key}
                    aria-hidden
                    className="pointer-events-none absolute size-8 -translate-x-1/2 -translate-y-1/2 animate-ping rounded-full border-2 border-primary bg-primary/20"
                    style={{
                      left: `${Math.min(100, Math.max(0, (click.x / playbackState.vw) * 100))}%`,
                      top: `${Math.min(100, Math.max(0, (click.y / playbackState.vh) * 100))}%`,
                    }}
                  />
                ))}

                {/* Mauszeiger */}
                <div
                  aria-hidden
                  className="pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 transition-all duration-100"
                  style={{
                    left: `${playbackState.xPct}%`,
                    top: `${playbackState.yPct}%`,
                  }}
                >
                  <div className="size-3.5 rounded-full border-2 border-background bg-primary shadow-md" />
                </div>
              </div>
            </div>

            {/* Steuerung & Zeitleiste */}
            <div className="flex flex-wrap items-center gap-3">
              <Button
                type="button"
                size="sm"
                onClick={() => {
                  if (currentMs >= maxDurationMs) setCurrentMs(0)
                  setPlaying((p) => !p)
                }}
              >
                {playing ? (
                  <>
                    <PauseIcon aria-hidden className="size-4" />
                    Pause
                  </>
                ) : (
                  <>
                    <PlayIcon aria-hidden className="size-4" />
                    Abspielen
                  </>
                )}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => {
                  setPlaying(false)
                  setCurrentMs(0)
                }}
                aria-label="Zurückspulen"
              >
                <RotateCcwIcon aria-hidden className="size-4" />
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => setSpeed((s) => (s === 1 ? 2 : s === 2 ? 4 : 1))}
              >
                {speed}×
              </Button>
              <input
                type="range"
                aria-label="Replay-Zeitleiste"
                min={0}
                max={maxDurationMs}
                value={Math.min(currentMs, maxDurationMs)}
                onChange={(e) => {
                  setPlaying(false)
                  setCurrentMs(Number(e.target.value))
                }}
                className="h-2 flex-1 accent-primary"
              />
              <span className="font-mono text-xs text-muted-foreground tabular-nums">
                {formatDuration(currentMs)} / {formatDuration(maxDurationMs)}
              </span>
            </div>

            {/* Ereignisprotokoll */}
            <div className="max-h-48 overflow-y-auto rounded-md border">
              <ul className="divide-y text-xs">
                {detail.events.map((ev, idx) => {
                  const isCurrent = idx === playbackState.activeIndex
                  return (
                    <li
                      key={`${idx}-${ev.t}`}
                      className={`flex items-center justify-between gap-2 px-3 py-1.5 ${
                        isCurrent ? "bg-primary/10 font-medium" : ""
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => {
                          setPlaying(false)
                          setCurrentMs(ev.t)
                        }}
                        className="flex flex-1 items-center gap-2 text-left"
                      >
                        <span className="font-mono text-muted-foreground tabular-nums">
                          {formatDuration(ev.t)}
                        </span>
                        <Badge variant="outline" className="text-[10px]">
                          {ev.type === "click" && (
                            <MousePointerClickIcon
                              aria-hidden
                              className="mr-1 size-3"
                            />
                          )}
                          {eventTypeLabels[ev.type] ?? ev.type}
                        </Badge>
                        <span className="truncate text-muted-foreground">
                          {ev.target
                            ? `${ev.target}${ev.label ? ` · „${ev.label}“` : ""}`
                            : ev.path
                              ? ev.path
                              : ev.type === "scroll"
                                ? `Y = ${ev.scrollY ?? 0}px`
                                : typeof ev.x === "number"
                                  ? `(${ev.x}, ${ev.y})`
                                  : ""}
                        </span>
                      </button>
                    </li>
                  )
                })}
              </ul>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
