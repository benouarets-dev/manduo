"use client"

import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  ArrowDownLeftIcon,
  ArrowUpRightIcon,
  EllipsisIcon,
  PencilIcon,
} from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { archiveArticle } from "./article-actions"
import { ArticleDialog } from "./article-dialog"
import { InventoryMovementDialog } from "./inventory-dialogs"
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
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"
import type { Article, ArticleCategory, Warehouse } from "@/lib/api"

/** Aktionen eines Artikels in einem Menü: bearbeiten, Lager buchen, archivieren. */
export function ArticleRowMenu({
  article,
  allArticles,
  categories,
  warehouses,
  canEdit,
  canBookStock,
}: {
  article: Article
  allArticles: Article[]
  categories: ArticleCategory[]
  warehouses: Warehouse[]
  canEdit: boolean
  canBookStock: boolean
}) {
  const archived = !!article.archivedAt
  const [dialog, setDialog] = React.useState<
    "" | "edit" | "in" | "out" | "archive"
  >("")
  const [pending, start] = React.useTransition()
  const close = (open: boolean) => !open && setDialog("")
  const stock = !archived && canBookStock && warehouses.length > 0

  const setArchived = (archive: boolean) =>
    start(async () => {
      const state = await archiveArticle(article.id, article.version, archive)
      if (state.error) toast.error(state.error)
      else
        toast.success(
          archive ? "Artikel archiviert." : "Artikel wiederhergestellt."
        )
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
              aria-label={`Aktionen für ${article.name}`}
              disabled={pending}
            />
          }
        >
          {pending ? <Spinner /> : <EllipsisIcon aria-hidden />}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-52">
          {canEdit && !archived && (
            <DropdownMenuItem onClick={() => setDialog("edit")}>
              <PencilIcon aria-hidden /> Bearbeiten
            </DropdownMenuItem>
          )}
          {stock && (
            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => setDialog("in")}>
                <ArrowDownLeftIcon aria-hidden /> Wareneingang buchen
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => setDialog("out")}>
                <ArrowUpRightIcon aria-hidden /> Warenausgang buchen
              </DropdownMenuItem>
            </DropdownMenuGroup>
          )}
          {canEdit && (
            <>
              {(stock || !archived) && <DropdownMenuSeparator />}
              {archived ? (
                <DropdownMenuItem onClick={() => setArchived(false)}>
                  <ArchiveRestoreIcon aria-hidden /> Wiederherstellen
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDialog("archive")}
                >
                  <ArchiveIcon aria-hidden /> Archivieren
                </DropdownMenuItem>
              )}
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      {dialog === "edit" && (
        <ArticleDialog
          article={article}
          categories={categories}
          open
          onOpenChange={close}
          hideTrigger
        />
      )}
      {(dialog === "in" || dialog === "out") && (
        <InventoryMovementDialog
          articles={allArticles}
          warehouses={warehouses}
          initialKind={dialog}
          initialArticleId={article.id}
          open
          onOpenChange={close}
          hideTrigger
        />
      )}
      <AlertDialog open={dialog === "archive"} onOpenChange={close}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>„{article.name}“ archivieren?</AlertDialogTitle>
            <AlertDialogDescription>
              Der Artikel wird aus der Angebotsauswahl entfernt und lässt sich
              später wiederherstellen.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => setArchived(true)}
            >
              Archivieren
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
