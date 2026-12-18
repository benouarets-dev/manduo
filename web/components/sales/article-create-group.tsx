"use client"

import { ChevronDownIcon, PlusIcon } from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { createArticleCategory } from "@/components/sales/article-actions"
import { ArticleDialog } from "@/components/sales/article-dialog"
import type { ArticleCategory } from "@/lib/api"

/** Split-Button zum Anlegen von Artikeln und Kategorien. */
export function ArticleCreateGroup({
  categories,
  canCreateArticle,
  canCreateCategory,
  suggestedNumber,
}: {
  categories: ArticleCategory[]
  canCreateArticle: boolean
  canCreateCategory: boolean
  suggestedNumber?: string
}) {
  const [articleOpen, setArticleOpen] = React.useState(false)
  const [categoryOpen, setCategoryOpen] = React.useState(false)

  if (!canCreateArticle && !canCreateCategory) return null

  return (
    <>
      {canCreateArticle && canCreateCategory ? (
        <ButtonGroup aria-label="Artikel oder Kategorie anlegen">
          <Button
            type="button"
            data-shortcut="new"
            onClick={() => setArticleOpen(true)}
          >
            <PlusIcon aria-hidden />
            Artikel anlegen
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  size="icon"
                  className="w-8 border-l! border-primary-foreground/20"
                  aria-label="Weitere Anlageoptionen"
                >
                  <ChevronDownIcon aria-hidden />
                </Button>
              }
            />
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => setArticleOpen(true)}>
                Artikel anlegen
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => setCategoryOpen(true)}>
                Kategorie anlegen
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </ButtonGroup>
      ) : canCreateArticle ? (
        <Button
          type="button"
          data-shortcut="new"
          onClick={() => setArticleOpen(true)}
        >
          <PlusIcon aria-hidden />
          Artikel anlegen
        </Button>
      ) : (
        <Button type="button" onClick={() => setCategoryOpen(true)}>
          <PlusIcon aria-hidden />
          Kategorie anlegen
        </Button>
      )}

      {canCreateArticle && (
        <ArticleDialog
          key={suggestedNumber}
          categories={categories}
          suggestedNumber={suggestedNumber}
          open={articleOpen}
          onOpenChange={setArticleOpen}
          hideTrigger
        />
      )}

      {canCreateCategory && (
        <CreateDialog
          open={categoryOpen}
          onOpenChange={setCategoryOpen}
          hideTrigger
          trigger="Kategorie anlegen"
          title="Kategorie anlegen"
          description="Kategorien helfen beim Gruppieren und Filtern von Artikeln in Angeboten und Rechnungen."
          action={createArticleCategory}
          submit="Anlegen"
        >
          <TextField
            name="name"
            label="Name"
            placeholder="z. B. Beratung, Entwicklung, Material"
            maxLength={100}
            required
          />
          <TextField
            name="description"
            label="Beschreibung (optional)"
            placeholder="Kurze Einordnung für das Team"
            maxLength={500}
          />
        </CreateDialog>
      )}
    </>
  )
}
