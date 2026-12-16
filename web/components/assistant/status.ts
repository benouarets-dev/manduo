import type { Schemas } from "@/lib/api"

type Session = Schemas["AssistantSession"]

export const sessionStatus: Record<
  Session["status"],
  {
    label: string
    variant: "default" | "secondary" | "destructive" | "success" | "warning"
    /** Farbe des Statuspunkts. */
    dot: string
  }
> = {
  queued: {
    label: "Startet",
    variant: "secondary",
    dot: "bg-kumo-brand motion-safe:animate-pulse",
  },
  running: {
    label: "Arbeitet",
    variant: "default",
    dot: "bg-kumo-brand motion-safe:animate-pulse",
  },
  waiting_input: {
    label: "Frage an dich",
    variant: "warning",
    dot: "bg-amber-500",
  },
  waiting_approval: {
    label: "Freigabe nötig",
    variant: "warning",
    dot: "bg-amber-500",
  },
  idle: { label: "Fertig", variant: "success", dot: "bg-emerald-500" },
  failed: {
    label: "Angehalten",
    variant: "destructive",
    dot: "bg-destructive",
  },
  cancelled: {
    label: "Abgebrochen",
    variant: "secondary",
    dot: "bg-muted-foreground/40",
  },
}
