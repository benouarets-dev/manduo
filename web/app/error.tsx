"use client"

import Link from "next/link"

import { PortalCard } from "@/components/portal-card"
import { Button } from "@/components/ui/button"

/** Fehler außerhalb von Verwaltung und Portal, etwa auf Buchungs- oder Hilfeseiten. */
export default function ErrorPage({ retry }: { retry: () => void }) {
  return (
    <PortalCard
      title="Etwas ist schiefgelaufen"
      description="Die Seite konnte nicht geladen werden. Versuche es gleich noch einmal."
    >
      <Button onClick={() => retry()}>Erneut versuchen</Button>
      <Button variant="ghost" nativeButton={false} render={<Link href="/" />}>
        Zur Startseite
      </Button>
    </PortalCard>
  )
}
