"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { CornerDownLeftIcon, SearchIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"

import { searchEverything, type SearchHit } from "@/components/search-actions"
import { Kbd } from "@/components/ui/kbd"
import { Spinner } from "@/components/ui/spinner"
import { cn } from "@/lib/utils"

/** A destination in the quick search: a page, or a record found by full-text search. */
type SearchItem = {
  title: string
  href: string
  section: string
  detail?: string
}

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
  const [hits, setHits] = React.useState<{ query: string; items: SearchHit[] }>(
    { query: "", items: [] }
  )
  const [searching, setSearching] = React.useState(false)
  const latest = React.useRef("")

  // Volltext über Datensätze, kurz verzögert, damit nicht jeder Tastendruck abfragt.
  React.useEffect(() => {
    const q = query.trim()
    latest.current = q
    if (q.length < 2) return
    const timer = window.setTimeout(async () => {
      setSearching(true)
      try {
        const items = await searchEverything(q)
        if (latest.current === q) setHits({ query: q, items })
      } finally {
        if (latest.current === q) setSearching(false)
      }
    }, 220)
    return () => window.clearTimeout(timer)
  }, [query])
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
    const pages = items
      .filter(
        (i) =>
          !q ||
          i.title.toLowerCase().includes(q) ||
          i.section.toLowerCase().includes(q)
      )
      .map((i) => ({ ...i, section: q ? `Seiten · ${i.section}` : i.section }))
    const records: SearchItem[] =
      q.length >= 2 && hits.query === query.trim() ? hits.items : []
    // Datensätze zuerst: wer etwas Konkretes sucht, will meist dorthin.
    return [...records, ...(q ? pages.slice(0, 8) : pages)]
  }, [items, query, hits])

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
        className="flex h-[30px] w-full cursor-pointer items-center gap-2 rounded-md px-2 text-base text-sidebar-foreground transition-colors group-data-[collapsible=icon]:hidden hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-3 focus-visible:ring-ring/35 focus-visible:outline-none"
      >
        <SearchIcon aria-hidden className="size-4" />
        <span className="flex-1 text-left">Suchen</span>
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
                placeholder="Seiten, Kunden, Rechnungen, Tickets … durchsuchen"
                className="h-12 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
              />
              {searching ? (
                <Spinner className="size-4 text-muted-foreground" />
              ) : (
                <Kbd>Esc</Kbd>
              )}
            </div>
            <div
              id={listId}
              role="listbox"
              aria-label="Treffer"
              className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-1.5"
            >
              {matches.length === 0 ? (
                <p className="px-3 py-8 text-center text-sm text-muted-foreground">
                  {searching
                    ? "Suche läuft …"
                    : `Nichts gefunden für „${query.trim()}“.`}
                </p>
              ) : (
                groups.map(([section, list]) => (
                  <div key={section} role="group" aria-label={section}>
                    <p className="px-2.5 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                      {section}
                    </p>
                    {list.map(({ item, index }) => (
                      // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/interactive-supports-focus -- Combobox mit aria-activedescendant; der Fokus bleibt im Suchfeld
                      <div
                        key={`${item.section}:${item.href}`}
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
                        <span className="min-w-0 flex-1 truncate">
                          {item.title}
                          {item.detail && (
                            <span className="ml-2 text-muted-foreground">
                              {item.detail}
                            </span>
                          )}
                        </span>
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
