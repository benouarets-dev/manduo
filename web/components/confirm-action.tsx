"use client"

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
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

type ButtonProps = React.ComponentProps<typeof Button>

/**
 * Knopf mit Rückfrage für Aktionen ohne Formular (gleicher Dialog wie ActionForm mit `confirm`).
 * Statt window.confirm verwenden.
 */
export function ConfirmAction({
  children,
  confirm,
  onConfirm,
  title = "Wirklich fortfahren?",
  confirmLabel,
  pending = false,
  variant = "outline",
  size,
  confirmVariant = "destructive",
  className,
}: {
  children: React.ReactNode
  /** Was passiert, in einem Satz. */
  confirm: React.ReactNode
  onConfirm: () => void
  title?: string
  /** Beschriftung des Bestätigungsknopfs; Standard ist der Knopftext. */
  confirmLabel?: React.ReactNode
  pending?: boolean
  variant?: ButtonProps["variant"]
  size?: ButtonProps["size"]
  confirmVariant?: ButtonProps["variant"]
  className?: string
}) {
  const [open, setOpen] = React.useState(false)
  return (
    <AlertDialog open={open} onOpenChange={setOpen}>
      <AlertDialogTrigger
        render={
          <Button
            type="button"
            variant={variant}
            size={size}
            className={className}
            disabled={pending}
          />
        }
      >
        {pending && <Spinner />}
        {children}
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{confirm}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Abbrechen</AlertDialogCancel>
          <AlertDialogAction
            variant={confirmVariant}
            onClick={() => {
              setOpen(false)
              onConfirm()
            }}
          >
            {confirmLabel ?? children}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
