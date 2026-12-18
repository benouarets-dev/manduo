"use client"

import { BookmarkIcon, BookmarkPlusIcon, Trash2Icon } from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  createSavedView,
  deleteSavedView,
  listSavedViews,
  type SavedView,
} from "@/components/saved-views-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"

/** Sortierter Query-String ohne Seitenzahl, damit gleiche Filter gleich aussehen. */
function normalize(params: URLSearchParams, pageParam: string) {
  const copy = new URLSearchParams(params)
  copy.delete(pageParam)
  copy.sort()
  return copy.toString()
}

/** Gespeicherte Ansichten einer Liste: Suche und Filter unter einem Namen, je Mitarbeiter. */
export function SavedViews({
  list,
  pageParam,
}: {
  list: string
  pageParam: string
}) {
  const router = useRouter()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const [views, setViews] = React.useState<SavedView[] | null>(null)
  const [saving, setSaving] = React.useState(false)
  const [name, setName] = React.useState("")
  const current = normalize(searchParams, pageParam)

  React.useEffect(() => {
    let alive = true
    void listSavedViews(list).then((items) => {
      if (alive) setViews(items)
    })
    return () => {
      alive = false
    }
  }, [list])

  if (views === null) return null
  const active = views.find(
    (v) => normalize(new URLSearchParams(v.query), pageParam) === current
  )

  async function save() {
    const res = await createSavedView(list, name.trim(), current)
    if (!res.ok) {
      toast.error(
        res.errors?.name ?? res.error ?? "Das hat nicht funktioniert."
      )
      return
    }
    setSaving(false)
    setName("")
    setViews(await listSavedViews(list))
    toast.success("Ansicht gespeichert.")
  }

  async function remove(view: SavedView) {
    setViews((vs) => vs?.filter((v) => v.id !== view.id) ?? null)
    const res = await deleteSavedView(view.id)
    if (!res.ok) {
      toast.error(res.error || "Das hat nicht funktioniert.")
      setViews(await listSavedViews(list))
    }
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant={active ? "secondary" : "ghost"}
              className="gap-1.5"
              aria-label="Gespeicherte Ansichten"
            />
          }
        >
          <BookmarkIcon aria-hidden />
          <span className="max-w-32 truncate max-sm:sr-only">
            {active ? active.name : "Ansichten"}
          </span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-60">
          <DropdownMenuGroup>
            <DropdownMenuLabel>Gespeicherte Ansichten</DropdownMenuLabel>
            {views.length === 0 && (
              <p className="px-2 py-1.5 text-xs text-muted-foreground">
                Noch keine. Filter setzen und speichern.
              </p>
            )}
            {views.map((v) => (
              <div key={v.id} className="group/view relative">
                <DropdownMenuItem
                  className="pr-9"
                  onClick={() =>
                    router.replace(
                      v.query ? `${pathname}?${v.query}` : pathname,
                      { scroll: false }
                    )
                  }
                >
                  <span className="truncate">{v.name}</span>
                </DropdownMenuItem>
                <DropdownMenuItem
                  closeOnClick={false}
                  aria-label={`${v.name} löschen`}
                  onClick={() => remove(v)}
                  className="absolute top-1/2 right-1 size-6 -translate-y-1/2 justify-center p-0 text-muted-foreground opacity-0 group-hover/view:opacity-100 data-highlighted:opacity-100 pointer-coarse:opacity-100"
                >
                  <Trash2Icon aria-hidden />
                </DropdownMenuItem>
              </div>
            ))}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            disabled={current === "" || Boolean(active)}
            onClick={() => setSaving(true)}
          >
            <BookmarkPlusIcon aria-hidden /> Aktuelle Ansicht speichern
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={saving} onOpenChange={setSaving}>
        <DialogContent className="sm:max-w-sm">
          <form
            className="contents"
            onSubmit={(e) => {
              e.preventDefault()
              void save()
            }}
          >
            <DialogHeader>
              <DialogTitle>Ansicht speichern</DialogTitle>
              <DialogDescription>
                Suche und Filter dieser Liste unter einem Namen, nur für dich.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-1.5">
              <Label htmlFor="saved-view-name">Name</Label>
              <Input
                id="saved-view-name"
                autoFocus
                maxLength={60}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="z. B. Offene Rechnungen über 1.000 €"
              />
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setSaving(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={!name.trim()}>
                Speichern
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
