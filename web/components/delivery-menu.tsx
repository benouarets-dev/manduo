"use client"

import {
  ChevronDownIcon,
  DownloadIcon,
  MailIcon,
  PrinterIcon,
  SendIcon,
} from "lucide-react"
import Link from "next/link"
import { startTransition, useActionState, useRef, useState } from "react"
import { toast } from "sonner"

import { ActionForm, SubmitButton } from "@/components/action-form"
import {
  deliverDocument,
  type DeliveryChannel,
  type DeliveryKind,
} from "@/components/delivery-actions"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { Alert, AlertDescription } from "@/components/ui/alert"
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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"
import type { MailSender } from "@/lib/delivery-types"
import type { FormState } from "@/lib/form"


const nouns = {
  invoice: { one: "Rechnung", issue: "ausgestellt" },
  quote: { one: "Angebot", issue: "abgesendet und im Kundenportal sichtbar" },
  letter: { one: "Schreiben", issue: "festgeschrieben" },
}

/**
 * „Absenden“ mit drei Wegen: per E-Mail über Outlook, per Post über das Druck-Gateway oder
 * manuell (Herunterladen). Ein Entwurf wird dabei zuerst ausgestellt.
 */
export function DeliveryMenu({
  kind,
  id,
  draft,
  pdfUrl,
  email,
  recipient,
  extraItems,
  primary = true,
  label,
  compact = false,
  channel,
  onChannelChange,
}: {
  kind: DeliveryKind
  id: string
  draft: boolean
  pdfUrl: string
  email: {
    to: string
    subject: string
    message: string
    senders: MailSender[]
  }
  recipient: string
  /** Weitere Einträge unter einem Trenner, etwa „Nur ausstellen“. */
  extraItems?: React.ReactNode
  primary?: boolean
  /** Bezeichnung des Dokuments, etwa „Gutschrift“; sonst nach Art. */
  label?: string
  /** Nur ein Symbol, etwa in Tabellenzeilen. */
  compact?: boolean
  /** Von außen gesteuert, etwa aus einem Zeilenmenü; dann ohne eigenes Menü. */
  channel?: DeliveryChannel | null
  onChannelChange?: (channel: DeliveryChannel | null) => void
}) {
  const [ownOpen, setOwnOpen] = useState<DeliveryChannel | null>(null)
  const open = channel !== undefined ? channel : ownOpen
  const setOpen = onChannelChange ?? setOwnOpen
  const trigger = useRef<HTMLButtonElement>(null)
  const noun = { ...nouns[kind], one: label ?? nouns[kind].one }
  const draftNote = draft
    ? `${kind === "invoice" ? "Das Dokument" : kind === "quote" ? "Das Angebot" : "Das Schreiben"} wird dabei ${noun.issue}.`
    : ""

  const [, manual, pending] = useActionState(async (previous: FormState) => {
    const result = await deliverDocument(
      kind,
      id,
      draft,
      "manual",
      previous,
      new FormData()
    )
    if (result.ok) {
      const link = document.createElement("a")
      link.href = pdfUrl
      link.download = ""
      link.click()
      toast.success(`${noun.one} als manuell versendet vermerkt.`)
    } else if (result.error) {
      toast.error(result.error)
    }
    return result
  }, {})

  const action = (channel: DeliveryChannel) =>
    deliverDocument.bind(null, kind, id, draft, channel)

  return (
    <>
      {channel === undefined && (
        <DropdownMenu>
          {compact ? (
            <DropdownMenuTrigger
              render={
                <Button
                  ref={trigger}
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${noun.one} absenden`}
                  title={`${noun.one} absenden`}
                  disabled={pending}
                />
              }
            >
              {pending ? <Spinner /> : <SendIcon aria-hidden />}
            </DropdownMenuTrigger>
          ) : (
            <DropdownMenuTrigger
              render={
                <Button
                  ref={trigger}
                  type="button"
                  variant={primary ? "default" : "outline"}
                  className="px-2.5"
                  disabled={pending}
                />
              }
            >
              {pending ? <Spinner /> : <SendIcon aria-hidden />}
              {noun.one} absenden
              <ChevronDownIcon aria-hidden />
            </DropdownMenuTrigger>
          )}
          <DropdownMenuContent align="end" className="min-w-64">
            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => setOpen("email")}>
                <MailIcon aria-hidden /> Per E-Mail versenden
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => setOpen("post")}>
                <PrinterIcon aria-hidden /> Per Post versenden
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => setOpen("manual")}>
                <DownloadIcon aria-hidden /> Manuell versenden
              </DropdownMenuItem>
            </DropdownMenuGroup>
            {extraItems && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuGroup>{extraItems}</DropdownMenuGroup>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      )}

      <Dialog
        open={open === "email"}
        onOpenChange={(next) => setOpen(next ? "email" : null)}
      >
        <DialogContent className="sm:max-w-xl" finalFocus={trigger}>
          <DialogHeader>
            <DialogTitle>{noun.one} per E-Mail versenden</DialogTitle>
            <DialogDescription>Das PDF hängt an. {draftNote}</DialogDescription>
          </DialogHeader>
          {email.senders.length === 0 ? (
            <Alert>
              <AlertDescription>
                Es ist noch kein Postfach für den Versand eingerichtet.{" "}
                <Link
                  href="/integrations?tab=email"
                  className="font-medium underline underline-offset-4"
                >
                  Unter Integrationen → E-Mail einrichten
                </Link>
              </AlertDescription>
            </Alert>
          ) : (
            <ActionForm
              action={action("email")}
              submit="Senden"
              success={`${noun.one} per E-Mail versendet.`}
              onSuccess={() => setOpen(null)}
              footer={
                <div className="flex justify-end">
                  <SubmitButton>
                    <SendIcon aria-hidden /> Senden
                  </SubmitButton>
                </div>
              }
            >
              <SelectField
                name="from"
                label="Absender"
                defaultValue={email.senders[0].value}
              >
                {email.senders.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </SelectField>
              <TextField
                name="to"
                label="An"
                defaultValue={email.to}
                hint="Mehrere Adressen mit Komma trennen."
                required
              />
              <TextField name="cc" label="CC" />
              <TextField
                name="subject"
                label="Betreff"
                defaultValue={email.subject}
                required
              />
              <TextAreaField
                name="message"
                label="Nachricht"
                defaultValue={email.message}
                maxLength={10000}
                rows={9}
              />
            </ActionForm>
          )}
        </DialogContent>
      </Dialog>

      <Dialog
        open={open === "post"}
        onOpenChange={(next) => setOpen(next ? "post" : null)}
      >
        <DialogContent className="sm:max-w-md" finalFocus={trigger}>
          <DialogHeader>
            <DialogTitle>{noun.one} per Post versenden</DialogTitle>
            <DialogDescription>
              Das Druck-Gateway druckt das PDF für den Versand im
              Fensterumschlag. Die Anschrift (2 bis 6 Zeilen) steht im
              Adressfeld. {draftNote}
            </DialogDescription>
          </DialogHeader>
          <ActionForm
            action={action("post")}
            submit="Drucken"
            success={`${noun.one} zum Druck übergeben.`}
            onSuccess={() => setOpen(null)}
            footer={
              <div className="flex justify-end">
                <SubmitButton>
                  <PrinterIcon aria-hidden /> Drucken
                </SubmitButton>
              </div>
            }
          >
            <TextAreaField
              name="recipient"
              label="Anschrift"
              defaultValue={recipient}
              maxLength={500}
              rows={5}
              required
            />
          </ActionForm>
        </DialogContent>
      </Dialog>

      <AlertDialog
        open={open === "manual"}
        onOpenChange={(next) => setOpen(next ? "manual" : null)}
      >
        <AlertDialogContent finalFocus={trigger}>
          <AlertDialogHeader>
            <AlertDialogTitle>{noun.one} manuell versenden?</AlertDialogTitle>
            <AlertDialogDescription>
              Das PDF wird heruntergeladen und der Versand vermerkt. {draftNote}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="default"
              onClick={() => {
                setOpen(null)
                startTransition(() => manual())
              }}
            >
              <DownloadIcon aria-hidden /> Herunterladen
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
