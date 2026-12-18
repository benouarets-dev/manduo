"use client"

import type { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import * as React from "react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"

type OpenChange = (
  open: boolean,
  details: DialogPrimitive.Root.ChangeEventDetails
) => void

/**
 * Schutz vor verlorenen Eingaben in Dialogen: Wer etwas eingegeben hat und den
 * Dialog per Escape, Klick daneben oder X schließt, wird gefragt. Schließt der
 * Dialog nach dem Speichern selbst (über `open`), gibt es keine Rückfrage.
 *
 * `track` gehört auf das Popup, `guard(onOpenChange)` auf `Dialog.Root`,
 * `prompt` irgendwo in den Baum.
 */
export function useUnsavedGuard() {
  const [dirty, setDirty] = React.useState(false)
  const [pending, setPending] = React.useState<(() => void) | null>(null)

  const markDirty = React.useCallback(() => setDirty(true), [])
  const track = { onInputCapture: markDirty, onChangeCapture: markDirty }

  function guard(onOpenChange: (open: boolean) => void): OpenChange {
    return (open, details) => {
      if (open) {
        setDirty(false)
        onOpenChange(true)
        return
      }
      if (dirty) {
        details.cancel()
        setPending(() => () => {
          setDirty(false)
          onOpenChange(false)
        })
        return
      }
      onOpenChange(false)
    }
  }

  const prompt = (
    <AlertDialog
      open={pending !== null}
      onOpenChange={(open) => {
        if (!open) setPending(null)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Änderungen verwerfen?</AlertDialogTitle>
          <AlertDialogDescription>
            Deine Eingaben in diesem Fenster sind noch nicht gespeichert und
            gehen beim Schließen verloren.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Weiter bearbeiten</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            onClick={() => {
              const close = pending
              setPending(null)
              close?.()
            }}
          >
            Verwerfen
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )

  return { track, guard, prompt, dirty, reset: () => setDirty(false) }
}

/**
 * Warnt beim Neuladen oder Schließen des Tabs, solange `dirty` gilt
 * (Editorseiten außerhalb von Dialogen). Der Text kommt vom Browser.
 */
export function useLeaveGuard(dirty: boolean) {
  React.useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    window.addEventListener("beforeunload", warn)
    return () => window.removeEventListener("beforeunload", warn)
  }, [dirty])
}
