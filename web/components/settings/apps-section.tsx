"use client"

import * as React from "react"
import { toast } from "sonner"

import { setAppEnabled, type TenantApp } from "@/components/objects/actions"
import { SettingsCard, SettingsSection } from "@/components/settings-list"
import { Switch } from "@/components/ui/switch"

/**
 * Apps: Funktionsbereiche ein- und ausschalten. Ausgeschaltete Apps verschwinden aus Navigation
 * und Suche, ihre Daten bleiben erhalten.
 */
export function AppsSection({ apps }: { apps: TenantApp[] }) {
  const [state, setState] = React.useState(() =>
    Object.fromEntries(apps.map((app) => [app.key, app.enabled]))
  )
  const [pending, startTransition] = React.useTransition()

  function toggle(app: TenantApp, enabled: boolean) {
    setState((s) => ({ ...s, [app.key]: enabled }))
    startTransition(async () => {
      const result = await setAppEnabled(app.key, enabled)
      if (!result.ok) {
        setState((s) => ({ ...s, [app.key]: !enabled }))
        toast.error(result.error)
        return
      }
      toast.success(
        enabled
          ? `„${app.name}“ ist eingeschaltet.`
          : `„${app.name}“ ist ausgeschaltet. Die Daten bleiben erhalten.`
      )
    })
  }

  return (
    <SettingsSection
      title="Apps"
      subtitle="Schalte ab, was dein Betrieb nicht braucht. Übersicht, Kunden und Einstellungen sind immer da."
    >
      <SettingsCard>
        {apps.map((app) => {
          const id = `app-${app.key}`
          return (
            <div
              key={app.key}
              className="flex items-center justify-between gap-4 px-4 py-3"
            >
              <label htmlFor={id} className="flex min-w-0 flex-col gap-0.5">
                <span id={`${id}-name`} className="text-sm font-medium">
                  {app.name}
                </span>
                <span className="text-xs text-muted-foreground">
                  {app.description}
                </span>
              </label>
              <Switch
                id={id}
                aria-labelledby={`${id}-name`}
                checked={state[app.key]}
                disabled={pending}
                onCheckedChange={(checked) => toggle(app, checked)}
              />
            </div>
          )
        })}
      </SettingsCard>
    </SettingsSection>
  )
}
