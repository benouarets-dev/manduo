"use client"

import { EyeIcon, PaperclipIcon, UnlinkIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"
import { toast } from "sonner"

import { assignMailToTicket, getMailMessage } from "./mail-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import type { MailMessage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

export type TicketOption = { value: string; label: string }

/** Richtung und Status einer E-Mail als Badge. */
export function MailDirection({ mail }: { mail: MailMessage }) {
  if (mail.status === "failed")
    return <Badge variant="destructive">Fehlgeschlagen</Badge>
  return mail.direction === "incoming" ? (
    <Badge variant="secondary">Eingang</Badge>
  ) : (
    <Badge variant="outline">Gesendet</Badge>
  )
}

/** Eine E-Mail mit Kopfdaten, bereinigtem Inhalt (abgeschottet, ohne Skripte) und, mit
 * Ticketliste, der Zuordnung zu einem Ticket. */
function MailDialog({
  mail,
  tickets,
  open,
  onOpenChange,
}: {
  mail: MailMessage
  tickets?: TicketOption[]
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [full, setFull] = React.useState<MailMessage | null>(null)
  React.useEffect(() => {
    if (!open || full) return
    let current = true
    void getMailMessage(mail.id).then((m) => current && setFull(m))
    return () => {
      current = false
    }
  }, [open, full, mail.id])
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle className="pr-8">
            {mail.subject || "(ohne Betreff)"}
          </DialogTitle>
          <DialogDescription>
            {formatDateTime(mail.occurredAt)} ·{" "}
            {mail.direction === "incoming" ? "Eingang in" : "Gesendet über"}{" "}
            {mail.mailbox}
          </DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[6rem_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
          <dt className="text-muted-foreground">Von</dt>
          <dd className="truncate">
            {mail.fromName
              ? `${mail.fromName} <${mail.fromAddress}>`
              : mail.fromAddress}
          </dd>
          <dt className="text-muted-foreground">An</dt>
          <dd className="truncate">{mail.to.join(", ")}</dd>
          {mail.cc.length > 0 && (
            <>
              <dt className="text-muted-foreground">CC</dt>
              <dd className="truncate">{mail.cc.join(", ")}</dd>
            </>
          )}
          {mail.direction === "outgoing" && mail.sentBy && (
            <>
              <dt className="text-muted-foreground">Gesendet von</dt>
              <dd className="truncate">{mail.sentBy}</dd>
            </>
          )}
          {mail.attachments.length > 0 && (
            <>
              <dt className="text-muted-foreground">Anhänge</dt>
              <dd>{mail.attachments.map((a) => a.name).join(", ")}</dd>
            </>
          )}
          <dt className="text-muted-foreground">Message-ID</dt>
          <dd className="truncate font-mono text-xs">
            {mail.internetMessageId || "–"}
          </dd>
        </dl>
        {mail.error && <p className="text-sm text-destructive">{mail.error}</p>}
        {full ? (
          <iframe
            title="Inhalt der E-Mail"
            sandbox=""
            srcDoc={`<!doctype html><meta charset="utf-8"><body style="font-family:system-ui,sans-serif;font-size:14px;margin:16px;color:#111;background:#fff">${full.html ?? ""}</body>`}
            className="h-[24rem] w-full rounded-lg border bg-white"
          />
        ) : (
          <div className="flex h-40 items-center justify-center">
            <Spinner />
          </div>
        )}
        {tickets && <TicketAssignment mail={mail} tickets={tickets} />}
      </DialogContent>
    </Dialog>
  )
}

/** Betreff als Link: öffnet die E-Mail samt Ticket-Zuordnung. */
export function MailSubjectButton({
  mail,
  tickets,
}: {
  mail: MailMessage
  tickets: TicketOption[]
}) {
  const [open, setOpen] = React.useState(false)
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex max-w-md min-w-0 items-center gap-1.5 text-left font-medium hover:underline"
      >
        <span className="truncate">{mail.subject || "(ohne Betreff)"}</span>
        <AttachmentHint mail={mail} />
      </button>
      <MailDialog
        mail={mail}
        tickets={tickets}
        open={open}
        onOpenChange={setOpen}
      />
    </>
  )
}

/** Augen-Symbol, das die E-Mail ohne Zuordnung zeigt, etwa im Ticket. */
export function MailViewButton({ mail }: { mail: MailMessage }) {
  const [open, setOpen] = React.useState(false)
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={`E-Mail „${mail.subject}“ ansehen`}
        title="Ansehen"
        onClick={() => setOpen(true)}
      >
        <EyeIcon aria-hidden />
      </Button>
      <MailDialog mail={mail} open={open} onOpenChange={setOpen} />
    </>
  )
}

/** Ticket der E-Mail: zuordnen, ändern oder lösen. */
function TicketAssignment({
  mail,
  tickets,
}: {
  mail: MailMessage
  tickets: TicketOption[]
}) {
  const [choice, setChoice] = React.useState<TicketOption | null>(
    tickets.find((t) => t.value === mail.ticketId) ?? null
  )
  const [pending, start] = React.useTransition()
  const assign = (ticketId: string | null) =>
    start(async () => {
      const state = await assignMailToTicket(mail.id, ticketId)
      if (state.error || state.errors) {
        toast.error(
          state.error ??
            Object.values(state.errors ?? {})[0] ??
            "Zuordnung fehlgeschlagen."
        )
        return
      }
      toast.success(
        ticketId ? "E-Mail dem Ticket zugeordnet" : "Zuordnung gelöst"
      )
      if (!ticketId) setChoice(null)
    })
  return (
    <div className="flex flex-wrap items-end gap-2 rounded-lg border bg-muted/30 p-3">
      <div className="grid min-w-64 flex-1 gap-1.5">
        <span className="text-sm font-medium">Ticket</span>
        <Combobox
          items={tickets}
          value={choice}
          onValueChange={(option) => setChoice(option ?? null)}
        >
          <ComboboxInput
            className="w-full"
            placeholder="Ticket suchen (Nummer, Betreff, Kunde) …"
          />
          <ComboboxContent>
            <ComboboxEmpty>Kein Ticket gefunden.</ComboboxEmpty>
            <ComboboxList className="max-h-64">
              {(option: TicketOption) => (
                <ComboboxItem key={option.value} value={option}>
                  {option.label}
                </ComboboxItem>
              )}
            </ComboboxList>
          </ComboboxContent>
        </Combobox>
      </div>
      {mail.ticketId && (
        <Button
          type="button"
          variant="ghost"
          disabled={pending}
          onClick={() => assign(null)}
        >
          <UnlinkIcon aria-hidden /> Lösen
        </Button>
      )}
      <Button
        type="button"
        disabled={pending || !choice || choice.value === mail.ticketId}
        onClick={() => choice && assign(choice.value)}
      >
        {pending && <Spinner />}
        Zuordnen
      </Button>
    </div>
  )
}

/** Ticketnummer der E-Mail als Link, sonst leer. */
export function MailTicketLink({ mail }: { mail: MailMessage }) {
  if (!mail.ticketId) return null
  return (
    <Link
      href={`/tickets/${mail.ticketId}`}
      className="text-sm font-medium text-kumo-link hover:underline"
      title={mail.ticketSubject}
    >
      {mail.ticketNumber}
    </Link>
  )
}

export function AttachmentHint({ mail }: { mail: MailMessage }) {
  if (mail.attachments.length === 0) return null
  return (
    <PaperclipIcon
      aria-label={`${mail.attachments.length} Anhang/Anhänge`}
      className="size-3.5 shrink-0 text-muted-foreground"
    />
  )
}
