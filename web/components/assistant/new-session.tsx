"use client"

import { useRouter } from "next/navigation"

import { SessionView } from "./session-view"

/** Neuer Auftrag auf der Übersichtsseite; nach dem Start geht es zur Live-Ansicht. */
export function NewSession() {
  const router = useRouter()
  return (
    <div className="rounded-lg border">
      <p className="border-b px-4 py-3 text-sm font-semibold">Neuer Auftrag</p>
      <SessionView
        initial={null}
        className="max-h-[28rem]"
        onStarted={(id) => router.push(`/assistant/${id}`)}
      />
    </div>
  )
}
