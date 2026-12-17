"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { CornerDownLeftIcon, SearchIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"

import { Kbd } from "@/components/ui/kbd"
import { cn } from "@/lib/utils"

/** A destination in the quick search. */
type SearchItem = { title: string; href: string; section: string }

const noSubscribe = () => () => {}
const isMac = () =>
  typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform)

/**
 * "Quick search" field in the sidebar: opens a command palette (also with ⌘K / Ctrl+K) to jump to
 * pages. Arrow keys move, Enter opens, ⌘/Ctrl+Enter opens in a new tab.
 */
export function CommandSearch({ items }: { items: SearchItem[] }) {
  const router = useRouter()
  const listId = React.useId()
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")
  const [active, setActive] = React.useState(0)
  // The platform is only known in the browser; the server renders the Ctrl hint.
  const mac = React.useSyncExternalStore(noSubscribe, isMac, () => false)

  // Global shortcut, attached while the button is mounted (ref callback with cleanup).
  const shortcut = React.useCallback((node: HTMLButtonElement | null) => {
    if (!node) return
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault()
        setOpen((o) => !o)
      }
    }
    document.addEventListener("keydown", onKey)
    return () => document.removeEventListener("keydown", onKey)
  }, [])

  const matches = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    return items.filter(
      (i) =>
        !q ||
        i.title.toLowerCase().includes(q) ||
        i.section.toLowerCase().includes(q)
    )
  }, [items, query])

  const groups = React.useMemo(() => {
    const bySection = new Map<string, { item: SearchItem; index: number }[]>()
    matches.forEach((item, index) => {
      bySection.set(item.section, [
        ...(bySection.get(item.section) ?? []),
        { item, index },
      ])
    })
    return [...bySection]
  }, [matches])

  const current = Math.min(active, Math.max(0, matches.length - 1))

  function close() {
    setOpen(false)
    setQuery("")
    setActive(0)
  }

  function go(item: SearchItem, newTab = false) {
    close()
    if (newTab) window.open(item.href, "_blank", "noopener")
    else router.push(item.href)
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault()
      if (matches.length === 0) return
      const step = event.key === "ArrowDown" ? 1 : -1
      const next = (current + step + matches.length) % matches.length
      setActive(next)
      document
        .getElementById(`${listId}-${next}`)
        ?.scrollIntoView({ block: "nearest" })
    } else if (event.key === "Enter") {
      const item = matches[current]
      if (item) {
        event.preventDefault()
        go(item, event.metaKey || event.ctrlKey)
      }
    }
  }

  return (
    <>
      <button
        ref={shortcut}
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-8 w-full cursor-pointer items-center gap-2 rounded-md border border-sidebar-border bg-background px-2.5 text-[13px] text-muted-foreground shadow-xs transition-colors group-data-[collapsible=icon]:hidden hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/35 focus-visible:outline-none"
      >
        <SearchIcon aria-hidden className="size-4" />
        <span className="flex-1 text-left">Suchen …</span>
        <Kbd>{mac ? "⌘K" : "Ctrl K"}</Kbd>
      </button>
      <DialogPrimitive.Root
        open={open}
        onOpenChange={(o) => (o ? setOpen(true) : close())}
      >
        <DialogPrimitive.Portal>
          <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/30 data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
          <DialogPrimitive.Popup className="fixed top-[12vh] left-1/2 z-50 flex max-h-[min(32rem,76vh)] w-[min(36rem,calc(100vw-2rem))] -translate-x-1/2 flex-col overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-2xl outline-none data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95">
            <DialogPrimitive.Title className="sr-only">
              Schnellsuche
            </DialogPrimitive.Title>
            <div className="flex items-center gap-2 border-b px-4">
              <SearchIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <input
                autoFocus
                role="combobox"
                aria-expanded
                aria-controls={listId}
                aria-activedescendant={
                  matches.length ? `${listId}-${current}` : undefined
                }
                aria-label="Seite suchen"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value)
                  setActive(0)
                }}
                onKeyDown={onKeyDown}
                placeholder="Wohin möchtest du?"
                className="h-12 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
              />
              <Kbd>Esc</Kbd>
            </div>
            <div
              id={listId}
              role="listbox"
              aria-label="Treffer"
              className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-1.5"
            >
              {matches.length === 0 ? (
                <p className="px-3 py-8 text-center text-sm text-muted-foreground">
                  Nichts gefunden.
                </p>
              ) : (
                groups.map(([section, list]) => (
                  <div key={section} role="group" aria-label={section}>
                    <p className="px-2.5 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                      {section}
                    </p>
                    {list.map(({ item, index }) => (
                      <div
                        key={item.href}
                        id={`${listId}-${index}`}
                        role="option"
                        aria-selected={index === current}
                        onMouseMove={() => setActive(index)}
                        onClick={(e) => go(item, e.metaKey || e.ctrlKey)}
                        className={cn(
                          "flex h-9 cursor-pointer items-center gap-2 rounded-md px-2.5 text-sm",
                          index === current &&
                            "bg-accent text-accent-foreground"
                        )}
                      >
                        <span className="flex-1 truncate">{item.title}</span>
                        {index === current && (
                          <CornerDownLeftIcon
                            aria-hidden
                            className="size-3.5 text-muted-foreground"
                          />
                        )}
                      </div>
                    ))}
                  </div>
                ))
              )}
            </div>
          </DialogPrimitive.Popup>
        </DialogPrimitive.Portal>
      </DialogPrimitive.Root>
    </>
  )
}
