"use client"

import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core"
import {
  arrayMove,
  rectSortingStrategy,
  SortableContext,
  sortableKeyboardCoordinates,
} from "@dnd-kit/sortable"
import {
  ChartColumnIcon,
  CopyIcon,
  EllipsisIcon,
  LayoutGridIcon,
  PencilIcon,
  PlusIcon,
  RefreshCwIcon,
  SaveIcon,
  Trash2Icon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { KumoEmpty } from "@/components/kumo"
import { PageHeader } from "@/components/page-header"
import {
  createDashboard,
  deleteDashboard,
  saveDashboard,
} from "@/components/reporting/actions"
import { rangeLabels } from "@/components/reporting/format"
import {
  gridGap,
  PanelCard,
  rowHeight,
} from "@/components/reporting/panel-card"
import { PanelDialog } from "@/components/reporting/panel-dialog"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { OptionSelect } from "@/components/ui/option-select"
import { TabLinks } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import type {
  ReportingDashboard,
  ReportingDashboardInput,
  ReportingMetric,
  ReportingPanel,
  ReportingRange,
} from "@/lib/api"

type Template = {
  id: string
  label: string
  description: string
  timeRange: ReportingRange
  panels: Omit<ReportingPanel, "id">[]
}

const card = (
  metric: string,
  visualization: ReportingPanel["visualization"],
  width: number,
  height: number
): Omit<ReportingPanel, "id"> => ({
  metric,
  visualization,
  width,
  height,
  title: "",
  range: "",
})

const templates: Template[] = [
  {
    id: "leer",
    label: "Leeres Dashboard",
    description: "Ohne Karten starten und alles selbst zusammenstellen.",
    timeRange: "90d",
    panels: [],
  },
  {
    id: "finance",
    label: "Finanzen",
    description: "Umsatz, Ausgaben, offene Forderungen und Top-Kunden.",
    timeRange: "12m",
    panels: [
      card("revenue_total", "stat", 3, 1),
      card("expenses_total", "stat", 3, 1),
      card("open_receivables", "stat", 3, 1),
      card("overdue_receivables", "stat", 3, 1),
      card("revenue_by_period", "line", 8, 2),
      card("receivables_by_age", "pie", 4, 2),
      card("expenses_by_category", "bar", 6, 2),
      card("top_customers", "table", 6, 2),
    ],
  },
  {
    id: "betrieb",
    label: "Vertrieb & Projekte",
    description: "Angebote, neue Kontakte, Termine, Zeiten und Tickets.",
    timeRange: "90d",
    panels: [
      card("quotes_by_status", "pie", 4, 2),
      card("new_customers_by_period", "bar", 8, 2),
      card("time_by_period", "line", 6, 2),
      card("time_by_project", "bar", 6, 2),
      card("bookings_by_period", "bar", 6, 2),
      card("tickets_by_status", "pie", 6, 2),
    ],
  },
]

function input(d: ReportingDashboard): ReportingDashboardInput {
  return {
    title: d.title,
    description: d.description,
    timeRange: d.timeRange,
    panels: d.panels,
    version: d.version,
  }
}

export function ReportingWorkspace({
  dashboards,
  selectedId,
  metrics,
  ranges,
  canEdit,
}: {
  dashboards: ReportingDashboard[]
  selectedId: string | null
  metrics: ReportingMetric[]
  ranges: ReportingRange[]
  canEdit: boolean
}) {
  const [createOpen, setCreateOpen] = React.useState(false)
  const selected =
    dashboards.find((d) => d.id === selectedId) ?? dashboards[0] ?? null

  return (
    <>
      <PageHeader
        icon={ChartColumnIcon}
        title="Reporting"
        info="Stelle eigene Dashboards aus Kennzahlen zusammen: Karten hinzufügen, Darstellung wählen, per Ziehen anordnen und in der Größe anpassen."
      >
        {canEdit && (
          <Button onClick={() => setCreateOpen(true)}>
            <PlusIcon aria-hidden />
            Neues Dashboard
          </Button>
        )}
      </PageHeader>

      {dashboards.length > 1 && (
        <TabLinks
          label="Dashboards"
          items={dashboards.map((d) => ({
            href: `/reporting?dashboard=${d.id}`,
            label: d.title,
            active: d.id === selected?.id,
          }))}
        />
      )}

      {selected ? (
        <DashboardView
          key={`${selected.id}-${selected.version}`}
          dashboard={selected}
          metrics={metrics}
          ranges={ranges}
          canEdit={canEdit}
        />
      ) : (
        <KumoEmpty
          icon={
            <LayoutGridIcon
              aria-hidden
              className="size-8 text-muted-foreground"
            />
          }
          title="Noch keine Dashboards"
          description="Lege ein Dashboard an – leer oder mit einer Vorlage – und ergänze eigene Karten."
          className="rounded-lg border border-dashed"
          contents={
            canEdit && (
              <Button variant="outline" onClick={() => setCreateOpen(true)}>
                <PlusIcon aria-hidden />
                Erstes Dashboard anlegen
              </Button>
            )
          }
        />
      )}

      {createOpen && (
        <DashboardDialog open onOpenChange={setCreateOpen} ranges={ranges} />
      )}
    </>
  )
}

/** Anlegen eines Dashboards, optional mit Vorlage. */
function DashboardDialog({
  open,
  onOpenChange,
  ranges,
  dashboard,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  ranges: ReportingRange[]
  /** Mit Dashboard werden Titel, Beschreibung und Zeitraum geändert. */
  dashboard?: ReportingDashboard
}) {
  const router = useRouter()
  const [pending, start] = React.useTransition()
  const [template, setTemplate] = React.useState(templates[1].id)
  const [title, setTitle] = React.useState(dashboard?.title ?? "")
  const [description, setDescription] = React.useState(
    dashboard?.description ?? ""
  )
  const chosen = templates.find((t) => t.id === template) ?? templates[0]
  const [timeRange, setTimeRange] = React.useState<ReportingRange>(
    dashboard?.timeRange ?? chosen.timeRange
  )

  function submit(event: React.FormEvent) {
    event.preventDefault()
    start(async () => {
      const body: ReportingDashboardInput = dashboard
        ? { ...input(dashboard), title, description, timeRange }
        : {
            title: title.trim() || chosen.label,
            description,
            timeRange,
            panels: chosen.panels.map((p) => ({
              ...p,
              id: crypto.randomUUID(),
            })),
          }
      const res = dashboard
        ? await saveDashboard(dashboard.id, body)
        : await createDashboard(body)
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        dashboard ? "Dashboard gespeichert." : "Dashboard angelegt."
      )
      onOpenChange(false)
      if (!dashboard) router.push(`/reporting?dashboard=${res.item.id}`)
    })
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {dashboard ? "Dashboard umbenennen" : "Neues Dashboard"}
          </DialogTitle>
          {!dashboard && (
            <DialogDescription>
              Starte leer oder mit einer Vorlage – alle Karten lassen sich
              danach anpassen.
            </DialogDescription>
          )}
        </DialogHeader>
        <form id="reporting-dashboard" onSubmit={submit} className="space-y-4">
          {!dashboard && (
            <fieldset className="space-y-2">
              <legend className="mb-1.5 text-sm font-medium">Vorlage</legend>
              {templates.map((t) => (
                <label
                  key={t.id}
                  className="flex cursor-pointer items-start gap-3 rounded-lg border p-3 has-checked:border-primary has-checked:bg-primary/5"
                >
                  <input
                    type="radio"
                    name="template"
                    value={t.id}
                    checked={template === t.id}
                    onChange={() => {
                      setTemplate(t.id)
                      setTimeRange(t.timeRange)
                    }}
                    className="mt-1 accent-(--primary)"
                  />
                  <span>
                    <span className="block text-sm font-medium">{t.label}</span>
                    <span className="block text-xs text-muted-foreground">
                      {t.description}
                    </span>
                  </span>
                </label>
              ))}
            </fieldset>
          )}
          <div className="space-y-1.5">
            <Label htmlFor="dashboard-title">Titel</Label>
            <Input
              id="dashboard-title"
              value={title}
              maxLength={120}
              required={Boolean(dashboard)}
              placeholder={dashboard ? undefined : chosen.label}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="dashboard-description">
              Beschreibung (optional)
            </Label>
            <Textarea
              id="dashboard-description"
              value={description}
              maxLength={500}
              rows={2}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="dashboard-range">Standardzeitraum</Label>
            <OptionSelect
              id="dashboard-range"
              className="w-full"
              value={timeRange}
              onValueChange={(v) => setTimeRange(v as ReportingRange)}
            >
              {ranges.map((r) => (
                <option key={r} value={r}>
                  {rangeLabels[r]}
                </option>
              ))}
            </OptionSelect>
          </div>
        </form>
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            disabled={pending}
            onClick={() => onOpenChange(false)}
          >
            Abbrechen
          </Button>
          <Button type="submit" form="reporting-dashboard" disabled={pending}>
            {dashboard ? "Speichern" : "Anlegen"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DashboardView({
  dashboard,
  metrics,
  ranges,
  canEdit,
}: {
  dashboard: ReportingDashboard
  metrics: ReportingMetric[]
  ranges: ReportingRange[]
  canEdit: boolean
}) {
  const router = useRouter()
  const grid = React.useRef<HTMLDivElement>(null)
  const [pending, start] = React.useTransition()
  const [editing, setEditing] = React.useState(false)
  const [panels, setPanels] = React.useState(dashboard.panels)
  const [timeRange, setTimeRange] = React.useState(dashboard.timeRange)
  const [generation, setGeneration] = React.useState(0)
  const [panelDialog, setPanelDialog] = React.useState<
    { panel: ReportingPanel | null } | undefined
  >()
  const [dialog, setDialog] = React.useState<"rename" | "delete">()
  const metricById = React.useMemo(
    () => new Map(metrics.map((m) => [m.id, m])),
    [metrics]
  )
  const dirty = panels !== dashboard.panels || timeRange !== dashboard.timeRange

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: 200, tolerance: 8 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  )

  function persist(next: Partial<ReportingDashboardInput>, done?: () => void) {
    start(async () => {
      const res = await saveDashboard(dashboard.id, {
        ...input(dashboard),
        panels,
        timeRange,
        ...next,
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      done?.()
      router.refresh()
    })
  }

  function changeRange(next: ReportingRange) {
    setTimeRange(next)
    // Außerhalb der Bearbeitung gilt der Zeitraum sofort als Standard des Dashboards.
    if (!editing && canEdit)
      persist({ timeRange: next, panels: dashboard.panels })
  }

  function updatePanel(id: string, change: Partial<ReportingPanel>) {
    setPanels((all) => all.map((p) => (p.id === id ? { ...p, ...change } : p)))
  }

  function onDragEnd(event: DragEndEvent) {
    const { active, over } = event
    if (!over || active.id === over.id) return
    setPanels((all) => {
      const from = all.findIndex((p) => p.id === active.id)
      const to = all.findIndex((p) => p.id === over.id)
      return from < 0 || to < 0 ? all : arrayMove(all, from, to)
    })
  }

  function discard() {
    setPanels(dashboard.panels)
    setTimeRange(dashboard.timeRange)
    setEditing(false)
  }

  return (
    <section aria-label={dashboard.title} className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 md:flex-row md:items-center">
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-lg font-semibold">{dashboard.title}</h2>
          {dashboard.description && (
            <p className="text-sm text-muted-foreground">
              {dashboard.description}
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <OptionSelect
            aria-label="Zeitraum"
            className="w-auto min-w-44"
            value={timeRange}
            disabled={pending}
            onValueChange={(v) => changeRange(v as ReportingRange)}
          >
            {ranges.map((r) => (
              <option key={r} value={r}>
                {rangeLabels[r]}
              </option>
            ))}
          </OptionSelect>
          <Button
            variant="outline"
            size="icon"
            aria-label="Werte aktualisieren"
            title="Werte aktualisieren"
            onClick={() => setGeneration((g) => g + 1)}
          >
            <RefreshCwIcon aria-hidden />
          </Button>
          {canEdit && editing && (
            <>
              <Button
                variant="outline"
                onClick={() => setPanelDialog({ panel: null })}
              >
                <PlusIcon aria-hidden />
                Karte hinzufügen
              </Button>
              <Button variant="ghost" disabled={pending} onClick={discard}>
                Verwerfen
              </Button>
              <Button
                disabled={pending || !dirty}
                onClick={() =>
                  persist({}, () => {
                    toast.success("Dashboard gespeichert.")
                    setEditing(false)
                  })
                }
              >
                <SaveIcon aria-hidden />
                Speichern
              </Button>
            </>
          )}
          {canEdit && !editing && (
            <Button variant="outline" onClick={() => setEditing(true)}>
              <PencilIcon aria-hidden />
              Bearbeiten
            </Button>
          )}
          {canEdit && (
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Weitere Aktionen für das Dashboard"
                  />
                }
              >
                <EllipsisIcon aria-hidden />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-48">
                <DropdownMenuItem onClick={() => setDialog("rename")}>
                  <PencilIcon aria-hidden /> Umbenennen
                </DropdownMenuItem>
                <DropdownMenuItem
                  onClick={() =>
                    start(async () => {
                      const res = await createDashboard({
                        ...input(dashboard),
                        title: `${dashboard.title} (Kopie)`.slice(0, 120),
                        panels: dashboard.panels.map((p) => ({
                          ...p,
                          id: crypto.randomUUID(),
                        })),
                      })
                      if (!res.ok) {
                        toast.error(res.error)
                        return
                      }
                      router.push(`/reporting?dashboard=${res.item.id}`)
                    })
                  }
                >
                  <CopyIcon aria-hidden /> Duplizieren
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDialog("delete")}
                >
                  <Trash2Icon aria-hidden /> Löschen
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </div>

      {editing && (
        <p className="text-xs text-muted-foreground">
          Karten am Griff verschieben und an der unteren rechten Ecke in der
          Größe ändern. Änderungen gelten erst nach dem Speichern.
        </p>
      )}

      {panels.length === 0 ? (
        <KumoEmpty
          icon={
            <LayoutGridIcon
              aria-hidden
              className="size-8 text-muted-foreground"
            />
          }
          title="Dieses Dashboard hat noch keine Karten"
          className="rounded-lg border border-dashed"
          contents={
            canEdit && (
              <Button
                variant="outline"
                onClick={() => {
                  setEditing(true)
                  setPanelDialog({ panel: null })
                }}
              >
                <PlusIcon aria-hidden />
                Karte hinzufügen
              </Button>
            )
          }
        />
      ) : (
        <DndContext
          sensors={sensors}
          collisionDetection={closestCenter}
          onDragEnd={onDragEnd}
        >
          <SortableContext
            items={panels.map((p) => p.id)}
            strategy={rectSortingStrategy}
          >
            <div
              ref={grid}
              className="grid grid-cols-1 md:grid-cols-12"
              style={{ gridAutoRows: `${rowHeight}px`, gap: gridGap }}
            >
              {panels.map((panel) => (
                <PanelCard
                  key={panel.id}
                  panel={panel}
                  metric={metricById.get(panel.metric)}
                  dashboardRange={timeRange}
                  generation={generation}
                  editing={editing}
                  grid={grid}
                  onEdit={() => setPanelDialog({ panel })}
                  onDuplicate={() =>
                    setPanels((all) => {
                      const index = all.findIndex((p) => p.id === panel.id)
                      const copy = { ...panel, id: crypto.randomUUID() }
                      return [
                        ...all.slice(0, index + 1),
                        copy,
                        ...all.slice(index + 1),
                      ]
                    })
                  }
                  onRemove={() =>
                    setPanels((all) => all.filter((p) => p.id !== panel.id))
                  }
                  onResize={(width, height) =>
                    updatePanel(panel.id, { width, height })
                  }
                />
              ))}
            </div>
          </SortableContext>
        </DndContext>
      )}

      {panelDialog && (
        <PanelDialog
          open
          onOpenChange={(open) => !open && setPanelDialog(undefined)}
          panel={panelDialog.panel}
          metrics={metrics}
          ranges={ranges}
          dashboardRange={timeRange}
          generation={generation}
          onSave={(saved) => {
            setPanels((all) =>
              all.some((p) => p.id === saved.id)
                ? all.map((p) => (p.id === saved.id ? saved : p))
                : [...all, saved]
            )
            setEditing(true)
            setPanelDialog(undefined)
          }}
        />
      )}

      {dialog === "rename" && (
        <DashboardDialog
          open
          onOpenChange={(open) => !open && setDialog(undefined)}
          ranges={ranges}
          dashboard={dashboard}
        />
      )}

      <AlertDialog
        open={dialog === "delete"}
        onOpenChange={(open) => !open && !pending && setDialog(undefined)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Dashboard löschen?</AlertDialogTitle>
            <AlertDialogDescription>
              „{dashboard.title}“ und alle Karten darin werden entfernt. Die
              zugrunde liegenden Daten bleiben erhalten.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={pending}>Abbrechen</AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={pending}
              onClick={() =>
                start(async () => {
                  const res = await deleteDashboard(dashboard.id)
                  if (!res.ok) {
                    toast.error(res.error)
                    return
                  }
                  toast.success("Dashboard gelöscht.")
                  setDialog(undefined)
                  router.push("/reporting")
                })
              }
            >
              Löschen
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  )
}
