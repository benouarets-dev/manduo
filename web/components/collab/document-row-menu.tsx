"use client"

import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  DownloadIcon,
  EllipsisIcon,
  HistoryIcon,
  PencilIcon,
  Trash2Icon,
  UploadIcon,
} from "lucide-react"
import { useState } from "react"

import {
  changeState,
  deleteItem,
  updateDocument,
  uploadVersion,
} from "./actions"
import { VersionHistoryDialog } from "./version-history-dialog"
import { ActionForm, SubmitButton } from "@/components/action-form"
import { CreateDialog, type FormSection } from "@/components/create-dialog"
import { FileField } from "@/components/file-field"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { Document } from "@/lib/api"

type Confirm = "archive" | "restore" | "delete"

const confirms = {
  archive: {
    title: "Dokument archivieren",
    description: "Das Dokument ist danach für den Kunden nicht mehr sichtbar.",
  },
  restore: {
    title: "Dokument wiederherstellen",
    description: "Das Dokument ist danach wieder wie vorher sichtbar.",
  },
  delete: {
    title: "Dokument löschen",
    description: "Das Dokument wird mit allen Versionen endgültig gelöscht.",
  },
} as const

/** Aktionen einer Zeile der Dokumentliste, gebündelt in einem Menü. */
export function DocumentRowMenu({
  document,
  staff,
  canWrite,
  canDelete,
  editSections,
}: {
  document: Document
  staff?: boolean
  canWrite?: boolean
  canDelete?: boolean
  /** Schritte des Bearbeiten-Dialogs (nur Verwaltung). */
  editSections?: FormSection[]
}) {
  const [dialog, setDialog] = useState<
    "versions" | "upload" | "edit" | Confirm | null
  >(null)
  const close = () => setDialog(null)
  const active = !document.archivedAt

  const confirm =
    dialog === "archive" || dialog === "restore" || dialog === "delete"
      ? dialog
      : null

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${document.name}`}
            />
          }
        >
          <EllipsisIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuLinkItem
            render={<a href={`/documents/${document.id}/file`} download />}
          >
            <DownloadIcon aria-hidden /> Herunterladen
          </DropdownMenuLinkItem>
          <DropdownMenuItem onClick={() => setDialog("versions")}>
            <HistoryIcon aria-hidden /> Versionshistorie
          </DropdownMenuItem>
          {canWrite && active && (
            <DropdownMenuItem onClick={() => setDialog("upload")}>
              <UploadIcon aria-hidden /> Neue Version hochladen
            </DropdownMenuItem>
          )}
          {staff && canWrite && active && editSections && (
            <DropdownMenuItem onClick={() => setDialog("edit")}>
              <PencilIcon aria-hidden /> Bearbeiten
            </DropdownMenuItem>
          )}
          {staff && canWrite && (
            <>
              <DropdownMenuSeparator />
              {active ? (
                <DropdownMenuItem onClick={() => setDialog("archive")}>
                  <ArchiveIcon aria-hidden /> Archivieren
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem onClick={() => setDialog("restore")}>
                  <ArchiveRestoreIcon aria-hidden /> Wiederherstellen
                </DropdownMenuItem>
              )}
              {canDelete && !active && (
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDialog("delete")}
                >
                  <Trash2Icon aria-hidden /> Löschen
                </DropdownMenuItem>
              )}
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <VersionHistoryDialog
        document={document}
        open={dialog === "versions"}
        onOpenChange={(open) => !open && close()}
      />

      {canWrite && active && (
        <CreateDialog
          hideTrigger
          open={dialog === "upload"}
          onOpenChange={(open) => setDialog(open ? "upload" : null)}
          trigger="Neue Version hochladen"
          title={`Neue Version für „${document.name}“`}
          description="Aktuelle Version bleibt in der Historie vollständig erhalten."
          action={uploadVersion.bind(null, document.id)}
          submit="Neue Version hochladen"
        >
          <FileField required />
        </CreateDialog>
      )}

      {staff && canWrite && active && editSections && (
        <CreateDialog
          hideTrigger
          open={dialog === "edit"}
          onOpenChange={(open) => setDialog(open ? "edit" : null)}
          trigger="Bearbeiten"
          title={document.name}
          action={updateDocument.bind(null, document.id)}
          submit="Speichern"
          saveAnywhere
          sections={editSections}
        />
      )}

      <Dialog open={confirm !== null} onOpenChange={(open) => !open && close()}>
        {confirm && (
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{confirms[confirm].title}</DialogTitle>
              <DialogDescription>
                {confirms[confirm].description}
              </DialogDescription>
            </DialogHeader>
            <ActionForm
              key={confirm}
              action={
                confirm === "delete"
                  ? deleteItem.bind(null, "documents", document.id, null)
                  : changeState.bind(null, "documents", document.id, confirm)
              }
              submit={confirms[confirm].title}
              onSuccess={close}
              footer={
                <DialogFooter>
                  <DialogClose
                    render={<Button type="button" variant="outline" />}
                  >
                    Abbrechen
                  </DialogClose>
                  <SubmitButton
                    variant={confirm === "delete" ? "destructive" : "default"}
                  >
                    {confirms[confirm].title}
                  </SubmitButton>
                </DialogFooter>
              }
            />
          </DialogContent>
        )}
      </Dialog>
    </>
  )
}
