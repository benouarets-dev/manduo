import "server-only"

import { AsyncLocalStorage } from "node:async_hooks"

/**
 * Vorschau beim Erstellen: Eine Speicher-Aktion läuft unverändert, aber `api()` schickt ihre
 * ändernden Anfragen mit „X-Manduo-Preview: pdf“. Die API rendert das Ergebnis mit dem
 * Export-Renderer und rollt die Änderung zurück; das PDF landet hier statt einer Antwort.
 */
type Capture = { pdf?: string }

const store = new AsyncLocalStorage<Capture>()

/** Wird geworfen, sobald das PDF vorliegt, damit die Aktion nicht weiterläuft. */
export class PreviewCaptured extends Error {
  constructor() {
    super("preview captured")
  }
}

export const previewCapture = () => store.getStore()

export type PreviewResult = { pdf?: string; error?: string }

type ActionState = { error?: string; errors?: Record<string, string> } | void

export async function capturePreview(
  run: () => Promise<ActionState | unknown>
): Promise<PreviewResult> {
  const capture: Capture = {}
  let state: unknown
  try {
    state = await store.run(capture, run)
  } catch (error) {
    if (!capture.pdf && !(error instanceof PreviewCaptured)) throw error
  }
  if (capture.pdf) return { pdf: capture.pdf }
  const s = (state ?? {}) as Exclude<ActionState, void>
  return {
    error:
      Object.values(s.errors ?? {})[0] ??
      s.error ??
      "Die Vorschau ist noch nicht verfügbar.",
  }
}
