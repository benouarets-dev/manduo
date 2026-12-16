/** Worauf sich ein Auftrag bezieht, abgeleitet aus der aktuellen Seite, mit passenden Vorschlägen. */
export type PageContext = { label: string | null; suggestions: string[] }

const uuid = "[0-9a-f-]{36}"

const detail: [RegExp, string, string[]][] = [
  [
    new RegExp(`^/invoices/${uuid}`),
    "Diese Rechnung",
    [
      "Prüfe diese Rechnung auf fehlende Angaben.",
      "Fasse diese Rechnung kurz zusammen.",
    ],
  ],
  [
    new RegExp(`^/quotes/${uuid}`),
    "Dieses Angebot",
    [
      "Erstelle aus diesem Angebot einen Rechnungsentwurf.",
      "Fasse dieses Angebot kurz zusammen.",
    ],
  ],
  [
    new RegExp(`^/customers/${uuid}`),
    "Dieser Kunde",
    [
      "Bereite einen Angebotsentwurf für diesen Kunden vor.",
      "Was ist bei diesem Kunden zuletzt passiert?",
    ],
  ],
  [
    new RegExp(`^/projects/${uuid}`),
    "Dieses Projekt",
    [
      "Erstelle einen Rechnungsentwurf aus den offenen Zeiten dieses Projekts.",
      "Welche Aufgaben sind in diesem Projekt noch offen?",
    ],
  ],
  [
    new RegExp(`^/tickets/${uuid}`),
    "Dieses Ticket",
    [
      "Fasse dieses Ticket zusammen und schlage eine Antwort vor.",
      "Notiere intern den aktuellen Stand dieses Tickets.",
    ],
  ],
]

const lists: [string, string, string[]][] = [
  ["/invoices", "Rechnungen", ["Welche Rechnungsentwürfe sind noch offen?"]],
  ["/quotes", "Angebote", ["Welche Angebote laufen bald ab?"]],
  ["/customers", "Kontakte", ["Lege einen neuen Kunden an."]],
  [
    "/projects",
    "Projekte",
    ["Welche Projekte haben offene Zeiten zum Abrechnen?"],
  ],
  ["/tickets", "Tickets", ["Welche Tickets brauchen heute eine Antwort?"]],
]

const general = [
  "Erstelle einen Rechnungsentwurf aus den offenen Projektzeiten.",
  "Bereite einen Angebotsentwurf für einen Kunden vor.",
  "Welche Tickets brauchen heute eine Antwort?",
]

export function pageContext(pathname: string): PageContext {
  for (const [pattern, label, suggestions] of detail) {
    if (pattern.test(pathname)) return { label, suggestions }
  }
  for (const [path, label, suggestions] of lists) {
    if (pathname === path) {
      return {
        label,
        suggestions: [...suggestions, ...general].slice(0, 3),
      }
    }
  }
  return { label: null, suggestions: general }
}
