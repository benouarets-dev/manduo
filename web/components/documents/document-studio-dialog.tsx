"use client"

import { useUnsavedGuard } from "@/components/unsaved-guard"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  EyeIcon,
  InfoIcon,
  SlidersHorizontalIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import * as React from "react"

import { cn } from "@/lib/utils"

import { Button } from "@/components/ui/button"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

export type StudioInfoTopic = {
  title: string
  body: string
}

/** Kompakter Umschalt-Button für die Kopf- oder Fußzeile des Builders (z. B. Logo, Falzmarken, Fenster). */
export function StudioToolbarToggle({
  label,
  active,
  onToggle,
}: {
  label: string
  active: boolean
  onToggle: (next: boolean) => void
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={() => onToggle(!active)}
      className={`inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 text-xs font-medium transition-colors ${
        active
          ? "border-primary/40 bg-primary/10 text-primary"
          : "border-transparent bg-muted/60 text-muted-foreground hover:bg-muted hover:text-foreground"
      }`}
    >
      <span
        aria-hidden
        className={`size-1.5 rounded-full ${
          active ? "bg-primary" : "bg-muted-foreground/40"
        }`}
      />
      {label}
    </button>
  )
}

/** Dezenter (i)-Button, der einen einfach verständlichen Erklär-Dialog öffnet. */
function StudioInfoButton({
  title,
  description,
  topics,
}: {
  title: string
  description?: string
  topics: StudioInfoTopic[]
}) {
  const [infoOpen, setInfoOpen] = React.useState(false)
  if (topics.length === 0) return null

  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label="Hilfe und Erklärungen öffnen"
        title="Hilfe & Erklärungen"
        onClick={() => setInfoOpen(true)}
      >
        <InfoIcon className="size-4" />
      </Button>
      <Dialog open={infoOpen} onOpenChange={setInfoOpen}>
        <DialogContent className="max-h-[82vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            {description && (
              <DialogDescription>{description}</DialogDescription>
            )}
          </DialogHeader>
          <div className="flex flex-col gap-3 pt-1">
            {topics.map((topic) => (
              <div
                key={topic.title}
                className="rounded-lg border bg-muted/25 p-3.5"
              >
                <div className="text-sm font-semibold text-foreground">
                  {topic.title}
                </div>
                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {topic.body}
                </p>
              </div>
            ))}
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

/**
 * Full-Page Dokument-Studio:
 * - Links: schlanke Sidebar für Inhalt & Stammdaten
 * - Rechts oben (Kopfzeile): Typ-/Darstellungs-Umschalter, Formatierung, (i)-Hilfe-Button & Schließen-X
 * - Rechts Mitte: maßstabsgetreues DIN-5008-A4-Dokument
 * - Rechts unten (Fußzeile): Summen, Entwurf/Ausstellen & Haupt-Aktionen
 */
export function DocumentStudioDialog({
  open,
  onOpenChange,
  trigger,
  icon: Icon,
  title,
  subtitle,
  badge,
  topBar,
  footer,
  children,
  infoTitle,
  infoDescription,
  infoTopics,
  sidebar,
  document,
  exactPreview,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  trigger: React.ReactNode
  icon: LucideIcon
  title: string
  subtitle?: string
  badge?: React.ReactNode
  /** Kopfzeile über dem rechten Dokumentbereich (neben der Sidebar). */
  topBar?: React.ReactNode
  /** Fußzeile unter dem rechten Dokumentbereich (neben der Sidebar). */
  footer?: React.ReactNode
  children?: React.ReactNode
  /** Hilfe-Dialog hinter dem (i)-Button in der Kopfzeile. */
  infoTitle?: string
  infoDescription?: string
  infoTopics?: StudioInfoTopic[]
  sidebar: React.ReactNode
  document: React.ReactNode
  /** Druckvorschau aus dem Export-Renderer; das Dokument links bleibt der Editor. */
  exactPreview?: React.ReactNode
}) {
  const unsaved = useUnsavedGuard()
  const [view, setView] = React.useState<"edit" | "print">("edit")
  const [mobileView, setMobileView] = React.useState<"controls" | "preview">(
    "controls"
  )

  return (
    <DialogPrimitive.Root
      open={open}
      onOpenChange={unsaved.guard(onOpenChange)}
    >
      {trigger}
      {unsaved.prompt}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-40 bg-black/45 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup
          data-slot="document-studio-dialog"
          {...unsaved.track}
          className="fixed inset-2 z-40 flex flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none sm:inset-4 md:inset-6 md:flex-row data-open:animate-in data-open:fade-in-0 data-open:zoom-in-98"
        >
          {/* Mobiler Umschalter (UI links vs. Dokument rechts) */}
          <div className="flex shrink-0 items-center justify-between border-b bg-background px-3 py-2 md:hidden">
            <div className="inline-flex rounded-lg bg-muted p-0.5 text-xs">
              <button
                type="button"
                onClick={() => setMobileView("controls")}
                className={`inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 font-medium transition-colors ${
                  mobileView === "controls"
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground"
                }`}
              >
                <SlidersHorizontalIcon className="size-3.5" />
                Steuerung
              </button>
              <button
                type="button"
                onClick={() => setMobileView("preview")}
                className={`inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 font-medium transition-colors ${
                  mobileView === "preview"
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground"
                }`}
              >
                <EyeIcon className="size-3.5" />
                Dokument
              </button>
            </div>
            <div className="flex items-center gap-1">
              {infoTopics && infoTopics.length > 0 && (
                <StudioInfoButton
                  title={infoTitle ?? "Hilfe & Erklärungen"}
                  description={infoDescription}
                  topics={infoTopics}
                />
              )}
              <DialogPrimitive.Close
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Schließen"
                  />
                }
              >
                <XIcon className="size-4" />
              </DialogPrimitive.Close>
            </div>
          </div>

          {/* Linke Steuerungs-Spalte (Sidebar) */}
          <aside
            aria-label="Dokumentsteuerung"
            className={`${
              mobileView === "controls" ? "flex" : "hidden"
            } min-h-0 w-full shrink-0 flex-col border-r bg-background max-md:flex-1 md:flex md:w-[360px] lg:w-[395px]`}
          >
            <header className="flex min-h-13 shrink-0 flex-col justify-center border-b px-5 py-2">
              <div className="flex items-center gap-2">
                <Icon
                  aria-hidden
                  className="size-4 shrink-0 text-muted-foreground"
                />
                <DialogPrimitive.Title className="truncate text-[15px] font-semibold tracking-tight">
                  {title}
                </DialogPrimitive.Title>
                {badge && <div className="ml-auto shrink-0">{badge}</div>}
              </div>
              {subtitle && (
                <DialogPrimitive.Description className="mt-0.5 text-xs text-muted-foreground">
                  {subtitle}
                </DialogPrimitive.Description>
              )}
            </header>
            <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
              {sidebar}
            </div>
            {/* Am Handy auch hier Summe und Speichern, ohne erst zum Dokument zu wechseln. */}
            {footer && (
              <footer className="no-print flex shrink-0 flex-wrap items-center justify-between gap-3 border-t bg-background px-5 py-3 md:hidden">
                {footer}
              </footer>
            )}
          </aside>

          {/* Rechte Dokument-Bühne (Kopfzeile + DIN-5008 A4 + Fußzeile) */}
          <section
            aria-label="DIN-5008 Dokumentvorschau"
            className={`${
              mobileView === "preview" ? "flex" : "hidden"
            } relative min-h-0 flex-1 flex-col overflow-hidden bg-muted/25 md:flex`}
          >
            {/* Kopfzeile neben der Sidebar */}
            <header className="no-print relative z-30 flex min-h-13 shrink-0 items-center justify-between gap-3 border-b bg-background/95 px-4 py-1.5 backdrop-blur">
              <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                {topBar ?? (
                  <span className="text-xs font-medium text-muted-foreground">
                    DIN-5008 Vorschau
                  </span>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-1">
                {exactPreview && (
                  <ToggleGroup
                    aria-label="Ansicht"
                    variant="outline"
                    size="sm"
                    spacing={0}
                    value={[view]}
                    onValueChange={(values) => {
                      const next = values[0]
                      if (next === "edit" || next === "print") setView(next)
                    }}
                    className="mr-1"
                  >
                    <ToggleGroupItem value="edit">Bearbeiten</ToggleGroupItem>
                    <ToggleGroupItem value="print">
                      Druckvorschau
                    </ToggleGroupItem>
                  </ToggleGroup>
                )}
                {infoTopics && infoTopics.length > 0 && (
                  <StudioInfoButton
                    title={infoTitle ?? "Hilfe & Erklärungen"}
                    description={infoDescription}
                    topics={infoTopics}
                  />
                )}
                <DialogPrimitive.Close
                  render={
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Studio schließen"
                      className="hidden shrink-0 md:inline-flex"
                    />
                  }
                >
                  <XIcon className="size-4" />
                </DialogPrimitive.Close>
              </div>
            </header>

            <div className="flex-1 overflow-y-auto px-4 py-6 sm:px-8 lg:px-10">
              {/* Der Editor bleibt eingehängt, damit Eingaben beim Umschalten erhalten bleiben. */}
              <div
                className={cn(
                  "mx-auto w-full max-w-[820px]",
                  view === "print" && exactPreview && "hidden"
                )}
              >
                {document}
              </div>
              {view === "print" && exactPreview && (
                <div className="mx-auto w-full max-w-[880px]">
                  {exactPreview}
                </div>
              )}
            </div>

            {/* Fußzeile neben der Sidebar */}
            {footer && (
              <footer className="no-print relative z-30 flex shrink-0 flex-wrap items-center justify-between gap-3 border-t bg-background/95 px-5 py-3 backdrop-blur">
                {footer}
              </footer>
            )}
          </section>
          {children}
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
