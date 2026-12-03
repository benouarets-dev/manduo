"use client"

import { XIcon } from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"
import * as React from "react"

import { OptionSelect } from "@/components/option-select"
import { SavedViews } from "@/components/saved-views"
import { SearchField } from "@/components/search-field"
import { Button } from "@/components/ui/button"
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
        "flex flex-col gap-1 rounded-xl border bg-kumo-recessed p-1 md:flex-row md:items-center",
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
  const names = ["q", ...filters.map((filter) => filter.name)]
  const value = (name: string) => searchParams.get(fieldName(param, name)) ?? ""
  const active = names.some((name) => value(name) !== "")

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
    <ToolbarFrame
      aria-busy={pending}
      onSubmit={(event) => {
        event.preventDefault()
        const q = new FormData(event.currentTarget).get("q")
        apply({ q: String(q ?? "").trim() })
      }}
    >
      <SearchField
        key={value("q")}
        name="q"
        defaultValue={value("q")}
        placeholder={placeholder}
        maxLength={200}
        // Das Leeren-Kreuz des Suchfelds löst kein Absenden aus.
        onChange={(event) => {
          if (event.target.value === "" && value("q")) apply({ q: "" })
        }}
      />
      <div className="flex flex-wrap items-center gap-1">
        {filters.map((filter) => (
          <OptionSelect
            key={filter.name}
            aria-label={filter.label}
            className="w-auto min-w-36 flex-1 md:flex-none"
            value={value(filter.name)}
            onValueChange={(value) => apply({ [filter.name]: value })}
          >
            <option value="">{filter.label}</option>
            {filter.options.map(([option, label]) => (
              <option key={option} value={option}>
                {label}
              </option>
            ))}
          </OptionSelect>
        ))}
        {active && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="Suche und Filter zurücksetzen"
            onClick={() =>
              apply(Object.fromEntries(names.map((name) => [name, ""])))
            }
          >
            <XIcon />
          </Button>
        )}
        <SavedViews list={list} pageParam={param} />
      </div>
    </ToolbarFrame>
  )
}
