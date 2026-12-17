import * as React from "react"

const textTypes = new Set([
  "text",
  "search",
  "email",
  "url",
  "tel",
  "password",
  "number",
])

function isTyping() {
  const el = document.activeElement
  if (!(el instanceof HTMLElement)) return false
  if (el.isContentEditable || el instanceof HTMLTextAreaElement) return true
  return el instanceof HTMLInputElement && textTypes.has(el.type)
}

function subscribe(onChange: () => void) {
  document.addEventListener("focusin", onChange)
  document.addEventListener("focusout", onChange)
  return () => {
    document.removeEventListener("focusin", onChange)
    document.removeEventListener("focusout", onChange)
  }
}

/**
 * Ob gerade in ein Textfeld getippt wird. Schwebende Knöpfe blenden sich am Handy dann aus, damit
 * sie nicht über Eingabe und Senden-Knopf liegen (die Tastatur verkleinert den sichtbaren Bereich).
 */
export function useTyping() {
  return React.useSyncExternalStore(subscribe, isTyping, () => false)
}
