"use client"

import { LayoutGridIcon } from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"

import { Button } from "@/components/ui/button"
import { isActive } from "@/lib/navigation"

export type DisabledApp = { key: string; name: string; pages: string[] }

/**
 * Seiten ausgeschalteter Apps zeigen statt des Inhalts, warum sie fehlen und wie man die App wieder
 * einschaltet. Die Daten bleiben erhalten.
 */
export function AppGate({
  apps,
  canManage = false,
  children,
}: {
  apps: DisabledApp[]
  canManage?: boolean
  children: React.ReactNode
}) {
  const pathname = usePathname()
  const app = apps.find((a) => a.pages.some((page) => isActive(pathname, page)))
  if (!app) return children
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 py-24 text-center">
      <span className="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
        <LayoutGridIcon aria-hidden className="size-6" />
      </span>
      <h1 className="text-xl font-semibold tracking-tight">
        „{app.name}“ ist ausgeschaltet
      </h1>
      <p className="max-w-md text-sm text-muted-foreground">
        {canManage
          ? "Schalte die App in den Einstellungen unter „Apps“ wieder ein. Alle Daten sind noch da."
          : "Ein Inhaber oder Admin kann die App in den Einstellungen wieder einschalten. Alle Daten sind noch da."}
      </p>
      <div className="flex gap-2 pt-1">
        {canManage && (
          <Button
            nativeButton={false}
            render={<Link href="/settings?tab=apps" />}
          >
            Zu den Apps
          </Button>
        )}
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/overview" />}
        >
          Zur Übersicht
        </Button>
      </div>
    </div>
  )
}
