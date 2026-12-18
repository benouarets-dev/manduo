"use client"

import { MailPlusIcon, UnlinkIcon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { assignMailToTicket } from "./mail-actions"
import { AttachmentHint, MailDirection, MailViewButton } from "./mail-log"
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
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import type { MailMessage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

type Option = { value: string; label: string }

/** E-Mails eines Tickets; weitere aus dem Protokoll lassen sich nachträglich zuordnen. */
export function TicketMails({
  ticketId,
  mails,
  unassigned,
  canWrite,
}: {
  ticketId: string
  mails: MailMessage[]
  unassigned: MailMessage[]
  canWrite: boolean
}) {
  const [open, setOpen] = React.useState(false)
  const [choice, setChoice] = React.useState<Option | null>(null)
  const [pending, start] = React.useTransition()
  const options = unassigned.map((m) => ({
    value: m.id,
    label: `${formatDateTime(m.occurredAt)} · ${m.direction === "incoming" ? m.fromAddress : m.to.join(", ")} · ${m.subject || "(ohne Betreff)"}`,
  }))

  const assign = (id: string, ticket: string | null) =>
    start(async () => {
      const state = await assignMailToTicket(id, ticket)
      if (state.error || state.errors) {
        toast.error(state.error ?? "Zuordnung fehlgeschlagen.")
        return
      }
      toast.success(ticket ? "E-Mail zugeordnet." : "Zuordnung gelöst.")
      setOpen(false)
      setChoice(null)
    })

  if (mails.length === 0 && !canWrite) return null
  return (
    <section
      className="rounded-xl border bg-card"
      aria-labelledby="ticket-mails"
    >
      <div className="flex items-center justify-between gap-2 border-b px-4 py-3">
        <h2 id="ticket-mails" className="text-sm font-semibold">
          E-Mails
        </h2>
        {canWrite && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setOpen(true)}
          >
            <MailPlusIcon aria-hidden /> E-Mail zuordnen
          </Button>
        )}
      </div>
      {mails.length === 0 ? (
        <p className="px-4 py-6 text-center text-sm text-muted-foreground">
          Noch keine E-Mails. Antworten mit der Ticketnummer im Betreff oder auf
          zugeordnete E-Mails landen automatisch hier.
        </p>
      ) : (
        <ul className="divide-y">
          {mails.map((m) => (
            <li key={m.id} className="flex items-center gap-3 px-4 py-2.5">
              <MailDirection mail={m} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5">
                  <span className="truncate text-sm font-medium">
                    {m.subject || "(ohne Betreff)"}
                  </span>
                  <AttachmentHint mail={m} />
                </div>
                <div className="truncate text-xs text-muted-foreground">
                  {formatDateTime(m.occurredAt)} ·{" "}
                  {m.direction === "incoming"
                    ? `von ${m.fromName || m.fromAddress}`
                    : `an ${m.to.join(", ")}`}
                  {m.assignedManually && " · manuell zugeordnet"}
                </div>
              </div>
              <MailViewButton mail={m} />
              {canWrite && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Zuordnung lösen"
                  title="Zuordnung lösen"
                  disabled={pending}
                  onClick={() => assign(m.id, null)}
                >
                  <UnlinkIcon aria-hidden />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>E-Mail zuordnen</DialogTitle>
            <DialogDescription>
              Wähle eine E-Mail aus dem Protokoll, die noch keinem Ticket
              zugeordnet ist.
            </DialogDescription>
          </DialogHeader>
          <Combobox
            items={options}
            value={choice}
            onValueChange={(o) => setChoice(o ?? null)}
          >
            <ComboboxInput
              className="w-full"
              placeholder="Betreff oder Adresse suchen …"
            />
            <ComboboxContent>
              <ComboboxEmpty>Keine offene E-Mail gefunden.</ComboboxEmpty>
              <ComboboxList className="max-h-72">
                {(option: Option) => (
                  <ComboboxItem key={option.value} value={option}>
                    <span className="truncate">{option.label}</span>
                  </ComboboxItem>
                )}
              </ComboboxList>
            </ComboboxContent>
          </Combobox>
          <DialogFooter>
            <Button
              type="button"
              disabled={pending || !choice}
              onClick={() => choice && assign(choice.value, ticketId)}
            >
              {pending && <Spinner />}
              Zuordnen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}
