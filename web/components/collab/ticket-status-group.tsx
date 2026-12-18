"use client"

import { ArchiveRestoreIcon, ChevronDownIcon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import { Spinner } from "@/components/ui/spinner"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { changeState, setTicketStatus } from "./actions"
import { ticketStatuses } from "./tickets"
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
import type { Ticket } from "@/lib/api"

export function TicketStatusGroup({
  ticket,
  archived,
}: {
  ticket: Ticket
  archived: boolean
}) {
  const [pending, startTransition] = React.useTransition()
  const [confirmArchive, setConfirmArchive] = React.useState(false)

  function updateStatus(next: Ticket["status"]) {
    if (next === ticket.status) return
    startTransition(async () => {
      const result = await setTicketStatus(
        ticket.id,
        ticket.version,
        next,
        ticket.priority,
        ticket.assigneeId
      )
      if (result.ok) toast.success("Gespeichert.")
      else toast.error(result.error ?? "Status konnte nicht geändert werden.")
    })
  }

  function updateArchive(action: "archive" | "restore") {
    startTransition(async () => {
      const result = await changeState("tickets", ticket.id, action)
      if (result.ok) toast.success("Gespeichert.")
      else toast.error(result.error ?? "Das hat nicht funktioniert.")
    })
  }

  if (archived) {
    return (
      <Button
        type="button"
        variant="outline"
        disabled={pending}
        onClick={() => updateArchive("restore")}
      >
        {pending ? <Spinner /> : <ArchiveRestoreIcon aria-hidden />}
        Wiederherstellen
      </Button>
    )
  }

  const closed = ticket.status === "closed"
  return (
    <>
      <ButtonGroup aria-label="Statuswechsel">
        <Button
          type="button"
          disabled={pending}
          onClick={() => updateStatus(closed ? "open" : "closed")}
        >
          {pending && <Spinner />}
          {closed ? "Wieder öffnen" : "Schließen"}
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                size="icon"
                className="w-8 border-l! border-primary-foreground/20"
                disabled={pending}
                aria-label="Status auswählen"
              >
                <ChevronDownIcon aria-hidden />
              </Button>
            }
          />
          <DropdownMenuContent align="end">
            <DropdownMenuGroup>
              <DropdownMenuLabel>Status wechseln</DropdownMenuLabel>
              <DropdownMenuRadioGroup
                value={ticket.status}
                onValueChange={(value) =>
                  updateStatus(value as Ticket["status"])
                }
              >
                {Object.entries(ticketStatuses).map(([value, [label]]) => (
                  <DropdownMenuRadioItem
                    key={value}
                    value={value}
                    disabled={pending}
                  >
                    {label}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              disabled={pending}
              onClick={() => setConfirmArchive(true)}
            >
              Archivieren
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>
      <AlertDialog open={confirmArchive} onOpenChange={setConfirmArchive}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Wirklich fortfahren?</AlertDialogTitle>
            <AlertDialogDescription>
              Das Ticket wird geschlossen und gesperrt.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                setConfirmArchive(false)
                updateArchive("archive")
              }}
            >
              Archivieren
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
