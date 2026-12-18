"use client"

import { SlidersHorizontalIcon, XIcon } from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"

import { SavedViews } from "@/components/saved-views"
import { SearchField } from "@/components/search-field"
import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover"
import {
  fieldName,
  listFilters,
  type Filter,
  type ListName,
} from "@/lib/filters"
import { cn } from "@/lib/utils"

/** Rahmen der Such- und Filterleiste; auch für Listen, die lokal filtern. */
export function ToolbarFrame({
  className,
  ...props
}: React.ComponentProps<"form">) {
  return (
    <form
      role="search"
      className={cn(
        // Auch am Handy eine Zeile: Suche nimmt den Platz, Filter und Ansichten werden zu Symbolen.
        "flex flex-row items-center gap-2",
        className
      )}
      {...props}
    />
  )
}

/** Suche und Filter über einer Liste; der Stand steht in der Adresse. */
export function ListToolbar({
  list,
  param = "page",
  extraFilters = [],
}: {
  list: ListName
  param?: string
  extraFilters?: Filter[]
}) {
  const router = useRouter()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const [pending, start] = React.useTransition()
  const { placeholder, filters: standardFilters } = listFilters(list)
  const filters = [...standardFilters, ...extraFilters]
  const value = (name: string) => searchParams.get(fieldName(param, name)) ?? ""
  const activeFilters = filters.filter(({ name }) => value(name) !== "")

  // Ändert sich die Suche von außen (Zurück, Ansicht, Löschen), zieht das Feld nach.
  // Kein Neuaufbau per key: Nach Enter bliebe der Fokus sonst nicht im Feld.
  const search = React.useRef<HTMLInputElement>(null)
  const query = value("q")
  React.useEffect(() => {
    const input = search.current
    if (input && input.value.trim() !== query) input.value = query
  }, [query])

  function apply(changes: Record<string, string>) {
    const params = new URLSearchParams(searchParams)
    for (const [name, next] of Object.entries(changes)) {
      if (next) params.set(fieldName(param, name), next)
      else params.delete(fieldName(param, name))
    }
    params.delete(param)
    const query = params.toString()
    start(() =>
      router.replace(query ? `${pathname}?${query}` : pathname, {
        scroll: false,
      })
    )
  }

  return (
    <div className="flex flex-col gap-2" aria-busy={pending}>
      <ToolbarFrame
        onSubmit={(event) => {
          event.preventDefault()
          const q = new FormData(event.currentTarget).get("q")
          apply({ q: String(q ?? "").trim() })
        }}
      >
        <SearchField
          ref={search}
          name="q"
          defaultValue={value("q")}
          placeholder={placeholder}
          maxLength={200}
          enterKeyHint="search"
          onChange={(event) => {
            if (event.target.value === "" && value("q")) apply({ q: "" })
          }}
        />
        <div className="flex shrink-0 items-center gap-2">
          {value("q") && (
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label="Suche löschen"
              title="Suche löschen"
              onClick={() => apply({ q: "" })}
            >
              <XIcon aria-hidden />
            </Button>
          )}
          {filters.length > 0 && (
            <Popover>
              <PopoverTrigger
                render={<Button type="button" variant="outline" />}
              >
                <SlidersHorizontalIcon aria-hidden />
                <span className="max-sm:sr-only">Filter</span>
              </PopoverTrigger>
              <PopoverContent align="end" className="gap-3 overflow-y-auto p-3">
                <PopoverTitle>Filter</PopoverTitle>
                {filters.map(({ name, label, options }) => (
                  <label key={name} className="grid gap-1 text-sm font-medium">
                    {label}
                    <select
                      className="h-9 w-full rounded-md border bg-background px-2 font-normal text-foreground focus-visible:outline-2 focus-visible:outline-ring"
                      value={value(name)}
                      onChange={(event) =>
                        apply({ [name]: event.target.value })
                      }
                    >
                      <option value="">
                        {name === "archived"
                          ? "Nicht archiviert"
                          : name === "sort"
                            ? "Standard"
                            : "Alle"}
                      </option>
                      {options.map(([option, label]) => (
                        <option key={option} value={option}>
                          {label}
                        </option>
                      ))}
                    </select>
                  </label>
                ))}
              </PopoverContent>
            </Popover>
          )}
          <SavedViews list={list} pageParam={param} />
        </div>
      </ToolbarFrame>
      {activeFilters.length > 0 && (
        <div
          role="group"
          aria-label="Aktive Filter"
          className="flex flex-wrap gap-1.5"
        >
          {activeFilters.map(({ name, label, options }) => {
            const selected = options.find(([option]) => option === value(name))
            return (
              <Button
                key={name}
                type="button"
                variant="secondary"
                size="sm"
                className="rounded-full"
                aria-label={`Filter ${label} entfernen`}
                onClick={() => apply({ [name]: "" })}
              >
                {selected?.[1] ?? label}
                <XIcon aria-hidden />
              </Button>
            )
          })}
          {activeFilters.length > 1 && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() =>
                apply(
                  Object.fromEntries(
                    activeFilters.map(({ name }) => [name, ""])
                  )
                )
              }
            >
              Filter zurücksetzen
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
