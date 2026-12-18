"use client"

import {
  ChevronDownIcon,
  DownloadIcon,
  FileCode2Icon,
  SendIcon,
} from "lucide-react"
import { startTransition, useActionState, useRef, useState } from "react"
import { toast } from "sonner"

import { sendNativeInvoice } from "@/components/billing/actions"
import { DeliveryMenu } from "@/components/delivery-menu"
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
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"

export function InvoiceHeaderActions({
  id,
  canIssue,
  pdf,
  xml,
  delivery,
}: {
  id: string
  canIssue: boolean
  pdf?: string
  xml?: string
  /** Absenden per E-Mail, Post oder manuell; ein Entwurf wird dabei ausgestellt. */
  delivery?: Omit<
    React.ComponentProps<typeof DeliveryMenu>,
    "kind" | "id" | "extraItems"
  >
}) {
  const issueButton = useRef<HTMLButtonElement>(null)
  const [confirm, setConfirm] = useState(false)
  const [, issue, pending] = useActionState(async () => {
    const result = await sendNativeInvoice(id)
    if (result.ok) toast.success("Rechnung ausgestellt.")
    else if (result.error) toast.error(result.error)
    return result
  }, {})

  if (!canIssue && !pdf && !xml && !delivery) return null
  const issueButtonShown = canIssue && !delivery

  return (
    <>
      <ButtonGroup aria-label="Rechnungsaktionen" aria-busy={pending}>
        {canIssue && !delivery && (
          <Button
            ref={issueButton}
            type="button"
            className="px-2.5"
            disabled={pending}
            onClick={() => setConfirm(true)}
          >
            {pending ? <Spinner /> : <SendIcon aria-hidden />}
            Rechnung ausstellen
          </Button>
        )}
        {(pdf || xml) && (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  size={issueButtonShown ? "icon" : "default"}
                  variant={issueButtonShown ? "default" : "outline"}
                  className={
                    issueButtonShown
                      ? "w-8 border-l! border-primary-foreground/20"
                      : "px-2.5"
                  }
                  aria-label={
                    issueButtonShown ? "Weitere Rechnungsaktionen" : undefined
                  }
                  disabled={pending}
                />
              }
            >
              {!issueButtonShown && "Herunterladen"}
              <ChevronDownIcon aria-hidden />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-64">
              {pdf && (
                <DropdownMenuLinkItem render={<a href={pdf} download />}>
                  <DownloadIcon aria-hidden className="size-4" /> PDF
                  herunterladen
                </DropdownMenuLinkItem>
              )}
              {xml && (
                <DropdownMenuLinkItem render={<a href={xml} download />}>
                  <FileCode2Icon aria-hidden className="size-4" /> XRechnung
                  herunterladen
                </DropdownMenuLinkItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </ButtonGroup>
      {delivery && (
        <DeliveryMenu
          kind="invoice"
          id={id}
          {...delivery}
          extraItems={
            canIssue && (
              <DropdownMenuItem onClick={() => setConfirm(true)}>
                <SendIcon aria-hidden /> Nur ausstellen
              </DropdownMenuItem>
            )
          }
        />
      )}
      <AlertDialog open={confirm} onOpenChange={setConfirm}>
        <AlertDialogContent finalFocus={issueButton}>
          <AlertDialogHeader>
            <AlertDialogTitle>Rechnung ausstellen?</AlertDialogTitle>
            <AlertDialogDescription>
              Die Rechnung erhält eine fortlaufende Nummer und wird verbindlich
              ausgestellt.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="default"
              onClick={() => {
                setConfirm(false)
                startTransition(() => issue())
              }}
            >
              Rechnung ausstellen
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
