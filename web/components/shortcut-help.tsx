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
    { keys: [mod, "S"], label: "Formular oder Dialog speichern" },
    { keys: [alt, shift, "N"], label: "Neu anlegen (Hauptaktion der Seite)" },
    { keys: [alt, shift, "D"], label: "Hell und dunkel wechseln" },
    { keys: [mod, "/"], label: "Diese Übersicht" },
    { keys: ["Esc"], label: "Dialog oder Menü schließen" },
  ]
}

const visible = (el: Element) =>
  el instanceof HTMLElement && el.offsetParent !== null

/**
 * ⌘S: speichert das Formular, in dem der Fokus steht, sonst das im obersten
 * offenen Dialog. Läuft über requestSubmit, also mit Prüfung und Doppelklick-Schutz.
 */
function saveCurrentForm() {
  const active = document.activeElement
  const form = active instanceof HTMLElement ? active.closest("form") : null
  if (!form) {
    const dialogs = document.querySelectorAll('[role="dialog"]')
    const top = dialogs[dialogs.length - 1]
    const submit = top?.querySelector<HTMLButtonElement>(
      'button[type="submit"]:not([disabled]):not([aria-disabled="true"])'
    )
    if (submit && visible(submit)) {
      submit.click()
      return true
    }
    return false
  }
  // Studio-Dialoge haben den Knopf außerhalb des Formulars (form="…").
  const submit =
    form.querySelector<HTMLButtonElement>('button[type="submit"]') ??
    (form.id
      ? document.querySelector<HTMLButtonElement>(
          `button[type="submit"][form="${CSS.escape(form.id)}"]`
        )
      : null)
  if (submit?.disabled || submit?.getAttribute("aria-disabled") === "true")
    return true
  form.requestSubmit(submit ?? undefined)
  return true
}

/** ⌥⇧N: öffnet die Hauptaktion der Seite (Knopf mit `data-shortcut="new"`). */
function openPrimaryCreate() {
  if (document.querySelector('[role="dialog"]')) return false
  const button = [
    ...document.querySelectorAll<HTMLElement>('[data-shortcut="new"]'),
  ].find(visible)
  if (!button) return false
  button.click()
  return true
}

/** Übersicht der Tastenkürzel, geöffnet mit ⌘/ bzw. Strg+/. */
export function ShortcutHelp() {
  const [open, setOpen] = React.useState(false)
  const mac = React.useSyncExternalStore(noSubscribe, isMac, () => false)

  const attach = React.useCallback((node: HTMLSpanElement | null) => {
    if (!node) return
    const onKey = (event: KeyboardEvent) => {
      const mod = event.metaKey || event.ctrlKey
      if (mod && event.key === "/") {
        event.preventDefault()
        setOpen((o) => !o)
      } else if (mod && !event.altKey && event.key.toLowerCase() === "s") {
        if (saveCurrentForm()) event.preventDefault()
      } else if (
        event.altKey &&
        event.shiftKey &&
        !mod &&
        event.code === "KeyN"
      ) {
        if (openPrimaryCreate()) event.preventDefault()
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
              Funktionieren überall in Manduo, auch während du tippst. „Neu
              anlegen“ öffnet die Hauptaktion der Seite, wo es eine gibt.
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
