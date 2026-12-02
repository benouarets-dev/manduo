"use client"

import * as React from "react"

import { Tabs } from "@/components/ui/tabs"

const ActiveTab = React.createContext<unknown>(undefined)

/**
 * Tabs that keep the open panel in the URL without triggering navigation.
 */
export function UrlTabs({
  defaultValue,
  ...props
}: Omit<React.ComponentProps<typeof Tabs>, "value" | "onValueChange">) {
  const [value, setValue] = React.useState(defaultValue)
  return (
    <ActiveTab.Provider value={value}>
      <Tabs
        {...props}
        value={value}
        onValueChange={(next) => {
          setValue(next)
          const url = new URL(window.location.href)
          url.searchParams.set("tab", String(next))
          window.history.replaceState(null, "", url)
        }}
      />
    </ActiveTab.Provider>
  )
}
