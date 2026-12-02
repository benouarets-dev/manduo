"use client"

import { useRouter } from "next/navigation"
import * as React from "react"

/** Lädt die Daten der Seite regelmäßig neu, solange sie sichtbar ist. */
export function AutoRefresh({ seconds = 3 }: { seconds?: number }) {
  const router = useRouter()
  React.useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") router.refresh()
    }, seconds * 1000)
    return () => clearInterval(timer)
  }, [router, seconds])
  return null
}
