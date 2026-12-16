import type { Schemas } from "@/lib/api"

export type Definition = Schemas["AutomationDefinition"]
export type Step = Schemas["AutomationStep"]
export type Condition = Schemas["AutomationCondition"]
export type Catalog = Schemas["AutomationCatalog"]
export type Action = Schemas["AutomationAction"]
export type RunStatus = Schemas["AutomationRunStatus"]

export const triggerLabels: Record<Definition["trigger"]["type"], string> = {
  event: "Ereignis in Manduo",
  webhook: "Eingehender Webhook",
  schedule: "Zeitplan",
  manual: "Manuell oder per API",
}

export const operatorLabels: Record<string, string> = {
  eq: "ist gleich",
  ne: "ist nicht gleich",
  gt: "größer als",
  gte: "mindestens",
  lt: "kleiner als",
  lte: "höchstens",
  contains: "enthält",
  not_contains: "enthält nicht",
  starts_with: "beginnt mit",
  ends_with: "endet mit",
  in: "ist eines von",
  not_in: "ist keines von",
  exists: "ist vorhanden",
  not_exists: "fehlt",
  empty: "ist leer",
  not_empty: "ist nicht leer",
  matches: "passt zu Muster",
}

/** Operatoren ohne rechten Wert. */
export const unaryOperators = ["exists", "not_exists", "empty", "not_empty"]

export const runStatus: Record<
  RunStatus,
  {
    label: string
    variant: "default" | "secondary" | "destructive" | "success" | "warning"
  }
> = {
  pending: { label: "Geplant", variant: "secondary" },
  running: { label: "Läuft", variant: "default" },
  waiting: { label: "Wartet", variant: "warning" },
  succeeded: { label: "Erfolgreich", variant: "success" },
  failed: { label: "Fehlgeschlagen", variant: "destructive" },
  skipped: { label: "Übersprungen", variant: "secondary" },
  cancelled: { label: "Abgebrochen", variant: "secondary" },
}

export const sourceLabels: Record<string, string> = {
  event: "Ereignis",
  webhook: "Webhook",
  schedule: "Zeitplan",
  manual: "Manuell",
  retry: "Wiederholung",
}

export function emptyDefinition(): Definition {
  return { trigger: { type: "manual" }, steps: [] }
}

export function newStepID(type: string, taken: Set<string>) {
  const base =
    (
      type
        .split(".")
        .slice(-2)
        .join("_")
        .replace(/[^a-zA-Z0-9_]/g, "_") || "step"
    ).replace(/^[^a-zA-Z]+/, "") || "step"
  let id = base
  for (let i = 2; taken.has(id); i++) id = `${base}_${i}`
  return id
}

export function stepIDs(steps: Step[], out = new Set<string>()) {
  for (const step of steps) {
    out.add(step.id)
    stepIDs(step.then ?? [], out)
    stepIDs(step.else ?? [], out)
  }
  return out
}

/** Schritte, deren Ergebnisse vor dem Pfad verfügbar sind (für die Ausdruckshilfe). */
export function flatSteps(steps: Step[]): Step[] {
  return steps.flatMap((step) => [
    step,
    ...flatSteps(step.then ?? []),
    ...flatSteps(step.else ?? []),
  ])
}

export function describeTrigger(def: Definition, catalog?: Catalog) {
  const t = def.trigger
  switch (t.type) {
    case "event":
      return (
        catalog?.events.find((event) => event.name === t.event)?.label ??
        t.event ??
        "Ereignis"
      )
    case "schedule":
      return `Zeitplan ${t.schedule ?? ""}${t.timezone ? ` (${t.timezone})` : ""}`
    default:
      return triggerLabels[t.type]
  }
}

/** Vorlagen für den Start. */
export const templates: {
  key: string
  name: string
  description: string
  definition: Definition
}[] = [
  {
    key: "welcome",
    name: "Neukunden begrüßen",
    description:
      "Bei neuen Kunden einen Eintrag in der Kontakthistorie und ein Onboarding-Ticket anlegen.",
    definition: {
      trigger: { type: "event", event: "customer.created" },
      steps: [
        {
          id: "history",
          type: "manduo.customer.history",
          params: {
            customerId: "{{ trigger.objectId }}",
            kind: "note",
            body: "Neukunde {{ trigger.object.displayName }} angelegt.",
          },
        },
        {
          id: "ticket",
          type: "manduo.ticket.create",
          params: {
            customerId: "{{ trigger.objectId }}",
            subject: "Onboarding {{ trigger.object.displayName }}",
            body: "Willkommen bei uns! Wir melden uns in Kürze für die nächsten Schritte.",
            type: "message",
            priority: "medium",
          },
        },
      ],
    },
  },
  {
    key: "urgent",
    name: "Dringende Tickets weiterleiten",
    description:
      "Tickets mit hoher Priorität intern markieren und an einen externen Dienst (etwa n8n) melden.",
    definition: {
      trigger: {
        type: "event",
        event: "ticket.created",
        filter: {
          left: "{{ trigger.object.priority }}",
          op: "eq",
          right: "high",
        },
      },
      steps: [
        {
          id: "note",
          type: "manduo.ticket.reply",
          params: {
            ticketId: "{{ trigger.objectId }}",
            body: "Automatisch als dringend gemeldet.",
            internal: true,
          },
        },
        {
          id: "notify",
          type: "http",
          params: {
            method: "POST",
            url: "https://n8n.example.com/webhook/manduo-urgent",
            body: {
              ticket: "{{ trigger.object.number }}",
              subject: "{{ trigger.object.subject }}",
            },
            sign: true,
          },
        },
      ],
    },
  },
  {
    key: "paid",
    name: "Zahlung → Projektaufgabe",
    description:
      "Nach vollständiger Zahlung prüfen, ob ein Projekt verknüpft ist, und eine Aufgabe anlegen.",
    definition: {
      trigger: { type: "event", event: "invoice.paid" },
      steps: [
        {
          id: "check",
          type: "if",
          when: { left: "{{ trigger.object.projectId }}", op: "not_empty" },
          then: [
            {
              id: "task",
              type: "manduo.task.create",
              params: {
                projectId: "{{ trigger.object.projectId }}",
                title: "Zahlung zu {{ trigger.object.number }} eingegangen",
                dueInDays: 2,
              },
            },
          ],
        },
      ],
    },
  },
  {
    key: "inbound",
    name: "Webhook → Kontakthistorie",
    description:
      "Externe Systeme melden Telefonate oder E-Mails per Webhook in die Kundenakte.",
    definition: {
      trigger: { type: "webhook" },
      steps: [
        {
          id: "history",
          type: "manduo.customer.history",
          params: {
            customerId: "{{ trigger.body.customerId }}",
            kind: '{{ trigger.body.kind | default: "note" }}',
            subject: "{{ trigger.body.subject }}",
            body: "{{ trigger.body.text }}",
          },
        },
      ],
    },
  },
]
