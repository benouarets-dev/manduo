"use client"

import { useTheme } from "next-themes"
import { OptionSelect } from "@/components/ui/option-select"

export function AppearanceSelect() {
  const { theme, setTheme } = useTheme()
  return (
    <OptionSelect
      aria-label="Darstellung"
      value={theme ?? "system"}
      onValueChange={(value) => setTheme(value)}
      className="min-w-28"
    >
      <option value="system">System</option>
      <option value="light">Hell</option>
      <option value="dark">Dunkel</option>
    </OptionSelect>
  )
}
