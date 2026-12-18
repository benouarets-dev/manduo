"use client"

import type * as React from "react"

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

/** Rückfrage, wenn eine Ratenrechnung ohne verknüpfte Ratenvereinbarung gespeichert werden soll. */
export function InstallmentAgreementConfirmDialog({
  open,
  onOpenChange,
  formId,
  confirmedWithoutAgreementRef,
  submitLabel,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  formId: string
  confirmedWithoutAgreementRef: React.RefObject<boolean>
  submitLabel: string
}) {
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Ratenrechnung ohne Vereinbarung?</AlertDialogTitle>
          <AlertDialogDescription>
            Mit dieser Ratenrechnung ist keine unterschriebene Ratenvereinbarung
            verknüpft. Möchtest du fortfahren?
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Zurück</AlertDialogCancel>
          <AlertDialogAction
            type="button"
            onClick={() => {
              const form = window.document.getElementById(formId)
              if (!(form instanceof HTMLFormElement)) return
              onOpenChange(false)
              confirmedWithoutAgreementRef.current = true
              try {
                form.requestSubmit()
              } finally {
                confirmedWithoutAgreementRef.current = false
              }
            }}
          >
            {submitLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
