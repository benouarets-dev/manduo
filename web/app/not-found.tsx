import Link from "next/link"

import { PortalCard } from "@/components/portal-card"
import { Button } from "@/components/ui/button"

export default function NotFound() {
  return (
    <PortalCard
      title="Nicht gefunden"
      description="Diese Seite gibt es nicht oder du hast keinen Zugriff darauf."
    >
      <Button nativeButton={false} render={<Link href="/" />}>
        Zur Startseite
      </Button>
    </PortalCard>
  )
}
