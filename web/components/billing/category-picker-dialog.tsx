"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  BriefcaseIcon,
  Building2Icon,
  CarIcon,
  ClockIcon,
  CoinsIcon,
  CpuIcon,
  LandmarkIcon,
  LayoutGridIcon,
  MegaphoneIcon,
  MessageSquareIcon,
  PackageIcon,
  PlaneIcon,
  SearchIcon,
  ShieldCheckIcon,
  StarIcon,
  WarehouseIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  SKR_CATEGORIES,
  SKR_EXPENSE_GROUPS,
  SKR_INCOME_GROUPS,
  skrCodeFor,
  type SKRCategory,
  type SKRCategoryGroup,
  type SKRChart,
} from "@/lib/skr-categories"

const GROUP_ICONS: Record<SKRCategoryGroup, LucideIcon> = {
  "Banken / Finanzen": LandmarkIcon,
  Betriebsbedarf: PackageIcon,
  Büro: BriefcaseIcon,
  "Dienstleistung / Beratung": MessageSquareIcon,
  Fahrzeug: CarIcon,
  "IT & Software": CpuIcon,
  Marketing: MegaphoneIcon,
  "Miete & Raum": Building2Icon,
  Reise: PlaneIcon,
  "Steuern & Versicherung": ShieldCheckIcon,
  "Waren & Material": WarehouseIcon,
  Erlöse: CoinsIcon,
}

const FAV_STORAGE_KEY = "manduo.skr.favorites.v1"
const RECENT_STORAGE_KEY = "manduo.skr.recent.v1"

function loadList(key: string, fallback: string[]): string[] {
  if (typeof window === "undefined") return fallback
  try {
    const raw = window.localStorage.getItem(key)
    if (!raw) return fallback
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed)
      ? parsed.filter((v): v is string => typeof v === "string")
      : fallback
  } catch {
    return fallback
  }
}

export function CategoryPickerDialog({
  open,
  onOpenChange,
  chart,
  voucherType,
  currentCategory,
  onSelect,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  chart: SKRChart
  voucherType: "expense" | "income"
  currentCategory?: string
  onSelect: (category: SKRCategory, accountCode: string) => void
}) {
  const [search, setSearch] = React.useState("")
  const [section, setSection] = React.useState<string>("favorites")
  const [selectedId, setSelectedId] = React.useState<string | null>(null)
  const [favorites, setFavorites] = React.useState<string[]>(() =>
    loadList(
      FAV_STORAGE_KEY,
      SKR_CATEGORIES.filter((c) => c.defaultFavorite).map((c) => c.id)
    )
  )
  const [recentIds, setRecentIds] = React.useState<string[]>(() =>
    loadList(RECENT_STORAGE_KEY, [])
  )

  const groups =
    voucherType === "income" ? SKR_INCOME_GROUPS : SKR_EXPENSE_GROUPS

  const toggleFavorite = (id: string, e: React.MouseEvent) => {
    e.stopPropagation()
    setFavorites((prev) => {
      const next = prev.includes(id)
        ? prev.filter((x) => x !== id)
        : [id, ...prev]
      try {
        window.localStorage.setItem(FAV_STORAGE_KEY, JSON.stringify(next))
      } catch {
        // ignore storage errors
      }
      return next
    })
  }

  const visibleCategories = React.useMemo(() => {
    const q = search.trim().toLowerCase()
    const base = SKR_CATEGORIES.filter((c) =>
      q ? true : c.voucherType === voucherType
    )

    if (q) {
      return base.filter(
        (c) =>
          c.name.toLowerCase().includes(q) ||
          c.description.toLowerCase().includes(q) ||
          c.group.toLowerCase().includes(q) ||
          c.skr04.includes(q) ||
          c.skr03.includes(q) ||
          c.keywords.some((k) => k.toLowerCase().includes(q))
      )
    }

    if (section === "favorites") {
      const favList = base.filter((c) => favorites.includes(c.id))
      return favList.length > 0 ? favList : base
    }
    if (section === "recent") {
      const recentList = recentIds
        .map((id) => base.find((c) => c.id === id))
        .filter((c): c is SKRCategory => Boolean(c))
      return recentList.length > 0 ? recentList : base.slice(0, 6)
    }
    if (section === "all") {
      return base
    }
    return base.filter((c) => c.group === section)
  }, [search, section, voucherType, favorites, recentIds])

  const selectedCategory = React.useMemo(() => {
    if (selectedId) {
      return SKR_CATEGORIES.find((c) => c.id === selectedId) ?? null
    }
    if (currentCategory) {
      return (
        SKR_CATEGORIES.find(
          (c) => c.name.toLowerCase() === currentCategory.toLowerCase()
        ) ?? null
      )
    }
    return null
  }, [selectedId, currentCategory])

  function confirmSelection(cat: SKRCategory) {
    const code = skrCodeFor(cat, chart)
    setRecentIds((prev) => {
      const next = [cat.id, ...prev.filter((id) => id !== cat.id)].slice(0, 12)
      try {
        window.localStorage.setItem(RECENT_STORAGE_KEY, JSON.stringify(next))
      } catch {
        // ignore
      }
      return next
    })
    onSelect(cat, code)
    onOpenChange(false)
  }

  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup className="fixed top-1/2 left-1/2 z-50 flex h-[min(86vh,720px)] w-[min(95vw,940px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none">
          {/* Header */}
          <div className="flex items-center justify-between gap-3 px-6 pt-5 pb-3">
            <div className="flex items-center gap-2.5">
              <h2 className="text-lg font-semibold">Kategorie auswählen</h2>
              <span className="rounded-md bg-muted px-2 py-0.5 font-mono text-xs font-medium text-muted-foreground">
                {chart}
              </span>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Schließen"
              onClick={() => onOpenChange(false)}
            >
              <XIcon className="size-4" />
            </Button>
          </div>

          {/* Suchfeld */}
          <div className="px-6 pb-4">
            <div className="relative">
              <SearchIcon className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                autoFocus
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Suche nach Stichwort, Kategorie oder Buchhaltungskonto (z. B. 6837, Software, Büro…)"
                className="pl-9"
              />
            </div>
          </div>

          {/* Hauptbereich: Linke Navigation + Rechte 2-Spalten-Karten */}
          <div className="grid min-h-0 flex-1 grid-cols-1 border-t md:grid-cols-[235px_1fr]">
            <aside className="hidden overflow-y-auto border-r bg-muted/20 p-3 md:block">
              <div className="px-2.5 pb-1.5 text-[11px] font-medium text-muted-foreground">
                Übersicht
              </div>
              <div className="flex flex-col gap-0.5">
                {[
                  { key: "favorites", label: "Favoriten", icon: StarIcon },
                  {
                    key: "recent",
                    label: "Zuletzt verwendet",
                    icon: ClockIcon,
                  },
                  {
                    key: "all",
                    label: "Alle Kategorien",
                    icon: LayoutGridIcon,
                  },
                ].map((item) => {
                  const Icon = item.icon
                  const active = !search && section === item.key
                  return (
                    <button
                      key={item.key}
                      type="button"
                      onClick={() => {
                        setSearch("")
                        setSection(item.key)
                      }}
                      className={`flex h-9 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm transition-colors ${
                        active
                          ? "bg-muted font-medium text-foreground"
                          : "text-muted-foreground hover:bg-muted/60 hover:text-foreground"
                      }`}
                    >
                      <Icon className="size-4 shrink-0" />
                      <span className="truncate">{item.label}</span>
                    </button>
                  )
                })}
              </div>

              <div className="mt-5 px-2.5 pb-1.5 text-[11px] font-medium text-muted-foreground">
                {voucherType === "income" ? "Einnahmen" : "Ausgaben"}
              </div>
              <div className="flex flex-col gap-0.5">
                {groups.map((grp) => {
                  const Icon = GROUP_ICONS[grp]
                  const active = !search && section === grp
                  return (
                    <button
                      key={grp}
                      type="button"
                      onClick={() => {
                        setSearch("")
                        setSection(grp)
                      }}
                      className={`flex h-9 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm transition-colors ${
                        active
                          ? "bg-muted font-medium text-foreground"
                          : "text-muted-foreground hover:bg-muted/60 hover:text-foreground"
                      }`}
                    >
                      <Icon className="size-4 shrink-0" />
                      <span className="truncate">{grp}</span>
                    </button>
                  )
                })}
              </div>
            </aside>

            <div className="overflow-y-auto p-4">
              {visibleCategories.length === 0 ? (
                <div className="flex h-48 items-center justify-center text-sm text-muted-foreground">
                  Keine passende Kategorie oder Kontonummer gefunden.
                </div>
              ) : (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  {visibleCategories.map((cat) => {
                    const code = skrCodeFor(cat, chart)
                    const isFav = favorites.includes(cat.id)
                    const isSelected = selectedCategory?.id === cat.id
                    return (
                      <div
                        key={cat.id}
                        role="button"
                        tabIndex={0}
                        onClick={() => setSelectedId(cat.id)}
                        onDoubleClick={() => confirmSelection(cat)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault()
                            setSelectedId(cat.id)
                          }
                        }}
                        className={`flex cursor-pointer flex-col justify-between rounded-xl border p-4 text-left transition-all ${
                          isSelected
                            ? "border-primary bg-primary/5 ring-2 ring-primary/20"
                            : "bg-card hover:border-foreground/25 hover:bg-muted/20"
                        }`}
                      >
                        <div>
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="text-sm font-semibold leading-snug">
                                {cat.name}
                              </div>
                              <div className="mt-0.5 font-mono text-xs text-muted-foreground">
                                {code}
                              </div>
                            </div>
                            <button
                              type="button"
                              aria-label={
                                isFav
                                  ? "Aus Favoriten entfernen"
                                  : "Zu Favoriten hinzufügen"
                              }
                              onClick={(e) => toggleFavorite(cat.id, e)}
                              className="shrink-0 rounded-md p-1 text-muted-foreground hover:bg-muted"
                            >
                              <StarIcon
                                className={`size-4 ${
                                  isFav
                                    ? "fill-muted-foreground text-muted-foreground"
                                    : "text-muted-foreground/50"
                                }`}
                              />
                            </button>
                          </div>
                          <p className="mt-2.5 text-xs leading-relaxed text-muted-foreground">
                            {cat.description}
                          </p>
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          </div>

          {/* Footer */}
          <div className="flex items-center justify-end gap-2 border-t bg-background px-6 py-3.5">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              Abbrechen
            </Button>
            <Button
              type="button"
              disabled={!selectedCategory}
              onClick={() => selectedCategory && confirmSelection(selectedCategory)}
            >
              Übernehmen
            </Button>
          </div>
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
