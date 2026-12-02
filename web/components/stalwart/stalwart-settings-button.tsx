import { SettingsIcon } from "lucide-react"
import Link from "next/link"

import { Button } from "@/components/ui/button"

export function StalwartSettingsButton() {
  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label="Stalwart-Einstellungen"
      title="Stalwart-Verbindung"
      nativeButton={false}
      render={<Link href="/integrations?tab=mail&area=administration" />}
    >
      <SettingsIcon />
    </Button>
  )
}
