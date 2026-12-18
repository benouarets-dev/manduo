"use client"

import { NewTabHint } from "@/components/new-tab-hint"
import {
  DownloadIcon,
  EllipsisIcon,
  EyeIcon,
  MailIcon,
  PencilIcon,
  PrinterIcon,
  SendIcon,
  Trash2Icon,
  FilesIcon,
} from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { deleteBusinessLetter } from "./letter-actions"
import { LetterCreateDialog } from "./letter-dialog"
import { DeliveryMenu } from "@/components/delivery-menu"
import type { DeliveryChannel } from "@/components/delivery-actions"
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
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"
import type { BusinessLetter } from "@/lib/api"

type EditProps = Omit<
  React.ComponentProps<typeof LetterCreateDialog>,
  "letter" | "open" | "onOpenChange"
>
type DeliveryProps = Pick<
  React.ComponentProps<typeof DeliveryMenu>,
  "email" | "recipient"
>

/** Alle Aktionen eines Geschäftsbriefs in einem Menü. */
export function LetterRowMenu({
  letter,
  edit,
  delivery,
  canDelete,
}: {
  letter: BusinessLetter
  /** Nur bei Entwürfen und mit Schreibrechten. */
  edit?: EditProps
  /** Absenden per E-Mail, Post oder manuell. */
  delivery?: DeliveryProps
  canDelete: boolean
}) {
  const [editing, setEditing] = React.useState(false)
  const [channel, setChannel] = React.useState<DeliveryChannel | null>(null)
  const [confirmDelete, setConfirmDelete] = React.useState(false)
  const [pending, start] = React.useTransition()
  const pdf = `/letters/${encodeURIComponent(letter.id)}/pdf`
  const draft = letter.status === "draft"

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${letter.number}`}
              disabled={pending}
            />
          }
        >
          {pending ? <Spinner /> : <EllipsisIcon aria-hidden />}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuGroup>
            {edit && draft && (
              <DropdownMenuItem onClick={() => setEditing(true)}>
                <PencilIcon aria-hidden /> Bearbeiten
              </DropdownMenuItem>
            )}
            {delivery && (
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <SendIcon aria-hidden /> Absenden
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent className="min-w-52">
                  <DropdownMenuItem onClick={() => setChannel("email")}>
                    <MailIcon aria-hidden /> Per E-Mail versenden
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => setChannel("post")}>
                    <PrinterIcon aria-hidden /> Per Post versenden
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => setChannel("manual")}>
                    <DownloadIcon aria-hidden /> Manuell versenden
                  </DropdownMenuItem>
                </DropdownMenuSubContent>
              </DropdownMenuSub>
            )}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuLinkItem
              render={
                <a href={`${pdf}?inline=1`} target="_blank" rel="noreferrer" />
              }
            >
              <EyeIcon aria-hidden /> PDF ansehen
              <NewTabHint />
            </DropdownMenuLinkItem>
            <DropdownMenuLinkItem render={<a href={pdf} download />}>
              <DownloadIcon aria-hidden /> PDF herunterladen
            </DropdownMenuLinkItem>
            {letter.batchId && (
              <DropdownMenuLinkItem
                render={
                  <a
                    href={`/letters/batch/${encodeURIComponent(letter.batchId)}/pdf`}
                    download
                  />
                }
              >
                <FilesIcon aria-hidden /> Sammeldruck-PDF (ganze Serie)
              </DropdownMenuLinkItem>
            )}
          </DropdownMenuGroup>
          {canDelete && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setConfirmDelete(true)}
              >
                <Trash2Icon aria-hidden /> Löschen
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      {editing && edit && (
        <LetterCreateDialog
          {...edit}
          letter={letter}
          open
          onOpenChange={(open) => !open && setEditing(false)}
        />
      )}
      {delivery && (
        <DeliveryMenu
          kind="letter"
          id={letter.id}
          draft={draft}
          pdfUrl={pdf}
          {...delivery}
          channel={channel}
          onChannelChange={setChannel}
        />
      )}
      <AlertDialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Schreiben {letter.number} löschen?
            </AlertDialogTitle>
            <AlertDialogDescription>
              Das Schreiben wird endgültig gelöscht.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() =>
                start(async () => {
                  const state = await deleteBusinessLetter(letter.id)
                  if (state.error) toast.error(state.error)
                  else toast.success("Schreiben gelöscht.")
                })
              }
            >
              Löschen
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
