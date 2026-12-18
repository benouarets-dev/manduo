"use client"

import type { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { useRouter } from "next/navigation"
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
 * Schutz für Editorseiten außerhalb von Dialogen, solange `dirty` gilt:
 * Neuladen oder Schließen des Tabs fragt der Browser nach, Links innerhalb der
 * App fragt `prompt`. Den Zurück-Knopf des Browsers kann Next.js nicht anhalten.
 */
export function useLeaveGuard(dirty: boolean) {
  const router = useRouter()
  const [target, setTarget] = React.useState<string | null>(null)

  React.useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    const intercept = (event: MouseEvent) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return
      const link = (event.target as Element | null)?.closest?.("a[href]")
      if (!(link instanceof HTMLAnchorElement)) return
      if (link.target && link.target !== "_self") return
      if (link.hasAttribute("download")) return
      const url = new URL(link.href, window.location.href)
      if (url.origin !== window.location.origin) return
      if (
        url.pathname === window.location.pathname &&
        url.search === window.location.search
      )
        return
      event.preventDefault()
      event.stopPropagation()
      setTarget(url.pathname + url.search + url.hash)
    }
    window.addEventListener("beforeunload", warn)
    document.addEventListener("click", intercept, true)
    return () => {
      window.removeEventListener("beforeunload", warn)
      document.removeEventListener("click", intercept, true)
    }
  }, [dirty])

  return (
    <AlertDialog
      open={target !== null}
      onOpenChange={(open) => {
        if (!open) setTarget(null)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Seite verlassen?</AlertDialogTitle>
          <AlertDialogDescription>
            Deine Änderungen sind noch nicht gespeichert und gehen verloren.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Weiter bearbeiten</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            onClick={() => {
              const href = target
              setTarget(null)
              if (href) router.push(href)
            }}
          >
            Verlassen
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
