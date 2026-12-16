/** Anzeige des Assistenten; gespeichert als Cookie, damit der Server das Layout gleich richtig rendert. */
export type AssistantMode = "overlay" | "sidebar" | "off"

export const assistantModeCookie = "manduo_assistant_mode"

export const assistantModes: {
  value: AssistantMode
  label: string
  description: string
}[] = [
  {
    value: "overlay",
    label: "Unten rechts",
    description: "Schwebendes Fenster zum Auf- und Zuklappen",
  },
  {
    value: "sidebar",
    label: "Seitenleiste",
    description: "Dauerhaft rechts neben dem Inhalt",
  },
  { value: "off", label: "Aus", description: "Assistent ausblenden" },
]

export function parseAssistantMode(value: string | undefined): AssistantMode {
  return value === "sidebar" || value === "off" ? value : "overlay"
}
