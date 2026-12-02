"use client"

import { PlusIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { addOutlookMailbox, searchOutlookMailboxes } from "./outlook-actions"
import { SearchField } from "@/components/search-field"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import type { FormState } from "@/lib/form"
import type { OutlookMailbox } from "@/lib/api"

/**
 * Auswahl einer Shared Mailbox aus dem verbundenen Microsoft-365-Verzeichnis.
 * Ohne Angaben fügt sie einen Gruppenkalender hinzu.
 */
export function OutlookMailboxPicker({
  title = "Gruppenkalender hinzufügen",
  trigger = (
    <>
      <PlusIcon /> Gruppenkalender hinzufügen
    </>
  ),
  pickLabel = "Hinzufügen",
  search = searchOutlookMailboxes,
  pick = addOutlookMailbox,
  variant = "outline",
  open: controlledOpen,
  onOpenChange,
}: {
  title?: string
  trigger?: React.ReactNode
  pickLabel?: string
  search?: (
    query: string
  ) => Promise<{ items: OutlookMailbox[]; error?: string }>
  pick?: (mailbox: OutlookMailbox) => Promise<FormState>
  variant?: React.ComponentProps<typeof Button>["variant"]
  /** Von außen gesteuert, etwa aus einem Menü; dann ohne eigenen Knopf. */
  open?: boolean
  onOpenChange?: (open: boolean) => void
}) {
  const router = useRouter()
  const [ownOpen, setOwnOpen] = React.useState(false)
  const open = controlledOpen ?? ownOpen
  const setOpen = onOpenChange ?? setOwnOpen
  const [query, setQuery] = React.useState("")
  const [items, setItems] = React.useState<OutlookMailbox[]>([])
  const [error, setError] = React.useState("")
  const [loading, setLoading] = React.useState(false)
  const [adding, setAdding] = React.useState("")

  React.useEffect(() => {
    if (!open) return
    let current = true
    const timer = setTimeout(() => {
      setLoading(true)
      void search(query.trim()).then((res) => {
        if (!current) return
        setItems(res.items)
        setError(res.error ?? "")
        setLoading(false)
      })
    }, 250)
    return () => {
      current = false
      clearTimeout(timer)
    }
  }, [open, query, search])

  async function add(mailbox: OutlookMailbox) {
    setAdding(mailbox.mail)
    const state = await pick(mailbox)
    setAdding("")
    if (state.error || state.errors) {
      toast.error(
        state.error ??
          Object.values(state.errors ?? {})[0] ??
          "Postfach konnte nicht übernommen werden."
      )
      return
    }
    toast.success(`${mailbox.displayName || mailbox.mail} übernommen.`)
    setOpen(false)
    router.refresh()
  }

  return (
    <>
      {controlledOpen === undefined && (
        <Button size="sm" variant={variant} onClick={() => setOpen(true)}>
          {trigger}
        </Button>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
          <SearchField
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Postfach suchen …"
            autoFocus
          />
          <div className="max-h-80 min-h-24 overflow-y-auto">
            {loading ? (
              <div className="flex justify-center py-6">
                <Spinner />
              </div>
            ) : error ? (
              <p className="py-6 text-center text-sm text-destructive">
                {error}
              </p>
            ) : items.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">
                Keine Postfächer gefunden.
              </p>
            ) : (
              <ul className="divide-y">
                {items.map((m) => (
                  <li
                    key={m.mail}
                    className="flex items-center justify-between gap-3 py-2"
                  >
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium">
                        {m.displayName || m.mail}
                      </div>
                      <div className="truncate text-xs text-muted-foreground">
                        {m.mail}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={adding !== ""}
                      onClick={() => add(m)}
                    >
                      {adding === m.mail ? <Spinner /> : pickLabel}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
