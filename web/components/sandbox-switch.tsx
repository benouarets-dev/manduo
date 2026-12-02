"use client"

import { FlaskConicalIcon, Trash2Icon } from "lucide-react"
import { useState, useTransition } from "react"
import { toast } from "sonner"

import { resetSandbox, setSandbox } from "@/components/sandbox-actions"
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
import {
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"

export type Sandbox = { active: boolean; canReset: boolean }

/**
 * Testmodus im Kontomenü: paralleler Testbereich mit eigenen Daten.
 * Der Dialog zum Leeren liegt außerhalb des Menüs, weil das Menü beim Klick schließt.
 */
export function useSandboxMenu({ active, canReset }: Sandbox) {
  const [switching, startSwitch] = useTransition()
  const [resetting, startReset] = useTransition()
  const [confirm, setConfirm] = useState(false)

  const items = (
    <>
      <DropdownMenuSeparator />
      <DropdownMenuGroup>
        <DropdownMenuItem
          role="menuitemcheckbox"
          aria-checked={active}
          disabled={switching}
          closeOnClick={false}
          onClick={() => startSwitch(() => setSandbox(!active))}
        >
          <FlaskConicalIcon
            aria-hidden
            className={active ? "text-amber-600 dark:text-amber-400" : ""}
          />
          <span className="flex-1">Testmodus</span>
          {switching ? (
            <Spinner />
          ) : (
            // Nur Optik: der ganze Eintrag ist der Schalter.
            <span
              aria-hidden
              data-checked={active || undefined}
              className="group/toggle inline-flex h-3.5 w-6 shrink-0 items-center rounded-full bg-input p-px transition-colors dark:bg-input/80 data-checked:bg-amber-500 dark:data-checked:bg-amber-500"
            >
              <span className="size-3 rounded-full bg-white shadow-sm transition-transform group-data-checked/toggle:translate-x-2.5" />
            </span>
          )}
        </DropdownMenuItem>
        {active && canReset && (
          <DropdownMenuItem
            disabled={resetting}
            onClick={() => setConfirm(true)}
          >
            {resetting ? <Spinner /> : <Trash2Icon aria-hidden />}
            Testdaten leeren
          </DropdownMenuItem>
        )}
      </DropdownMenuGroup>
    </>
  )

  const dialog = (
    <AlertDialog open={confirm} onOpenChange={setConfirm}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Testbereich leeren?</AlertDialogTitle>
          <AlertDialogDescription>
            Alle Kunden, Projekte, Dokumente, Rechnungen und übrigen Daten im
            Testbereich werden endgültig gelöscht. Die echten Daten bleiben
            unberührt.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Abbrechen</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            onClick={() => {
              setConfirm(false)
              startReset(async () => {
                const state = await resetSandbox()
                if (state.error) toast.error(state.error)
                else toast.success("Testbereich geleert")
              })
            }}
          >
            Leeren
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )

  return { items, dialog }
}
