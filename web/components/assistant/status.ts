import type { Schemas } from "@/lib/api"

type Session = Schemas["AssistantSession"]

export const sessionStatus: Record<
  Session["status"],
  {
    label: string
    variant: "default" | "secondary" | "destructive" | "success" | "warning"
  }
> = {
  queued: { label: "Startet", variant: "secondary" },
  running: { label: "Arbeitet", variant: "default" },
  waiting_input: { label: "Frage an dich", variant: "warning" },
  waiting_approval: { label: "Freigabe nötig", variant: "warning" },
  idle: { label: "Fertig", variant: "success" },
  failed: { label: "Angehalten", variant: "destructive" },
  cancelled: { label: "Abgebrochen", variant: "secondary" },
}
