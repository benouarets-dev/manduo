"use client"

import { NativeSelect } from "@/components/ui/native-select"
import {
  ArrowUpDownIcon,
  CalendarIcon,
  KanbanIcon,
  ListFilterIcon,
  PlusIcon,
  SearchIcon,
  Settings2Icon,
  TableIcon,
  Trash2Icon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import { usePathname, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { BulkSelection } from "@/components/bulk-selection"
import { updateValues } from "@/components/objects/actions"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { cn } from "@/lib/utils"

import { createView, deleteView, saveView } from "./actions"
import { DatabaseBulkBar } from "./bulk-bar"
import { queryRecords } from "./query"
import { BoardLayout, CalendarLayout, TableLayout } from "./layouts"
import { apply, valueText } from "./logic"
import type {
  DbRecord,
  Filter,
  Property,
  Sort,
  ViewConfig,
  ViewDef,
} from "./types"
import { isArchivable } from "./types"

const layoutMeta: Record<
  ViewDef["layout"],
  { label: string; icon: LucideIcon }
> = {
  table: { label: "Tabelle", icon: TableIcon },
  board: { label: "Board", icon: KanbanIcon },
  calendar: { label: "Kalender", icon: CalendarIcon },
}

const saved = (view: ViewDef) => !view.id.startsWith("default-")

/**
 * Eine Objektliste als Datenbank wie in Notion: Ansichten als Reiter, Werkzeugleiste mit Filter,
 * Sortierung, Suche und Einstellungen, Darstellung als Tabelle, Board oder Kalender. Gespeicherte
 * Ansichten gelten für den ganzen Betrieb und speichern Änderungen selbst.
 */
export function ObjectDatabase({
  object,
  records,
  total,
  properties,
  defaults,
  views: initialViews,
  newAction,
  lead,
  extra,
  bulk,
}: {
  object: string
  records: DbRecord[]
  /** Gesamtzahl auf dem Server; mehr als geladen wird als Hinweis gezeigt. */
  total?: number
  properties: Property[]
  /** Eingebaute Ansichten, etwa „Alle“ und „Nach Status“. */
  defaults: ViewDef[]
  views: ViewDef[]
  /** Hauptaktion rechts, meist „Neu“. */
  newAction?: React.ReactNode
  /** Erster Reiter mit eigenem Inhalt, etwa die bisherige Liste mit Zeilenaktionen. */
  lead?: ExtraTab
  /** Zusätzliche Reiter mit eigenem Inhalt, etwa das Aufgaben-Board. */
  extra?: ExtraTab[]
  /**
   * Mehrfachauswahl mit „Archivieren“ in der Tabelle. Nur setzen, wenn der Nutzer das Objekt
   * archivieren darf; Objekte ohne Archiv bekommen ohnehin keine Checkboxen.
   */
  bulk?: { noun: [string, string] }
}) {
  const pathname = usePathname()
  const [views, setViews] = React.useState<ViewDef[]>([
    ...defaults,
    ...initialViews,
  ])
  // Aktive Ansicht aus ?v=, damit Links und Neuladen sie behalten (auch beim Server-Rendern).
  const params = useSearchParams()
  const [activeId, setActiveId] = React.useState(
    () => params.get("v") ?? lead?.id ?? defaults[0]?.id ?? ""
  )
  const [rows, setRows] = React.useState(records)
  const [count, setCount] = React.useState(total ?? records.length)
  const [loading, setLoading] = React.useState(false)
  const [, startTransition] = React.useTransition()
  const saveTimer = React.useRef<number | undefined>(undefined)

  // Neue Daten vom Server übernehmen (etwa nach dem Anlegen eines Datensatzes).
  const [source, setSource] = React.useState(records)
  if (source !== records) {
    setSource(records)
    setRows(records)
    setCount(total ?? records.length)
  }

  const extraTab = [...(lead ? [lead] : []), ...(extra ?? [])].find(
    (e) => e.id === activeId
  )
  const view = views.find((v) => v.id === activeId) ?? views[0]
  const byKey = new Map(properties.map((p) => [p.key, p]))
  const visible = properties.filter(
    (p) => !(view?.config.hidden ?? []).includes(p.key)
  )

  function select(id: string) {
    setActiveId(id)
    const url = new URL(window.location.href)
    url.searchParams.set("v", id)
    window.history.replaceState(null, "", url)
  }

  function change(next: Partial<ViewDef>) {
    if (!view) return
    const updated = {
      ...view,
      ...next,
      config: { ...view.config, ...next.config },
    }
    setViews((all) => all.map((v) => (v.id === view.id ? updated : v)))
    if (!saved(updated)) return
    window.clearTimeout(saveTimer.current)
    saveTimer.current = window.setTimeout(() => {
      startTransition(async () => {
        const result = await saveView(object, updated)
        if (!result.ok) toast.error(result.error)
      })
    }, 600)
  }

  const config = (next: ViewConfig) => change({ config: next })

  function addView(name: string, layout: ViewDef["layout"]) {
    const base = view?.config ?? {}
    const cfg: ViewConfig = {
      ...base,
      groupBy:
        layout === "board"
          ? (base.groupBy ?? properties.find((p) => p.type === "select")?.key)
          : base.groupBy,
      dateField:
        layout === "calendar"
          ? (base.dateField ?? properties.find((p) => p.type === "date")?.key)
          : base.dateField,
    }
    startTransition(async () => {
      const result = await createView(object, { name, layout, config: cfg })
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      const created = { ...result.data, config: result.data.config ?? {} }
      setViews((all) => [...all, created])
      select(created.id)
      toast.success(`Ansicht „${name}“ angelegt.`)
    })
  }

  function removeView() {
    if (!view || !saved(view)) return
    const gone = view
    startTransition(async () => {
      const result = await deleteView(object, gone.id)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setViews((all) => all.filter((v) => v.id !== gone.id))
      select(defaults[0]?.id ?? "")
      toast.success(`Ansicht „${gone.name}“ gelöscht.`)
    })
  }

  function move(record: DbRecord, value: string | null) {
    const groupBy = view?.config.groupBy
    const property = groupBy ? byKey.get(groupBy) : undefined
    if (!property?.custom || record.props[property.key] === value) return
    const before = record.props[property.key]
    setRows((all) =>
      all.map((r) =>
        r.id === record.id
          ? { ...r, props: { ...r.props, [property.key]: value ?? undefined } }
          : r
      )
    )
    startTransition(async () => {
      // Eigene Felder tragen in der Ansicht das Präfix „custom.“.
      const result = await updateValues(object, record.id, {
        [property.key.replace(/^custom\./, "")]: value,
      })
      if (!result.ok) {
        setRows((all) =>
          all.map((r) =>
            r.id === record.id
              ? { ...r, props: { ...r.props, [property.key]: before } }
              : r
          )
        )
        toast.error(result.error)
      }
    })
  }

  // Suche, Filter und Sortierung laufen auf dem Server, damit auch mehr als die geladenen
  // Datensätze erfasst werden. Im Browser wird sofort vorgefiltert, bis die Antwort da ist.
  const queryKey = view
    ? JSON.stringify({
        s: view.config.search ?? "",
        f: view.config.filters ?? [],
        o: view.config.sorts ?? [],
      })
    : ""
  const initialKey = React.useRef(JSON.stringify({ s: "", f: [], o: [] }))
  const latestQuery = React.useRef(queryKey)
  React.useEffect(() => {
    latestQuery.current = queryKey
    if (!view || queryKey === initialKey.current) return
    initialKey.current = ""
    const config = view.config
    const timer = window.setTimeout(async () => {
      setLoading(true)
      const page = await queryRecords(object, config)
      if (latestQuery.current !== queryKey) return
      setLoading(false)
      if (page) {
        setRows(page.items)
        setCount(page.total)
      } else {
        toast.error("Die Ansicht konnte nicht geladen werden.")
      }
    }, 250)
    return () => window.clearTimeout(timer)
    // view.config ist über queryKey abgedeckt.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [queryKey, object])

  function loadMore() {
    if (!view) return
    startTransition(async () => {
      const page = await queryRecords(object, view.config, rows.length)
      if (page) {
        setRows((all) => [...all, ...page.items])
        setCount(page.total)
      }
    })
  }

  const filtered = view ? apply(rows, properties, view.config) : rows
  const selectable = !!bulk && isArchivable(object)
  const groupBy = view?.config.groupBy
    ? byKey.get(view.config.groupBy)
    : undefined
  const dateField = view?.config.dateField
    ? byKey.get(view.config.dateField)
    : undefined

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b pb-2">
        <div
          // Am Handy seitlich scrollen wie in Notion, statt in mehrere Zeilen umzubrechen.
          className="flex max-w-full min-w-0 items-center gap-0.5 *:shrink-0 max-sm:-mx-4 max-sm:[scrollbar-width:none] max-sm:overflow-x-auto max-sm:px-4 sm:flex-wrap"
        >
          {/* Nur Tabs in der Tab-Liste; „Neue Ansicht“ steht als eigener Knopf daneben. */}
          <div
            role="tablist"
            aria-label="Ansichten"
            className="flex items-center gap-0.5 *:shrink-0 sm:flex-wrap"
          >
            {lead && (
              <ExtraButton
                tab={lead}
                active={lead.id === activeId}
                onSelect={select}
              />
            )}
            {views.map((v) => {
              const Icon = layoutMeta[v.layout].icon
              return (
                <button
                  key={v.id}
                  type="button"
                  role="tab"
                  aria-selected={!extraTab && v.id === view?.id}
                  onClick={() => select(v.id)}
                  className="inline-flex h-8 items-center gap-1.5 rounded-md px-2.5 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-selected:bg-accent aria-selected:font-medium aria-selected:text-foreground"
                >
                  <Icon aria-hidden className="size-4" />
                  {v.name}
                </button>
              )
            })}
            {extra?.map((e) => (
              <ExtraButton
                key={e.id}
                tab={e}
                active={e.id === activeId}
                onSelect={select}
              />
            ))}
          </div>
          <NewView onCreate={addView} />
        </div>
        {extraTab && newAction && <div className="ml-auto">{newAction}</div>}
        {!extraTab && view && (
          <div className="ml-auto flex items-center gap-0.5">
            <FilterMenu
              properties={properties}
              filters={view.config.filters ?? []}
              onChange={(filters) => config({ filters })}
            />
            <SortMenu
              properties={properties}
              sorts={view.config.sorts ?? []}
              onChange={(sorts) => config({ sorts })}
            />
            <SearchBox
              value={view.config.search ?? ""}
              onChange={(search) => config({ search })}
            />
            <ViewSettings
              view={view}
              properties={properties}
              saved={saved(view)}
              onChange={change}
              onDelete={removeView}
              onSaveAs={(name) => addView(name, view.layout)}
            />
            {newAction && <div className="ml-1.5">{newAction}</div>}
          </div>
        )}
      </div>

      {!extraTab && view && (view.config.filters?.length ?? 0) > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          {view.config.filters!.map((f, i) => (
            <span
              key={i}
              className="inline-flex h-7 items-center gap-1 rounded-full border px-2.5 text-xs"
            >
              <span className="text-muted-foreground">
                {f.field === "title" ? "Name" : byKey.get(f.field)?.name}
              </span>
              {filterLabel(f, byKey.get(f.field))}
              <button
                type="button"
                aria-label="Filter entfernen"
                onClick={() =>
                  config({
                    filters: view.config.filters!.filter((_, j) => j !== i),
                  })
                }
                className="ml-0.5 rounded-full text-muted-foreground hover:text-foreground"
              >
                <XIcon aria-hidden className="size-3" />
              </button>
            </span>
          ))}
        </div>
      )}

      {extraTab ? (
        extraTab.content
      ) : !view ? null : view.layout === "board" && groupBy ? (
        <BoardLayout
          records={filtered}
          properties={visible}
          groupBy={groupBy}
          onMove={groupBy.custom ? move : undefined}
        />
      ) : view.layout === "calendar" && dateField ? (
        <CalendarLayout records={filtered} dateField={dateField} />
      ) : view.layout !== "table" ? (
        <p className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          {view.layout === "board"
            ? "Wähle in den Einstellungen der Ansicht, wonach das Board gruppiert wird."
            : "Wähle in den Einstellungen der Ansicht ein Datumsfeld für den Kalender."}
        </p>
      ) : filtered.length === 0 ? (
        <p className="rounded-lg border border-dashed px-4 py-10 text-center text-sm text-muted-foreground">
          {rows.length === 0
            ? "Noch keine Einträge."
            : "Nichts passt zu Suche und Filtern."}
        </p>
      ) : (
        // Auswahl gilt je Ansicht und Abfrage; ändern sich Suche oder Filter, beginnt sie neu.
        <BulkSelection key={selectable ? `${view.id}:${queryKey}` : "off"}>
          {selectable && bulk && (
            <DatabaseBulkBar object={object} noun={bulk.noun} />
          )}
          <TableLayout
            records={filtered}
            properties={visible}
            selectable={selectable}
            sorts={view.config.sorts ?? []}
            onSort={(field) => {
              const current = view.config.sorts?.[0]
              config({
                sorts:
                  current?.field === field
                    ? current.dir === "asc"
                      ? [{ field, dir: "desc" }]
                      : []
                    : [{ field, dir: "asc" }],
              })
            }}
          />
        </BulkSelection>
      )}

      {!extraTab && (
        <div
          className="flex items-center gap-3 text-xs text-muted-foreground tabular-nums"
          aria-live="polite"
        >
          <span>
            {loading
              ? "Wird geladen …"
              : count === 1
                ? "1 Eintrag"
                : `${count} Einträge`}
            {!loading && count > rows.length && ` · ${rows.length} geladen`}
            <span className="sr-only"> auf {pathname}</span>
          </span>
          {!loading && count > rows.length && (
            <Button size="xs" variant="outline" onClick={loadMore}>
              Mehr laden
            </Button>
          )}
        </div>
      )}
    </div>
  )
}

type ExtraTab = {
  id: string
  name: string
  /** Fertiges Symbol-Element (Server-Komponenten dürfen keine Funktionen übergeben). */
  icon: React.ReactNode
  content: React.ReactNode
}

function ExtraButton({
  tab,
  active,
  onSelect,
}: {
  tab: ExtraTab
  active: boolean
  onSelect: (id: string) => void
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={() => onSelect(tab.id)}
      className="inline-flex h-8 items-center gap-1.5 rounded-md px-2.5 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-selected:bg-accent aria-selected:font-medium aria-selected:text-foreground"
    >
      <span aria-hidden className="[&_svg]:size-4">
        {tab.icon}
      </span>
      {tab.name}
    </button>
  )
}

function filterLabel(f: Filter, property?: Property) {
  switch (f.op) {
    case "empty":
      return "ist leer"
    case "not_empty":
      return "ist nicht leer"
    case "is":
      return `ist ${valueText(property, f.value)}`
    case "is_not":
      return `ist nicht ${valueText(property, f.value)}`
    case "contains":
      return `enthält „${f.value ?? ""}“`
  }
}

const tool =
  "inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/35 focus-visible:outline-none data-popup-open:bg-accent data-popup-open:text-foreground"

function NewView({
  onCreate,
}: {
  onCreate: (name: string, layout: ViewDef["layout"]) => void
}) {
  const [open, setOpen] = React.useState(false)
  const [name, setName] = React.useState("")
  const [layout, setLayout] = React.useState<ViewDef["layout"]>("table")
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={tool}
            aria-label="Ansicht hinzufügen"
          />
        }
      >
        <PlusIcon aria-hidden className="size-4" />
      </PopoverTrigger>
      <PopoverContent align="start" className="w-72">
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (!name.trim()) return
            onCreate(name.trim(), layout)
            setOpen(false)
            setName("")
          }}
        >
          <p className="text-sm font-medium">Neue Ansicht</p>
          <Input
            autoFocus
            aria-label="Name der Ansicht"
            placeholder="z. B. Nach Status"
            value={name}
            maxLength={80}
            onChange={(e) => setName(e.target.value)}
          />
          <div className="grid grid-cols-3 gap-1.5">
            {(Object.keys(layoutMeta) as ViewDef["layout"][]).map((l) => {
              const meta = layoutMeta[l]
              return (
                <button
                  key={l}
                  type="button"
                  aria-pressed={layout === l}
                  onClick={() => setLayout(l)}
                  className="flex flex-col items-center gap-1 rounded-md border py-2 text-xs transition-colors hover:bg-accent aria-pressed:border-foreground aria-pressed:bg-accent"
                >
                  <meta.icon aria-hidden className="size-4" />
                  {meta.label}
                </button>
              )
            })}
          </div>
          <Button type="submit" size="sm" disabled={!name.trim()}>
            Ansicht anlegen
          </Button>
        </form>
      </PopoverContent>
    </Popover>
  )
}

function FieldSelect({
  properties,
  value,
  onChange,
  only,
  label,
}: {
  properties: Property[]
  value: string
  onChange: (key: string) => void
  only?: (p: Property) => boolean
  label: string
}) {
  return (
    <NativeSelect
      aria-label={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className="w-full"
    >
      {!only && <option value="title">Name</option>}
      {properties.filter(only ?? (() => true)).map((p) => (
        <option key={p.key} value={p.key}>
          {p.name}
        </option>
      ))}
    </NativeSelect>
  )
}

function FilterMenu({
  properties,
  filters,
  onChange,
}: {
  properties: Property[]
  filters: Filter[]
  onChange: (filters: Filter[]) => void
}) {
  const [field, setField] = React.useState("title")
  const [op, setOp] = React.useState<Filter["op"]>("contains")
  const [value, setValue] = React.useState("")
  const property = properties.find((p) => p.key === field)
  const options = property?.options ?? []
  // Auswahl ohne feste Optionen (etwa Kategorien) filtert wie Text.
  const choice =
    (property?.type === "select" || property?.type === "multi_select") &&
    options.length > 0
  return (
    <Popover>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={cn(tool, filters.length && "text-foreground")}
            aria-label="Filter"
            title="Filter"
          />
        }
      >
        <ListFilterIcon aria-hidden className="size-4" />
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72">
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            const needsValue =
              op === "is" || op === "is_not" || op === "contains"
            const v = choice && needsValue && !value ? options[0] : value
            if (needsValue && !v) return
            onChange([
              ...filters,
              { field, op, value: needsValue ? v : undefined },
            ])
            setValue("")
          }}
        >
          <p className="text-sm font-medium">Filter hinzufügen</p>
          <FieldSelect
            label="Eigenschaft"
            properties={properties}
            value={field}
            onChange={(k) => {
              setField(k)
              const p = properties.find((x) => x.key === k)
              setOp(
                (p?.type === "select" || p?.type === "multi_select") &&
                  (p.options?.length ?? 0) > 0
                  ? "is"
                  : "contains"
              )
              setValue("")
            }}
          />
          <NativeSelect
            aria-label="Bedingung"
            value={op}
            onChange={(e) => setOp(e.target.value as Filter["op"])}
          >
            {choice ? (
              <>
                <option value="is">ist</option>
                <option value="is_not">ist nicht</option>
              </>
            ) : (
              <option value="contains">enthält</option>
            )}
            <option value="empty">ist leer</option>
            <option value="not_empty">ist nicht leer</option>
          </NativeSelect>
          {(op === "is" || op === "is_not") && choice ? (
            <NativeSelect
              aria-label="Wert"
              value={value || options[0]}
              onChange={(e) => setValue(e.target.value)}
            >
              {options.map((o) => (
                <option key={o} value={o}>
                  {property?.labels?.[o] ?? o}
                </option>
              ))}
            </NativeSelect>
          ) : op === "contains" ? (
            <Input
              aria-label="Wert"
              value={value}
              onChange={(e) => setValue(e.target.value)}
            />
          ) : null}
          <Button type="submit" size="sm">
            Filtern
          </Button>
          {filters.length > 0 && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => onChange([])}
            >
              Alle Filter entfernen
            </Button>
          )}
        </form>
      </PopoverContent>
    </Popover>
  )
}

function SortMenu({
  properties,
  sorts,
  onChange,
}: {
  properties: Property[]
  sorts: Sort[]
  onChange: (sorts: Sort[]) => void
}) {
  const current = sorts[0]
  return (
    <Popover>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={cn(tool, sorts.length && "text-foreground")}
            aria-label="Sortieren"
            title="Sortieren"
          />
        }
      >
        <ArrowUpDownIcon aria-hidden className="size-4" />
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64">
        <div className="flex flex-col gap-2">
          <p className="text-sm font-medium">Sortieren</p>
          <FieldSelect
            label="Sortieren nach"
            properties={properties}
            value={current?.field ?? "title"}
            onChange={(field) =>
              onChange([{ field, dir: current?.dir ?? "asc" }])
            }
          />
          <NativeSelect
            aria-label="Richtung"
            value={current?.dir ?? "asc"}
            onChange={(e) =>
              onChange([
                {
                  field: current?.field ?? "title",
                  dir: e.target.value as Sort["dir"],
                },
              ])
            }
          >
            <option value="asc">Aufsteigend</option>
            <option value="desc">Absteigend</option>
          </NativeSelect>
          {current && (
            <Button size="sm" variant="ghost" onClick={() => onChange([])}>
              Sortierung entfernen
            </Button>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}

function SearchBox({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const [open, setOpen] = React.useState(!!value)
  if (!open) {
    return (
      <button
        type="button"
        className={tool}
        aria-label="In der Ansicht suchen"
        title="Suchen"
        onClick={() => setOpen(true)}
      >
        <SearchIcon aria-hidden className="size-4" />
      </button>
    )
  }
  return (
    <div className="relative">
      <SearchIcon
        aria-hidden
        className="pointer-events-none absolute top-1/2 left-2 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <Input
        autoFocus
        aria-label="In der Ansicht suchen"
        placeholder="Suchen …"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onBlur={() => !value && setOpen(false)}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            onChange("")
            setOpen(false)
          }
        }}
        className="h-8 w-48 pl-7"
      />
    </div>
  )
}

function ViewSettings({
  view,
  properties,
  saved: isSaved,
  onChange,
  onDelete,
  onSaveAs,
}: {
  view: ViewDef
  properties: Property[]
  saved: boolean
  onChange: (next: Partial<ViewDef>) => void
  onDelete: () => void
  onSaveAs: (name: string) => void
}) {
  const [name, setName] = React.useState(view.name)
  const hidden = view.config.hidden ?? []
  return (
    <Popover>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={tool}
            aria-label="Einstellungen der Ansicht"
            title="Einstellungen der Ansicht"
          />
        }
      >
        <Settings2Icon aria-hidden className="size-4" />
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80">
        <div className="flex flex-col gap-3">
          {isSaved ? (
            <Input
              aria-label="Name der Ansicht"
              value={name}
              maxLength={80}
              onChange={(e) => setName(e.target.value)}
              onBlur={() =>
                name.trim() &&
                name !== view.name &&
                onChange({ name: name.trim() })
              }
              className="h-8"
            />
          ) : (
            <p className="text-sm font-medium">{view.name}</p>
          )}
          <div
            className="grid grid-cols-3 gap-1.5"
            role="group"
            aria-label="Darstellung"
          >
            {(Object.keys(layoutMeta) as ViewDef["layout"][]).map((l) => {
              const meta = layoutMeta[l]
              return (
                <button
                  key={l}
                  type="button"
                  aria-pressed={view.layout === l}
                  onClick={() =>
                    onChange({
                      layout: l,
                      config: {
                        groupBy:
                          l === "board"
                            ? (view.config.groupBy ??
                              properties.find((p) => p.type === "select")?.key)
                            : view.config.groupBy,
                        dateField:
                          l === "calendar"
                            ? (view.config.dateField ??
                              properties.find((p) => p.type === "date")?.key)
                            : view.config.dateField,
                      },
                    })
                  }
                  className="flex flex-col items-center gap-1 rounded-md border py-2 text-xs transition-colors hover:bg-accent aria-pressed:border-foreground aria-pressed:bg-accent"
                >
                  <meta.icon aria-hidden className="size-4" />
                  {meta.label}
                </button>
              )
            })}
          </div>
          {view.layout === "board" && (
            <label className="flex flex-col gap-1 text-xs text-muted-foreground">
              Gruppieren nach
              <FieldSelect
                label="Gruppieren nach"
                properties={properties}
                only={(p) => p.type === "select"}
                value={view.config.groupBy ?? ""}
                onChange={(groupBy) => onChange({ config: { groupBy } })}
              />
            </label>
          )}
          {view.layout === "calendar" && (
            <label className="flex flex-col gap-1 text-xs text-muted-foreground">
              Datumsfeld
              <FieldSelect
                label="Datumsfeld"
                properties={properties}
                only={(p) => p.type === "date"}
                value={view.config.dateField ?? ""}
                onChange={(dateField) => onChange({ config: { dateField } })}
              />
            </label>
          )}
          {view.layout !== "calendar" && (
            <fieldset className="flex flex-col gap-1">
              <legend className="mb-1 text-xs text-muted-foreground">
                Sichtbare Eigenschaften
              </legend>
              {properties.map((p) => (
                <label key={p.key} className="flex items-center gap-2 text-sm">
                  <Checkbox
                    checked={!hidden.includes(p.key)}
                    onCheckedChange={(on) =>
                      onChange({
                        config: {
                          hidden: on
                            ? hidden.filter((k) => k !== p.key)
                            : [...hidden, p.key],
                        },
                      })
                    }
                  />
                  {p.name}
                </label>
              ))}
            </fieldset>
          )}
          <div className="flex gap-2 border-t pt-3">
            {isSaved ? (
              <Button size="sm" variant="ghost" onClick={onDelete}>
                <Trash2Icon aria-hidden />
                Ansicht löschen
              </Button>
            ) : (
              <Button
                size="sm"
                variant="outline"
                onClick={() => onSaveAs(`${view.name} (Kopie)`)}
              >
                Als eigene Ansicht speichern
              </Button>
            )}
          </div>
        </div>
      </PopoverContent>
    </Popover>
  )
}
