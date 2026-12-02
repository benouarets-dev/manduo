export type SKRChart = "SKR04" | "SKR03"

export type SKRCategoryGroup =
  | "Banken / Finanzen"
  | "Betriebsbedarf"
  | "Büro"
  | "Dienstleistung / Beratung"
  | "Fahrzeug"
  | "IT & Software"
  | "Marketing"
  | "Miete & Raum"
  | "Reise"
  | "Steuern & Versicherung"
  | "Waren & Material"
  | "Erlöse"

export type SKRCategory = {
  id: string
  name: string
  group: SKRCategoryGroup
  voucherType: "expense" | "income"
  skr04: string
  skr03: string
  defaultTaxRate: number
  description: string
  keywords: string[]
  defaultFavorite?: boolean
}

export const SKR_EXPENSE_GROUPS: SKRCategoryGroup[] = [
  "Banken / Finanzen",
  "Betriebsbedarf",
  "Büro",
  "Dienstleistung / Beratung",
  "Fahrzeug",
  "IT & Software",
  "Marketing",
  "Miete & Raum",
  "Reise",
  "Steuern & Versicherung",
  "Waren & Material",
]

export const SKR_INCOME_GROUPS: SKRCategoryGroup[] = ["Erlöse"]

export const SKR_CATEGORIES: SKRCategory[] = [
  // Dienstleistung / Beratung
  {
    id: "freelancer-agency",
    name: "Dienstleister, Agenturen & Freelancer",
    group: "Dienstleistung / Beratung",
    voucherType: "expense",
    skr04: "5900",
    skr03: "3100",
    defaultTaxRate: 1900,
    description:
      "Externe Dienstleistungen wie eine Marketingagentur, Freelancer oder Subunternehmer, die für dein Unternehmen arbeiten.",
    keywords: ["fremdleistungen", "subunternehmer", "agentur", "freelancer", "extern"],
    defaultFavorite: true,
  },
  {
    id: "legal-tax",
    name: "Rechts- & Steuerberatung",
    group: "Dienstleistung / Beratung",
    voucherType: "expense",
    skr04: "6825",
    skr03: "4950",
    defaultTaxRate: 1900,
    description:
      "Honorare für Steuerberater, Wirtschaftsprüfer, Rechtsanwälte und Buchführungsdienstleistungen.",
    keywords: ["steuerberater", "anwalt", "rechtsberatung", "notar", "buchhaltung"],
  },
  // Marketing
  {
    id: "marketing-ads",
    name: "Marketing & Werbung",
    group: "Marketing",
    voucherType: "expense",
    skr04: "6600",
    skr03: "4600",
    defaultTaxRate: 1900,
    description:
      "Alles, womit du dein Unternehmen bekannt machst: Anzeigen, Sponsoring, Flyer, Online-Marketing, Social-Media-Kampagnen oder Messeauftritte.",
    keywords: ["werbekosten", "ads", "google", "meta", "flyer", "messe", "sponsoring"],
    defaultFavorite: true,
  },
  {
    id: "hospitality",
    name: "Bewirtung (geschäftlich)",
    group: "Marketing",
    voucherType: "expense",
    skr04: "6640",
    skr03: "4650",
    defaultTaxRate: 1900,
    description:
      "Geschäftliche Restaurantbesuche mit Kunden oder Partnern (70 % abzugsfähig, Bewirtungsbeleg erforderlich).",
    keywords: ["restaurant", "essen", "bewirtungsbeleg", "kundenessen"],
  },
  // Büro
  {
    id: "office-supplies",
    name: "Bürobedarf",
    group: "Büro",
    voucherType: "expense",
    skr04: "6815",
    skr03: "4930",
    defaultTaxRate: 1900,
    description:
      "Alles, was du an Verbrauchsmaterialien im Büroalltag benötigst: Stifte, Papier, Druckerpatronen oder Etikettendrucker.",
    keywords: ["büromaterial", "papier", "toner", "stifte", "ordner"],
    defaultFavorite: true,
  },
  {
    id: "postage-telecom",
    name: "Porto, Telefon & Internet",
    group: "Büro",
    voucherType: "expense",
    skr04: "6805",
    skr03: "4920",
    defaultTaxRate: 1900,
    description:
      "Briefmarken, Paketversand (DHL/DPD), Mobilfunkverträge und geschäftliche Internetanschlüsse.",
    keywords: ["porto", "telefon", "internet", "handy", "dhl", "post", "telekom"],
  },
  {
    id: "literature",
    name: "Fachliteratur & Zeitschriften",
    group: "Büro",
    voucherType: "expense",
    skr04: "6820",
    skr03: "4940",
    defaultTaxRate: 700,
    description:
      "Fachbücher, eBooks und Abonnements beruflicher Fachzeitschriften.",
    keywords: ["bücher", "zeitschrift", "fachbuch", "magazin"],
  },
  // IT & Software
  {
    id: "software-licenses",
    name: "Software Abos & Lizenzen",
    group: "IT & Software",
    voucherType: "expense",
    skr04: "6837",
    skr03: "4964",
    defaultTaxRate: 1900,
    description:
      "Apps, Programme und Software, die du für dein Unternehmen nutzt und für deren Nutzung du monatliche oder jährliche Gebühren zahlst.",
    keywords: ["saas", "abo", "lizenz", "software", "microsoft", "adobe", "github", "figma"],
    defaultFavorite: true,
  },
  {
    id: "hosting-cloud",
    name: "Hosting, Domains & Cloud",
    group: "IT & Software",
    voucherType: "expense",
    skr04: "6806",
    skr03: "4925",
    defaultTaxRate: 1900,
    description:
      "Server, Webhosting, Cloud-Infrastruktur, Domains und E-Mail-Dienste (z. B. Hetzner, Cloudflare, AWS).",
    keywords: ["server", "domain", "cloud", "hetzner", "aws", "cloudflare", "hosting"],
    defaultFavorite: true,
  },
  {
    id: "gwg-hardware",
    name: "Arbeitsmittel & GWG (bis 800 € netto)",
    group: "IT & Software",
    voucherType: "expense",
    skr04: "6262",
    skr03: "4855",
    defaultTaxRate: 1900,
    description:
      "Sofort abschreibbare geringwertige Wirtschaftsgüter bis 800 € netto wie Monitore, Tastaturen, Smartphones oder kleine Werkzeuge.",
    keywords: ["gwg", "hardware", "monitor", "laptop", "werkzeug", "arbeitsmittel"],
  },
  // Banken / Finanzen
  {
    id: "bank-fees",
    name: "Kontoführung & Transaktionskosten",
    group: "Banken / Finanzen",
    voucherType: "expense",
    skr04: "6855",
    skr03: "4970",
    defaultTaxRate: 0,
    description:
      "Monatliche Kontoführungsgebühren, Kartenentgelte sowie Gebühren von Zahlungsdienstleistern (z. B. Stripe, PayPal, Mollie).",
    keywords: ["bankgebühren", "kontoführung", "stripe", "paypal", "nebenkosten des geldverkehrs"],
    defaultFavorite: true,
  },
  {
    id: "interest-expense",
    name: "Zinsen & Finanzierungskosten",
    group: "Banken / Finanzen",
    voucherType: "expense",
    skr04: "7310",
    skr03: "2110",
    defaultTaxRate: 0,
    description:
      "Kreditzinsen, Kontokorrentzinsen und Finanzierungsgebühren für betriebliche Darlehen.",
    keywords: ["zinsen", "kredit", "darlehen", "finanzierung"],
  },
  // Betriebsbedarf
  {
    id: "operating-supplies",
    name: "Betriebsbedarf & Verbrauchsmaterial",
    group: "Betriebsbedarf",
    voucherType: "expense",
    skr04: "6845",
    skr03: "4980",
    defaultTaxRate: 1900,
    description:
      "Sonstige Verbrauchsmaterialien, Werkzeuge, Verpackungen und Kleinteile für den laufenden Betrieb.",
    keywords: ["verbrauchsmaterial", "verpackung", "betriebsbedarf", "kleinteile"],
  },
  {
    id: "training",
    name: "Fortbildung & Seminare",
    group: "Betriebsbedarf",
    voucherType: "expense",
    skr04: "6821",
    skr03: "4945",
    defaultTaxRate: 1900,
    description:
      "Kurse, Workshops, Konferenzen und Weiterbildungen für dich oder dein Team.",
    keywords: ["weiterbildung", "seminar", "kurs", "konferenz", "schulung"],
  },
  // Fahrzeug
  {
    id: "vehicle-fuel",
    name: "Laufende KFZ-Betriebskosten & Tanken",
    group: "Fahrzeug",
    voucherType: "expense",
    skr04: "6530",
    skr03: "4530",
    defaultTaxRate: 1900,
    description:
      "Kraftstoff, Ladestrom, Autowäsche, Parkgebühren und laufende Pflege für Betriebsfahrzeuge.",
    keywords: ["kfz", "tanken", "benzin", "diesel", "strom", "parken", "auto"],
  },
  {
    id: "vehicle-repair",
    name: "KFZ-Reparaturen & Wartung",
    group: "Fahrzeug",
    voucherType: "expense",
    skr04: "6540",
    skr03: "4540",
    defaultTaxRate: 1900,
    description:
      "Werkstattkosten, Inspektionen, Reifenwechsel, TÜV und Ersatzteile für Geschäftsfahrzeuge.",
    keywords: ["werkstatt", "reparatur", "reifen", "tüv", "inspektion"],
  },
  // Miete & Raum
  {
    id: "rent-office",
    name: "Miete & Raumkosten",
    group: "Miete & Raum",
    voucherType: "expense",
    skr04: "6310",
    skr03: "4210",
    defaultTaxRate: 1900,
    description:
      "Büromiete, Coworking-Space, Lagerflächen sowie Strom-, Gas- und Nebenkosten.",
    keywords: ["miete", "büro", "coworking", "nebenkosten", "strom", "lager"],
  },
  // Reise
  {
    id: "travel-costs",
    name: "Reise- & Fahrtkosten",
    group: "Reise",
    voucherType: "expense",
    skr04: "6670",
    skr03: "4670",
    defaultTaxRate: 1900,
    description:
      "Bahn- und Flugtickets, Hotels, Mietwagen und Taxi bei Geschäftsreisen.",
    keywords: ["reise", "bahn", "hotel", "flug", "übernachtung", "fahrtkosten", "taxi"],
  },
  // Steuern & Versicherung
  {
    id: "insurance-fees",
    name: "Versicherungen & Beiträge",
    group: "Steuern & Versicherung",
    voucherType: "expense",
    skr04: "6400",
    skr03: "4360",
    defaultTaxRate: 0,
    description:
      "Betriebshaftpflicht, Berufshaftpflicht, Cyberversicherung sowie IHK-/HWK- und Verbandsbeiträge.",
    keywords: ["versicherung", "haftpflicht", "ihk", "beitrag", "kammer"],
  },
  // Waren & Material
  {
    id: "goods-purchase",
    name: "Wareneinkauf",
    group: "Waren & Material",
    voucherType: "expense",
    skr04: "5400",
    skr03: "3400",
    defaultTaxRate: 1900,
    description:
      "Einkauf von Handelswaren, Rohstoffen und Hardware-Komponenten zum Weiterverkauf.",
    keywords: ["wareneingang", "wareneinkauf", "handelsware", "material", "lager"],
  },
  // Erlöse (Einnahmen)
  {
    id: "revenue-19",
    name: "Erlöse 19 % USt",
    group: "Erlöse",
    voucherType: "income",
    skr04: "4400",
    skr03: "8400",
    defaultTaxRate: 1900,
    description:
      "Reguläre Einnahmen aus Dienstleistungen und Produktverkäufen mit 19 % Umsatzsteuer.",
    keywords: ["umsatz", "einnahme", "erlös", "19%"],
    defaultFavorite: true,
  },
  {
    id: "revenue-small-business",
    name: "Erlöse als Kleinunternehmer (§ 19 UStG)",
    group: "Erlöse",
    voucherType: "income",
    skr04: "4185",
    skr03: "8195",
    defaultTaxRate: 0,
    description:
      "Umsatzsteuerfreie Einnahmen nach § 19 Abs. 1 UStG für Kleinunternehmer.",
    keywords: ["kleinunternehmer", "umsatz", "§19", "steuerfrei"],
    defaultFavorite: true,
  },
  {
    id: "interest-income",
    name: "Sonstige Zinsen und ähnliche Erträge",
    group: "Erlöse",
    voucherType: "income",
    skr04: "7100",
    skr03: "2650",
    defaultTaxRate: 0,
    description:
      "Habenzinsen auf Geschäftskonten, Tagesgeld oder Rückerstattungen.",
    keywords: ["zinsen", "ertrag", "tagesgeld", "erstattung"],
  },
]

export function skrCodeFor(cat: SKRCategory, chart: SKRChart): string {
  return chart === "SKR03" ? cat.skr03 : cat.skr04
}

export function findSKRCategory(
  nameOrCode: string,
  chart: SKRChart = "SKR04"
): SKRCategory | undefined {
  const needle = nameOrCode.trim().toLowerCase()
  if (!needle) return undefined
  return SKR_CATEGORIES.find(
    (c) =>
      c.name.toLowerCase() === needle ||
      c.skr04 === needle ||
      c.skr03 === needle ||
      skrCodeFor(c, chart) === needle ||
      c.keywords.some((k) => needle.includes(k))
  )
}
