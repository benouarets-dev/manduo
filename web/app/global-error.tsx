"use client"

import "./globals.css"
import { PortalCard } from "@/components/portal-card"
import { Button } from "@/components/ui/button"

/** Letzte Auffangseite, wenn selbst das Grundlayout ausfällt; ersetzt <html> und <body>. */
export default function GlobalError({ retry }: { retry: () => void }) {
  return (
    <html lang="de">
      <head>
        <title>Fehler · Manduo</title>
      </head>
      <body className="font-sans antialiased">
        <PortalCard
          title="Manduo ist gerade nicht erreichbar"
          description="Beim Laden ist ein Fehler aufgetreten. Versuche es in einem Moment noch einmal."
        >
          <Button onClick={() => retry()}>Erneut versuchen</Button>
        </PortalCard>
      </body>
    </html>
  )
}
