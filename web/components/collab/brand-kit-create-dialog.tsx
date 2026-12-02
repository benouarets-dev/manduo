"use client"

import { useState, useTransition } from "react"

import {
  enableBrandKit,
  searchBrandKitCandidates,
} from "@/components/collab/actions"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"

export type BrandKitCandidates = Awaited<
  ReturnType<typeof searchBrandKitCandidates>
>

export function BrandKitCreateDialog({
  open,
  onOpenChange,
  candidates,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  candidates: BrandKitCandidates
}) {
  const [search, setSearch] = useState("")
  const [result, setResult] = useState({
    search: "",
    page: 1,
    data: candidates,
  })
  const [selected, setSelected] =
    useState<NonNullable<BrandKitCandidates>["items"][number]>()
  const [pending, start] = useTransition()

  function load(term: string, page = 1) {
    start(async () => {
      setResult({
        search: term,
        page,
        data: await searchBrandKitCandidates(term, page),
      })
    })
  }

  const options = result.data?.items ?? []
  const choices =
    selected && !options.some(({ id }) => id === selected.id)
      ? [selected, ...options]
      : options

  return (
    <CreateDialog
      open={open}
      onOpenChange={onOpenChange}
      hideTrigger
      trigger="Brand-Kit anlegen"
      title="Brand-Kit anlegen"
      description="Wähle den Kunden aus und bestätige die Anlage."
      action={enableBrandKit}
      submit="Brand-Kit anlegen"
      sections={[
        {
          value: "kunde",
          label: "Kunde auswählen",
          content: (
            <>
              <div className="flex gap-2">
                <Input
                  type="search"
                  aria-label="Kunden suchen"
                  placeholder="Nach Name, Nummer, E-Mail oder Ort suchen …"
                  maxLength={200}
                  value={search}
                  disabled={pending}
                  onChange={(event) => setSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Enter") {
                      event.preventDefault()
                      if (!pending) load(search)
                    }
                  }}
                />
                <Button
                  type="button"
                  variant="outline"
                  disabled={pending}
                  onClick={() => load(search)}
                >
                  Suchen
                </Button>
              </div>
              <SelectField
                name="customerId"
                label="Kunde"
                required
                value={selected?.id ?? ""}
                onValueChange={(value) => setSelected(
                    choices.find(({ id }) => id === value)
                  )}
              >
                <option value="">Kunde auswählen …</option>
                {choices.map(({ id, displayName, number }) => (
                  <option key={id} value={id}>
                    {number ? `${displayName} · ${number}` : displayName}
                  </option>
                ))}
              </SelectField>
              {pending ? (
                <p role="status" className="text-sm text-muted-foreground">
                  Kunden werden geladen …
                </p>
              ) : !result.data ? (
                <p role="alert" className="text-sm text-destructive">
                  Die Kunden konnten nicht geladen werden.
                </p>
              ) : options.length === 0 ? (
                <p role="status" className="text-sm text-muted-foreground">
                  Keine Kunden ohne Brand-Kit gefunden.
                </p>
              ) : null}
              {result.data && result.data.total > 25 && (
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={pending || result.page === 1}
                    onClick={() => load(result.search, result.page - 1)}
                  >
                    Vorherige
                  </Button>
                  <span className="text-xs text-muted-foreground">
                    Seite {result.page}
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={pending || result.page * 25 >= result.data.total}
                    onClick={() => load(result.search, result.page + 1)}
                  >
                    Nächste
                  </Button>
                </div>
              )}
            </>
          ),
        },
        {
          value: "approval",
          label: "Anlage bestätigen",
          content: (
            <>
              <p className="text-sm">
                Brand-Kit für <strong>{selected?.displayName}</strong>
              </p>
              <p className="text-sm text-muted-foreground">
                Nach dem Anlegen erscheint das Brand-Kit in der Seitenleiste des
                Kundenportals.
              </p>
            </>
          ),
        },
      ]}
    />
  )
}
