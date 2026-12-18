"use client"

import * as React from "react"

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Kbd, KbdGroup } from "@/components/ui/kbd"

const noSubscribe = () => () => {}
const isMac = () =>
  typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform)

/** Alle Tastenkürzel nutzen Zusatztasten (WCAG 2.1.4), damit Diktieren nichts auslöst. */
function shortcuts(mac: boolean) {
  const mod = mac ? "⌘" : "Strg"
  const alt = mac ? "⌥" : "Alt"
  const shift = mac ? "⇧" : "Umschalt"
  return [
    { keys: [mod, "K"], label: "Suchen und springen" },
    { keys: [mod, "J"], label: "KI-Assistent öffnen (wenn gebucht)" },
    { keys: [mod, "B"], label: "Seitenleiste ein- und ausklappen" },
    { keys: [alt, shift, "D"], label: "Hell und dunkel wechseln" },
    { keys: [mod, "/"], label: "Diese Übersicht" },
    { keys: ["Esc"], label: "Dialog oder Menü schließen" },
  ]
}

/** Übersicht der Tastenkürzel, geöffnet mit ⌘/ bzw. Strg+/. */
export function ShortcutHelp() {
  const [open, setOpen] = React.useState(false)
  const mac = React.useSyncExternalStore(noSubscribe, isMac, () => false)

  const attach = React.useCallback((node: HTMLSpanElement | null) => {
    if (!node) return
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === "/") {
        event.preventDefault()
        setOpen((o) => !o)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  return (
    <>
      <span ref={attach} hidden />
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Tastenkürzel</DialogTitle>
            <DialogDescription>
              Funktionieren überall in Manduo, auch während du tippst.
            </DialogDescription>
          </DialogHeader>
          <dl className="divide-y">
            {shortcuts(mac).map(({ keys, label }) => (
              <div
                key={label}
                className="flex items-center justify-between gap-4 py-2.5 text-sm"
              >
                <dt>{label}</dt>
                <dd>
                  <KbdGroup>
                    {keys.map((key) => (
                      <Kbd key={key}>{key}</Kbd>
                    ))}
                  </KbdGroup>
                </dd>
              </div>
            ))}
          </dl>
        </DialogContent>
      </Dialog>
    </>
  )
}
