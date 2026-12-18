"use client"

import { PackageIcon, PlusIcon, SearchIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"
import { cn } from "cn"

import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { popupRow, popupRowHighlight } from "@/components/ui/popup-styles"
import type { Article, Member } from "@/lib/api"
import { formatCents } from "@/lib/money"

import {
  type ComboboxOption,
  SearchableCombobox,
  StudioSection,
  SwitchRow,
} from "./studio-fields"

/**
 * Inventar-Artikel-Suchbox: Erlaubt ausschließlich das Hinzufügen von aktiven Artikeln aus dem Inventar.
 */
export function InventoryArticlePicker({
  articles,
  onSelect,
  triggerLabel = "Artikel aus Inventar hinzufügen",
  compact = false,
}: {
  articles: Article[]
  onSelect: (article: Article) => void
  triggerLabel?: string
  compact?: boolean
}) {
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")

  const activeArticles = React.useMemo(
    () => articles.filter((a) => !a.archivedAt),
    [articles]
  )
  const q = query.trim().toLowerCase()
  const filtered = q
    ? activeArticles.filter((a) =>
        `${a.number} ${a.name} ${a.description} ${a.categoryName ?? ""} je ${a.unit || "Stk"}`
          .toLowerCase()
          .includes(q)
      )
    : activeArticles

  if (activeArticles.length === 0) {
    return (
      <div className="rounded-lg border border-dashed bg-muted/20 p-3 text-xs text-muted-foreground">
        <p className="font-medium text-foreground">
          Noch keine Artikel im Inventar
        </p>
        <p className="mt-0.5 text-xs">
          Positionen können nur aus dem Inventar gewählt werden. Lege zuerst
          mindestens einen Artikel an.
        </p>
        <Button
          variant="outline"
          size="sm"
          className="mt-2 h-7 text-xs"
          nativeButton={false}
          render={<Link href="/articles" />}
        >
          <PackageIcon className="size-3.5" />
          Zum Inventar
        </Button>
      </div>
    )
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setQuery("")
      }}
    >
      <PopoverTrigger
        render={
          compact ? (
            <button
              type="button"
              className="inline-flex items-center gap-1 rounded-md border border-border bg-background/95 px-2 py-0.5 text-[10.5px] font-medium text-foreground shadow-xs hover:bg-muted"
            />
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-9 w-full justify-between rounded-lg px-3 text-xs"
            />
          )
        }
      >
        <span className="inline-flex items-center gap-1.5">
          <PlusIcon className="size-3.5" />
          {triggerLabel}
        </span>
        {!compact && <SearchIcon className="size-3.5 opacity-60" />}
      </PopoverTrigger>
      <PopoverContent
        align="start"
        sideOffset={6}
        className="w-[360px] gap-1 p-1"
      >
        <div className="flex items-center gap-2 rounded-md border bg-background px-2">
          <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Artikel suchen"
            placeholder="Nach Artikeln suchen …"
            autoFocus
            className="h-8 w-full bg-transparent text-xs outline-none placeholder:text-muted-foreground"
          />
        </div>
        <div className="max-h-64 overflow-y-auto">
          {filtered.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-muted-foreground">
              Kein passender Inventar-Artikel gefunden.
            </p>
          ) : (
            <ul>
              {filtered.map((art) => (
                <li key={art.id}>
                  <button
                    type="button"
                    onClick={() => {
                      onSelect(art)
                      setOpen(false)
                      setQuery("")
                    }}
                    className={cn(
                      popupRow,
                      popupRowHighlight,
                      "justify-between text-left hover:bg-accent hover:text-accent-foreground"
                    )}
                  >
                    <span
                      className="min-w-0 flex-1 truncate font-medium"
                      title={art.name}
                    >
                      {art.name}
                    </span>
                    <span className="shrink-0 text-right font-mono text-xs font-medium tabular-nums">
                      {formatCents(art.priceCents)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}

/**
 * Kopfzeilen- & Absender-Auswahl (Mitarbeiter mit externem Zeichen, Absenderzeile, Logo/Falzmarken/Fenster).
 */
export function HeaderSenderControls({
  members,
  selectedSenderName,
  selectedOurRef,
  onSelectSender,
  senderLinePresets,
  senderLine,
  onSenderLineChange,
  showLogo,
  onShowLogoChange,
  showFoldMarks,
  onShowFoldMarksChange,
  showEnvelopeWindow,
  onShowEnvelopeWindowChange,
  hideDisplayToggles = false,
}: {
  members: Member[]
  selectedSenderName: string
  selectedOurRef: string
  onSelectSender: (name: string, externalRef: string) => void
  senderLinePresets: { label: string; value: string }[]
  senderLine: string
  onSenderLineChange: (line: string) => void
  showLogo: boolean
  onShowLogoChange: (v: boolean) => void
  showFoldMarks: boolean
  onShowFoldMarksChange: (v: boolean) => void
  showEnvelopeWindow: boolean
  onShowEnvelopeWindowChange: (v: boolean) => void
  hideDisplayToggles?: boolean
}) {
  const memberOptions: ComboboxOption[] = members.map((m) => ({
    value: m.id,
    label: m.name,
    sublabel: m.email,
    badge: m.externalRef,
  }))
  const matchedMember = members.find(
    (m) =>
      (selectedOurRef && m.externalRef === selectedOurRef) ||
      m.name === selectedSenderName
  )

  return (
    <StudioSection title="Kopfzeile &amp; Absender">
      {members.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-xs font-medium text-muted-foreground">
            Absender / Bearbeiter
          </span>
          <SearchableCombobox
            ariaLabel="Absender / Bearbeiter wählen"
            options={memberOptions}
            value={matchedMember?.id ?? ""}
            onChange={(id) => {
              const m = members.find((item) => item.id === id)
              if (m) onSelectSender(m.name, m.externalRef)
            }}
            placeholder={selectedSenderName || "Mitarbeiter wählen …"}
            searchPlaceholder="Mitarbeiter oder Zeichen (z. B. BB-1000) suchen …"
          />
        </div>
      )}

      {senderLinePresets.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-xs font-medium text-muted-foreground">
            Kopfzeile / Absenderzeile
          </span>
          <SearchableCombobox
            ariaLabel="Absenderzeile wählen"
            options={senderLinePresets.map((p) => ({
              value: p.value,
              label: p.label,
              sublabel: p.value,
            }))}
            value={senderLine}
            onChange={onSenderLineChange}
            placeholder="Standard-Absenderzeile"
            searchPlaceholder="Absenderzeile suchen …"
          />
        </div>
      )}

      {!hideDisplayToggles && (
        <div className="flex flex-col divide-y pt-1">
          <SwitchRow
            label="Logo in Kopfzeile"
            checked={showLogo}
            onCheckedChange={onShowLogoChange}
          />
          <SwitchRow
            label="DIN-5008-Falzmarken"
            checked={showFoldMarks}
            onCheckedChange={onShowFoldMarksChange}
          />
          <SwitchRow
            label="Umschlagfenster prüfen"
            description="Zeigt das DIN-lang-Fenster als Hilfe"
            checked={showEnvelopeWindow}
            onCheckedChange={onShowEnvelopeWindowChange}
          />
        </div>
      )}
    </StudioSection>
  )
}
