"use client"

import { useRouter } from "next/navigation"
import { useTransition } from "react"

import { cn } from "cn"

import { setAssistantMode } from "./actions"
import { assistantModes, type AssistantMode } from "./mode"

/** Anzeige des Assistenten auf der Übersichtsseite, auch zum Wiedereinschalten. */
export function ModeSwitch({ mode }: { mode: AssistantMode }) {
  const router = useRouter()
  const [pending, startTransition] = useTransition()
  return (
    <fieldset className="space-y-2" disabled={pending}>
      <legend className="mb-1 text-xs font-medium text-muted-foreground">
        Anzeige
      </legend>
      <div className="-mx-2 grid gap-0.5">
        {assistantModes.map((m) => (
          <label
            key={m.value}
            className={cn(
              "flex cursor-pointer items-start gap-3 rounded-lg px-2 py-2 transition-colors hover:bg-muted has-focus-visible:ring-3 has-focus-visible:ring-ring/30",
              m.value === mode && "bg-muted"
            )}
          >
            <input
              type="radio"
              name="assistant-mode"
              value={m.value}
              checked={m.value === mode}
              className="mt-1 accent-foreground"
              onChange={() =>
                startTransition(async () => {
                  await setAssistantMode(m.value)
                  router.refresh()
                })
              }
            />
            <span className="flex flex-col">
              <span className="text-sm">{m.label}</span>
              <span className="text-[12px] text-muted-foreground">
                {m.description}
              </span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
