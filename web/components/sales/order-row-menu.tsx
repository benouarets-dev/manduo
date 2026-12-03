"use client"

import {
  BanIcon,
  CheckCircle2Icon,
  EllipsisIcon,
  FolderOpenIcon,
  FolderPlusIcon,
  PanelRightIcon,
} from "lucide-react"
import Link from "next/link"
import { useState } from "react"

import { ActionForm, SubmitButton } from "@/components/action-form"
import { RowDialogItem } from "@/components/row-dialogs"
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

import { changeOrder } from "./actions"

export function OrderRowMenu({
  id,
  number,
  active,
  projectId,
}: {
  id: string
  number: string
  active: boolean
  projectId?: string
}) {
  const [action, setAction] = useState<
    "project" | "complete" | "cancel" | null
  >(null)

  const dialogs = {
    project: {
      title: "Projekt erstellen",
      description: `Manduo legt ein Projekt für Auftrag ${number} an und übernimmt Titel, Kunde und Abrechnungsart.`,
    },
    complete: {
      title: "Auftrag abschließen",
      description: projectId
        ? `Auftrag ${number} und das verknüpfte Projekt werden abgeschlossen.`
        : `Auftrag ${number} wird abgeschlossen.`,
    },
    cancel: {
      title: "Auftrag stornieren",
      description: `Auftrag ${number} wird als storniert markiert.`,
    },
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${number}`}
            />
          }
        >
          <EllipsisIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <RowDialogItem name="details">
            <PanelRightIcon aria-hidden /> Details
          </RowDialogItem>
          {projectId ? (
            <DropdownMenuLinkItem
              render={<Link href={`/projects/${projectId}`} />}
            >
              <FolderOpenIcon aria-hidden /> Projekt öffnen
            </DropdownMenuLinkItem>
          ) : (
            active && (
              <DropdownMenuItem onClick={() => setAction("project")}>
                <FolderPlusIcon aria-hidden /> Projekt erstellen
              </DropdownMenuItem>
            )
          )}
          {active && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={() => setAction("complete")}>
                <CheckCircle2Icon aria-hidden /> Auftrag abschließen
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setAction("cancel")}
              >
                <BanIcon aria-hidden /> Auftrag stornieren
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog
        open={action !== null}
        onOpenChange={(open) => !open && setAction(null)}
      >
        {action && (
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{dialogs[action].title}</DialogTitle>
              <DialogDescription>
                {dialogs[action].description}
              </DialogDescription>
            </DialogHeader>
            <ActionForm
              key={action}
              action={changeOrder.bind(null, id, action)}
              submit={dialogs[action].title}
              onSuccess={() => setAction(null)}
              footer={
                <DialogFooter>
                  <DialogClose
                    render={<Button type="button" variant="outline" />}
                  >
                    Abbrechen
                  </DialogClose>
                  <SubmitButton
                    variant={action === "cancel" ? "destructive" : "default"}
                  >
                    {dialogs[action].title}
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
