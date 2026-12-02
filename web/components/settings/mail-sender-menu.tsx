"use client"

import {
  EllipsisIcon,
  InboxIcon,
  MailCheckIcon,
  TimerIcon,
  PenLineIcon,
  PlugIcon,
  SendIcon,
  Trash2Icon,
  TypeIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  connectOutlook,
  removeOutlookMailSender,
  saveMailInboxInterval,
  saveMailSenderName,
  searchOutlookMailMailboxes,
  sendMailTest,
  setMailInboxSync,
  setOutlookMailSender,
  type OutlookMailPurposeKey,
} from "./outlook-actions"
import { OutlookMailboxPicker } from "./outlook-mailbox-picker"
import { SignatureEditor } from "./signature-editor"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextField } from "@/components/field"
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
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"
import type { FormState } from "@/lib/form"
import { intervalLabel, syncIntervals } from "./mail-intervals"

type Target = { purpose: OutlookMailPurposeKey } | { account: string }

function report(state: FormState, success: string) {
  if (state.error || state.errors) {
    toast.error(
      state.error ??
        Object.values(state.errors ?? {})[0] ??
        "Das hat nicht funktioniert."
    )
    return false
  }
  toast.success(success)
  return true
}

/** Absendername ändern; Empfänger sehen ihn im Kopf der E-Mail. */
function SenderNameDialog({
  target,
  name,
  mailbox,
  open,
  onOpenChange,
}: {
  target: Target
  name: string
  mailbox: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Absendername</DialogTitle>
          <DialogDescription>
            So erscheint {mailbox} bei Empfängern, etwa „Buchhaltung von
            Benouarets DigITal“.
          </DialogDescription>
        </DialogHeader>
        <ActionForm
          action={saveMailSenderName.bind(null, target)}
          submit="Speichern"
          onSuccess={() => onOpenChange(false)}
        >
          <TextField
            name="displayName"
            label="Name"
            defaultValue={name}
            maxLength={120}
          />
        </ActionForm>
      </DialogContent>
    </Dialog>
  )
}

/** Aktionen eines Bereichs-Postfachs in einem Menü. */
export function MailSenderMenu({
  purpose,
  label,
  mailbox,
  name,
  signature,
  syncInbox,
  syncInterval,
}: {
  purpose: OutlookMailPurposeKey
  label: string
  mailbox: string
  name: string
  signature: string
  syncInbox: boolean
  syncInterval: number
}) {
  const router = useRouter()
  const [dialog, setDialog] = React.useState<
    "" | "mailbox" | "name" | "signature" | "remove" | "interval"
  >("")
  const [pending, start] = React.useTransition()
  const target = { purpose }
  const close = (open: boolean) => !open && setDialog("")
  const run = (fn: () => Promise<FormState>, success: string) =>
    start(async () => {
      if (report(await fn(), success)) router.refresh()
    })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${label}`}
              disabled={pending}
            />
          }
        >
          {pending ? <Spinner /> : <EllipsisIcon aria-hidden />}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => setDialog("mailbox")}>
              <InboxIcon aria-hidden /> Postfach ändern
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setDialog("name")}>
              <TypeIcon aria-hidden /> Absendername
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setDialog("signature")}>
              <PenLineIcon aria-hidden /> Signatur
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() =>
                run(() => sendMailTest(target, ""), "Testmail an dich gesendet")
              }
            >
              <SendIcon aria-hidden /> Testmail an mich senden
            </DropdownMenuItem>
            <DropdownMenuCheckboxItem
              checked={syncInbox}
              onCheckedChange={(on) =>
                run(
                  () => setMailInboxSync(purpose, on),
                  on
                    ? "Eingang wird mitgelesen. Neue E-Mails erscheinen in wenigen Minuten."
                    : "Eingang wird nicht mehr mitgelesen."
                )
              }
            >
              <MailCheckIcon aria-hidden /> Eingang mitlesen
            </DropdownMenuCheckboxItem>
            {syncInbox && (
              <DropdownMenuItem onClick={() => setDialog("interval")}>
                <TimerIcon aria-hidden /> Intervall:{" "}
                {intervalLabel(syncInterval)}
              </DropdownMenuItem>
            )}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            variant="destructive"
            onClick={() => setDialog("remove")}
          >
            <Trash2Icon aria-hidden /> Zuordnung entfernen
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {dialog === "mailbox" && (
        <OutlookMailboxPicker
          open
          onOpenChange={close}
          title={`Postfach für „${label}“`}
          pickLabel="Zuweisen"
          search={searchOutlookMailMailboxes}
          pick={setOutlookMailSender.bind(null, purpose)}
        />
      )}
      {dialog === "signature" && (
        <SignatureEditor
          open
          onOpenChange={close}
          target={target}
          title={`Signatur für ${label} (${mailbox})`}
          initial={signature}
        />
      )}
      <SenderNameDialog
        target={target}
        name={name}
        mailbox={mailbox}
        open={dialog === "name"}
        onOpenChange={close}
      />
      <Dialog open={dialog === "interval"} onOpenChange={close}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>Eingang mitlesen</DialogTitle>
            <DialogDescription>
              So oft holt Manduo neue E-Mails aus {mailbox}.
            </DialogDescription>
          </DialogHeader>
          <ActionForm
            action={saveMailInboxInterval.bind(null, purpose)}
            submit="Speichern"
            onSuccess={() => {
              setDialog("")
              router.refresh()
            }}
          >
            <SelectField
              name="intervalMinutes"
              label="Intervall"
              defaultValue={String(syncInterval)}
            >
              {syncIntervals.map((m) => (
                <option key={m} value={m}>
                  {intervalLabel(m)}
                </option>
              ))}
            </SelectField>
          </ActionForm>
        </DialogContent>
      </Dialog>
      <AlertDialog open={dialog === "remove"} onOpenChange={close}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Postfach von „{label}“ entfernen?
            </AlertDialogTitle>
            <AlertDialogDescription>
              {purpose === "default"
                ? "Bereiche ohne eigenes Postfach können dann nicht mehr senden."
                : "Der Bereich sendet dann über das allgemeine Postfach."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() =>
                run(
                  () => removeOutlookMailSender(purpose),
                  "Zuordnung entfernt"
                )
              }
            >
              Entfernen
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

/** Zeilenmenü des eigenen Postfachs: Absendername, Signatur, Testmail und neu verbinden. */
export function MailAccountMenu({
  account,
  email,
  name,
  signature,
}: {
  account: string
  email: string
  name: string
  signature: string
}) {
  const router = useRouter()
  const [dialog, setDialog] = React.useState<"" | "name" | "signature">("")
  const [pending, start] = React.useTransition()
  const target = { account }
  const close = (open: boolean) => !open && setDialog("")

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Aktionen für dein Postfach"
              disabled={pending}
            />
          }
        >
          {pending ? <Spinner /> : <EllipsisIcon aria-hidden />}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => setDialog("name")}>
              <TypeIcon aria-hidden /> Absendername
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setDialog("signature")}>
              <PenLineIcon aria-hidden /> Signatur
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() =>
                start(async () => {
                  if (
                    report(
                      await sendMailTest(target, ""),
                      "Testmail an dich gesendet"
                    )
                  )
                    router.refresh()
                })
              }
            >
              <SendIcon aria-hidden /> Testmail an mich senden
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() =>
                start(async () => {
                  const state = await connectOutlook("mail_personal")
                  if (state.error) toast.error(state.error)
                })
              }
            >
              <PlugIcon aria-hidden /> Neu verbinden
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>

      {dialog === "signature" && (
        <SignatureEditor
          open
          onOpenChange={close}
          target={target}
          title={`Signatur für ${email}`}
          initial={signature}
        />
      )}
      <SenderNameDialog
        target={target}
        name={name}
        mailbox={email}
        open={dialog === "name"}
        onOpenChange={close}
      />
    </>
  )
}
