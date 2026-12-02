"use client"

import { CommandPalette } from "@cloudflare/kumo/components/command-palette"
import { SearchIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"

import { Kbd } from "@/components/ui/kbd"

/** A destination in the quick search. */
type SearchItem = { title: string; href: string; section: string }
type Group = { label: string; items: SearchItem[] }

const noSubscribe = () => () => {}
const isMac = () =>
  typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform)

/**
 * "Quick search" field in the sidebar: opens Kumo's command palette (also with ⌘K / Ctrl+K) to jump
 * to pages.
 */
export function CommandSearch({ items }: { items: SearchItem[] }) {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")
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

  const groups = React.useMemo(() => {
    const q = query.trim().toLowerCase()
    const matches = items.filter(
      (i) =>
        !q ||
        i.title.toLowerCase().includes(q) ||
        i.section.toLowerCase().includes(q)
    )
    const bySection = new Map<string, SearchItem[]>()
    for (const item of matches) {
      bySection.set(item.section, [
        ...(bySection.get(item.section) ?? []),
        item,
      ])
    }
    return [...bySection].map(([label, list]): Group => ({
      label,
      items: list,
    }))
  }, [items, query])

  const go = (item: SearchItem, newTab = false) => {
    setOpen(false)
    setQuery("")
    if (newTab) window.open(item.href, "_blank", "noopener")
    else router.push(item.href)
  }

  return (
    <>
      <button
        ref={shortcut}
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-9 w-full cursor-pointer items-center gap-2 rounded-lg bg-kumo-base px-3 text-sm text-kumo-subtle ring ring-kumo-line transition-colors group-data-[collapsible=icon]:hidden hover:text-kumo-default"
      >
        <SearchIcon className="size-4" />
        <span className="flex-1 text-left">Schnellsuche …</span>
        <Kbd>{mac ? "⌘K" : "Ctrl K"}</Kbd>
      </button>
      <CommandPalette.Root<Group, SearchItem>
        open={open}
        onOpenChange={(o) => {
          setOpen(o)
          if (!o) setQuery("")
        }}
        items={groups}
        value={query}
        onValueChange={setQuery}
        itemToStringValue={(g) => g.label}
        filter={() => true}
        onSelect={(item, { newTab }) => go(item, newTab)}
        getSelectableItems={(gs) => gs.flatMap((g) => g.items)}
      >
        <CommandPalette.Input placeholder="Schnellsuche …" />
        <CommandPalette.List>
          <CommandPalette.Results>
            {(group: Group) => (
              <CommandPalette.Group key={group.label} items={group.items}>
                <CommandPalette.GroupLabel>
                  {group.label}
                </CommandPalette.GroupLabel>
                <CommandPalette.Items>
                  {(item: SearchItem) => (
                    <CommandPalette.ResultItem
                      key={item.href}
                      title={item.title}
                      value={item}
                      onClick={(e) => go(item, e.metaKey || e.ctrlKey)}
                    />
                  )}
                </CommandPalette.Items>
              </CommandPalette.Group>
            )}
          </CommandPalette.Results>
          <CommandPalette.Empty>Nichts gefunden.</CommandPalette.Empty>
        </CommandPalette.List>
      </CommandPalette.Root>
    </>
  )
}
