"use client"

import { useRouter } from "next/navigation"

import { SessionView } from "./session-view"

/** Neuer Auftrag auf der Übersichtsseite; nach dem Start geht es zur Live-Ansicht. */
export function NewSession() {
  const router = useRouter()
  return (
    <div className="rounded-2xl border bg-card">
      <SessionView
        initial={null}
        className="h-[26rem]"
        onStarted={(id) => router.push(`/assistant/${id}`)}
      />
    </div>
  )
}
