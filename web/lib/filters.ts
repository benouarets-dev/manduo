/** Suche und Filter aller Listen, gemeinsam für Adresse, Abfrage und Oberfläche. */
export type Filter = {
  name: string
  label: string
  options: [string, string][]
}
type ListFilters = { placeholder: string; filters: Filter[] }

export const customerDocumentKinds = {
  document: "Dokument",
  letter: "Geschäftsbrief",
  quote: "Angebot",
  order: "Auftrag",
  invoice: "Rechnung",
  advance: "Abschlagsrechnung",
  partial: "Teilrechnung",
  installment: "Ratenrechnung",
  final: "Schlussrechnung",
  credit_note: "Gutschrift",
  cancellation: "Stornorechnung",
  expense: "Beleg",
}

const priority: Filter = {
  name: "priority",
  label: "Priorität",
  options: [
    ["high", "Hoch"],
    ["medium", "Mittel"],
    ["low", "Niedrig"],
  ],
}
const archive: Filter = {
  name: "archived",
  label: "Archiv",
  options: [
    ["true", "Archivierte"],
    ["all", "Alle"],
  ],
}
const billing: Filter = {
  name: "billing",
  label: "Abrechnung",
  options: [
    ["fixed", "Festpreis"],
    ["hourly", "Stundenabrechnung"],
  ],
}

const mailStatus: Filter = {
  name: "status",
  label: "Status",
  options: [
    ["active", "Aktiv"],
    ["suspended", "Gesperrt"],
  ],
}
const assignment: Filter = {
  name: "assignment",
  label: "Zuordnung",
  options: [
    ["assigned", "Verknüpft"],
    ["unassigned", "Ohne Kunde"],
  ],
}

export const lists = {
  portalLicenses: {
    placeholder: "Nach Lizenz, Artikelnummer oder Postfach suchen …",
    filters: [],
  },
  portalLicenseAssignments: {
    placeholder: "Nach Tarif, Status oder Postfach suchen …",
    filters: [],
  },
  mailMarketplace: {
    placeholder: "Nach Paketname, Beschreibung oder Kontingent suchen …",
    filters: [
      {
        name: "cycle",
        label: "Abrechnung",
        options: [
          ["monthly", "Monatlich"],
          ["yearly", "Jährlich"],
          ["one_time", "Einmalig"],
        ],
      },
      {
        name: "sort",
        label: "Sortierung",
        options: [
          ["name", "Name A–Z"],
          ["storage_asc", "Speicher aufsteigend"],
          ["storage_desc", "Speicher absteigend"],
        ],
      },
    ],
  },
  mailPackages: {
    placeholder: "Nach Paket, Artikel oder Abrechnungsrhythmus suchen …",
    filters: [],
  },
  mailMessages: {
    placeholder: "Nach Betreff, Adresse, Ticketnummer oder Message-ID suchen …",
    filters: [
      {
        name: "direction",
        label: "Richtung",
        options: [
          ["incoming", "Eingang"],
          ["outgoing", "Gesendet"],
        ],
      },
      {
        name: "status",
        label: "Status",
        options: [
          ["sent", "Gesendet"],
          ["failed", "Fehlgeschlagen"],
          ["received", "Empfangen"],
        ],
      },
      {
        name: "assignment",
        label: "Ticket",
        options: [
          ["assigned", "Zugeordnet"],
          ["unassigned", "Ohne Ticket"],
        ],
      },
    ],
  },
  businessLetters: {
    placeholder: "Nach Referenz, Betreff, Empfänger oder Serie suchen …",
    filters: [],
  },
  inventory: {
    placeholder: "Nach Artikel, Lager, Standort oder Beleg suchen …",
    filters: [],
  },
  warehouseLocations: {
    placeholder: "Nach Name, Kürzel, Adresse oder Beschreibung suchen …",
    filters: [],
  },
  bookings: {
    placeholder: "Nach Buchungsnummer, Terminart oder Gast suchen …",
    filters: [],
  },
  bookingEventTypes: {
    placeholder: "Nach Titel, Beschreibung oder URL-Kürzel suchen …",
    filters: [],
  },
  customerFiles: {
    placeholder: "Titel, Dateiname oder Briefnummer suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: [
          ["document", "Dokument"],
          ["letter", "Geschäftsbrief"],
        ],
      },
      {
        name: "visibility",
        label: "Sichtbarkeit",
        options: [
          ["internal", "Intern"],
          ["customer", "Kunde"],
          ["contacts", "Ausgewählte Kontakte"],
        ],
      },
    ],
  },
  portalFiles: {
    placeholder: "Titel, Dateiname oder Briefnummer suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: [
          ["document", "Dokument"],
          ["letter", "Geschäftsbrief"],
        ],
      },
    ],
  },
  portalOffers: {
    placeholder: "Titel oder Nummer suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: [
          ["quote", "Angebot"],
          ["order", "Auftrag"],
        ],
      },
    ],
  },
  portalBillingRecords: {
    placeholder: "Titel oder Nummer suchen …",
    filters: [],
  },
  portalInvoices: {
    placeholder: "Titel oder Nummer suchen …",
    filters: [
      {
        name: "origin",
        label: "Rechnungsart",
        options: [
          ["single", "Einzelrechnungen"],
          ["subscription", "Abonnementrechnungen"],
        ],
      },
    ],
  },
  customerSales: {
    placeholder: "Titel oder Nummer suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: [
          ["quote", "Angebot"],
          ["order", "Auftrag"],
          ["invoice", "Rechnung"],
        ],
      },
    ],
  },
  customerDocumentRecords: {
    placeholder: "Titel oder Nummer suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: Object.entries(customerDocumentKinds),
      },
    ],
  },
  mailboxes: {
    placeholder: "Nach E-Mail-Adresse, Alias oder Kunde suchen …",
    filters: [mailStatus, assignment],
  },
  mailDomains: {
    placeholder: "Nach Domain oder Kunde suchen …",
    filters: [mailStatus, assignment],
  },
  mailTenants: {
    placeholder: "Nach Tenant-Name suchen …",
    filters: [],
  },
  customerMailboxes: {
    placeholder: "Nach E-Mail-Adresse, Name oder Alias suchen …",
    filters: [mailStatus],
  },
  customerMailDomains: {
    placeholder: "Nach Domain oder Beschreibung suchen …",
    filters: [mailStatus],
  },
  customerSubscriptions: {
    placeholder: "Nach Paket, Dienst, Artikel oder Postfach suchen …",
    filters: [],
  },
  bankTransactions: {
    placeholder: "Nach Gegenpartei, Verwendungszweck oder Konto suchen …",
    filters: [
      {
        name: "assignment",
        label: "Zuordnung",
        options: [
          ["open", "Ohne Beleg"],
          ["matched", "Zugeordnet"],
        ],
      },
    ],
  },
  recurringInvoices: {
    placeholder: "Nach Vorlage oder Kunde suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["active", "Aktiv"],
          ["paused", "Pausiert"],
        ],
      },
      {
        name: "interval",
        label: "Intervall",
        options: [
          ["monthly", "Monatlich"],
          ["quarterly", "Quartalsweise"],
          ["semiannual", "Halbjährlich"],
          ["yearly", "Jährlich"],
        ],
      },
    ],
  },
  expenses: {
    placeholder: "Nach Bezeichnung, Belegnummer oder Lieferant suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["draft", "Entwurf"],
          ["open", "Offen"],
          ["paid", "Bezahlt"],
        ],
      },
      {
        name: "due",
        label: "Fälligkeit",
        options: [
          ["overdue", "Überfällig"],
          ["week", "Fällig in 7 Tagen"],
          ["discount", "Mit Skonto"],
          ["dunned", "Gemahnt"],
        ],
      },
    ],
  },
  customers: {
    placeholder: "Nach Name, Nummer, E-Mail oder Ort suchen …",
    filters: [
      {
        name: "kind",
        label: "Art",
        options: [
          ["organization", "Organisation"],
          ["person", "Privatperson"],
        ],
      },
      archive,
    ],
  },
  contacts: {
    placeholder: "Nach Name, E-Mail oder Telefon suchen …",
    filters: [
      {
        name: "role",
        label: "Rolle",
        options: [
          ["admin", "Admin"],
          ["employee", "Mitarbeiter"],
          ["accounting", "Buchhaltung"],
          ["readonly", "Nur Lesen"],
        ],
      },
      {
        name: "approver",
        label: "Freigabe",
        options: [
          ["true", "Freigabeberechtigt"],
          ["false", "Nicht berechtigt"],
        ],
      },
      {
        name: "status",
        label: "Zugang",
        options: [
          ["none", "Kein Zugang"],
          ["invited", "Eingeladen"],
          ["active", "Aktiv"],
          ["disabled", "Gesperrt"],
        ],
      },
    ],
  },
  requests: {
    placeholder: "Nach Titel, Beschreibung oder Kunde suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["open", "Offen"],
          ["quoted", "Angebot erstellt"],
          ["closed", "Geschlossen"],
        ],
      },
    ],
  },
  articles: {
    placeholder: "Nach Nummer, Name, Kategorie oder Beschreibung suchen …",
    filters: [archive],
  },
  articleCategories: {
    placeholder: "Nach Kategoriename oder Beschreibung suchen …",
    filters: [],
  },
  quotes: {
    placeholder: "Nach Nummer, Titel oder Kunde suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["draft", "Entwurf"],
          ["sent", "Offen"],
          ["accepted", "Angenommen"],
          ["declined", "Abgelehnt"],
          ["withdrawn", "Zurückgezogen"],
        ],
      },
      billing,
    ],
  },
  externalQuotes: {
    placeholder: "Nach Nummer, Titel oder Kunde suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["draft", "Entwurf"],
          ["open", "Offen"],
          ["accepted", "Angenommen"],
          ["declined", "Abgelehnt"],
          ["partially_invoiced", "Teilweise berechnet"],
          ["invoiced", "Berechnet"],
        ],
      },
    ],
  },
  orders: {
    placeholder: "Nach Nummer, Titel oder Kunde suchen …",
    filters: [],
  },
  projects: {
    placeholder: "Nach Nummer, Titel, Kunde oder Angebot suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["open", "Offen"],
          ["completed", "Abgeschlossen"],
        ],
      },
      billing,
      archive,
    ],
  },
  times: {
    placeholder: "Nach Tätigkeit, Person oder Aufgabe suchen …",
    filters: [
      {
        name: "invoiced",
        label: "Abrechnung",
        options: [
          ["false", "Offen"],
          ["true", "Abgerechnet"],
        ],
      },
    ],
  },
  customerTimes: { placeholder: "Nach Tätigkeit suchen …", filters: [] },
  tasks: {
    placeholder: "Nach Titel suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["todo", "Offen"],
          ["doing", "In Arbeit"],
          ["review", "Prüfung"],
          ["done", "Erledigt"],
        ],
      },
    ],
  },
  invoices: {
    placeholder: "Nach Nummer, Titel oder Kunde suchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["open", "Offen"],
          ["overdue", "Überfällig"],
          ["partially_paid", "Teilweise bezahlt"],
          ["paid", "Bezahlt"],
          ["cancelled", "Storniert"],
        ],
      },
      {
        name: "type",
        label: "Art",
        options: [
          ["invoice", "Rechnung"],
          ["advance", "Abschlagsrechnung"],
          ["partial", "Teilrechnung"],
          ["final", "Schlussrechnung"],
          ["cancellation", "Stornorechnung"],
        ],
      },
    ],
  },
  runs: {
    placeholder: "Nach Fehlermeldung suchen …",
    filters: [
      {
        name: "result",
        label: "Ergebnis",
        options: [
          ["success", "Erfolgreich"],
          ["error", "Fehler"],
        ],
      },
    ],
  },
  documents: {
    placeholder: "Nach Name, Ordner oder Kunde suchen …",
    filters: [
      {
        name: "type",
        label: "Dateityp",
        options: [
          ["pdf", "PDF"],
          ["image", "Bilder"],
          ["other", "Andere"],
        ],
      },
      {
        name: "visibility",
        label: "Sichtbarkeit",
        options: [
          ["internal", "Intern"],
          ["customer", "Kunde"],
          ["contacts", "Ausgewählte Kontakte"],
        ],
      },
      archive,
    ],
  },
  customerDocuments: {
    placeholder: "Nach Name oder Ordner suchen …",
    filters: [
      {
        name: "type",
        label: "Dateityp",
        options: [
          ["pdf", "PDF"],
          ["image", "Bilder"],
          ["other", "Andere"],
        ],
      },
    ],
  },
  tickets: {
    placeholder: "Tickets und Nachrichten durchsuchen …",
    filters: [
      {
        name: "status",
        label: "Status",
        options: [
          ["open", "Offen"],
          ["in_progress", "In Bearbeitung"],
          ["waiting", "Wartet auf Antwort"],
          ["closed", "Geschlossen"],
        ],
      },
      {
        name: "type",
        label: "Art",
        options: [
          ["support", "Support"],
          ["bug", "Fehler"],
          ["message", "Nachricht"],
          ["billing", "Rechnungsfrage"],
        ],
      },
      priority,
      archive,
    ],
  },
} satisfies Record<string, ListFilters>

export type ListName = keyof typeof lists

export const listFilters = (list: ListName): ListFilters => lists[list]

/** Parameter in der Adresse; mehrere Listen einer Seite unterscheiden sich durch `param`. */
export const fieldName = (param: string, name: string) =>
  param === "page" ? name : `${param}_${name}`

/** Namen aller Such- und Filterfelder (ohne Präfix), etwa um eine gefilterte Liste zu erkennen. */
export const searchFieldNames = new Set<string>([
  "q",
  ...Object.values(lists).flatMap((list) =>
    (list as ListFilters).filters
      // Sortieren ändert nur die Reihenfolge, nicht die Treffer.
      .filter((filter) => filter.name !== "sort")
      .map((filter) => filter.name)
  ),
])
