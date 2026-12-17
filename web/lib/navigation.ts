import {
  AppWindowIcon,
  AtSignIcon,
  Building2Icon,
  CalendarIcon,
  ChartColumnIcon,
  CircleHelpIcon,
  ClipboardCheckIcon,
  CoinsIcon,
  CreditCardIcon,
  FileSpreadsheetIcon,
  FileTextIcon,
  FilesIcon,
  FolderKanbanIcon,
  GlobeIcon,
  InboxIcon,
  KeyRoundIcon,
  LandmarkIcon,
  LayersIcon,
  LayoutDashboardIcon,
  MailIcon,
  MessagesSquareIcon,
  PackageIcon,
  PaletteIcon,
  PlugIcon,
  PrinterIcon,
  ReceiptIcon,
  ReceiptTextIcon,
  SettingsIcon,
  ShieldCheckIcon,
  SparklesIcon,
  StoreIcon,
  UsersIcon,
  WarehouseIcon,
  WorkflowIcon,
  type LucideIcon,
} from "lucide-react"

type NavigationLink = { href: string; label: string; icon: LucideIcon }

type Section = {
  label?: string
  items: (NavigationLink & {
    children?: NavigationLink[]
    /** Eigene Übersichtsseite eines Bereichs, dessen Link zur ersten Unterseite führt. */
    overview?: string
  })[]
}

type StaffWorkspace = "verwaltung" | "administration"

/** Einstellungen und Werkzeuge; in beiden Arbeitsbereichen unten in der Seitenleiste. */
const shared: Section = {
  items: [
    {
      href: "/settings",
      label: "Einstellungen",
      icon: SettingsIcon,
      children: [
        { href: "/settings", label: "Allgemein", icon: SettingsIcon },
        { href: "/integrations", label: "Integrationen", icon: PlugIcon },
        {
          href: "/automations",
          label: "Automatisierungen",
          icon: WorkflowIcon,
        },
        { href: "/assistant", label: "KI-Assistent", icon: SparklesIcon },
      ],
    },
  ],
}

const invoices = {
  href: "/invoices",
  label: "Rechnungen",
  icon: ReceiptTextIcon,
}

const collab = [
  { href: "/tickets", label: "Tickets", icon: MessagesSquareIcon },
  { href: "/documents", label: "Dokumente", icon: FilesIcon },
  { href: "/letters", label: "Geschäftsbriefe", icon: MailIcon },
  { href: "/mail-log", label: "E-Mail-Protokoll", icon: InboxIcon },
]

const portalSales = [
  { href: "/requests", label: "Anfragen", icon: InboxIcon },
  { href: "/projects", label: "Projekte", icon: FolderKanbanIcon },
]

/**
 * Bereiche der Seitenleiste; Breadcrumb und Schnellsuche leiten sich daraus ab. Wenige
 * Hauptpunkte, die sich wie in Notion aufklappen; der Hauptpunkt führt zur ersten Unterseite.
 */
const staff: Section[] = [
  {
    items: [
      { href: "/overview", label: "Übersicht", icon: LayoutDashboardIcon },
      {
        href: "/customers",
        label: "Kunden",
        icon: UsersIcon,
        children: [
          { href: "/customers", label: "Kontakte", icon: UsersIcon },
          { href: "/crm", label: "CRM", icon: LayersIcon },
          { href: "/bookings", label: "Termine", icon: CalendarIcon },
        ],
      },
      {
        href: "/quotes",
        label: "Verkauf",
        icon: FileTextIcon,
        children: [
          { href: "/quotes", label: "Angebote", icon: FileTextIcon },
          { href: "/orders", label: "Aufträge", icon: ClipboardCheckIcon },
          { href: "/projects", label: "Projekte", icon: FolderKanbanIcon },
        ],
      },
      {
        href: "/invoices",
        label: "Finanzen",
        icon: ReceiptTextIcon,
        children: [
          invoices,
          { href: "/expenses", label: "Ausgaben", icon: ReceiptIcon },
          { href: "/payments", label: "Zahlungen", icon: LandmarkIcon },
          { href: "/reporting", label: "Auswertungen", icon: ChartColumnIcon },
        ],
      },
      {
        href: "/articles",
        label: "Artikel",
        icon: PackageIcon,
        children: [
          {
            href: "/articles",
            label: "Artikel & Leistungen",
            icon: PackageIcon,
          },
          { href: "/inventory", label: "Lager", icon: WarehouseIcon },
        ],
      },
      {
        href: "/tickets",
        label: "Kommunikation",
        icon: MessagesSquareIcon,
        children: collab,
      },
    ],
  },
]

const administration: Section[] = [
  {
    label: "Managed Service",
    items: [
      {
        href: "/mail",
        label: "E-Mail",
        icon: AtSignIcon,
        children: [
          { href: "/mail/mailboxes", label: "Postfächer", icon: MailIcon },
          { href: "/mail/domains", label: "Domains", icon: GlobeIcon },
          { href: "/mail/tenants", label: "Tenants", icon: Building2Icon },
        ],
      },
      { href: "/packages", label: "Pakete", icon: PackageIcon },
      { href: "/print", label: "Druckservice", icon: PrinterIcon },
    ],
  },
  {
    label: "Website",
    items: [
      {
        href: "/websites",
        label: "Websites",
        icon: AppWindowIcon,
        children: [
          { href: "/websites", label: "Websites", icon: AppWindowIcon },
          { href: "/cms", label: "Inhalte", icon: LayersIcon },
          { href: "/forms", label: "Formulare", icon: FileSpreadsheetIcon },
        ],
      },
    ],
  },
]

const portal: Section[] = [
  {
    items: [
      { href: "/", label: "Meine Vorgänge", icon: LayoutDashboardIcon },
      {
        href: "/requests",
        label: "Vorgänge",
        icon: InboxIcon,
        children: portalSales,
      },
      {
        href: "/tickets",
        label: "Kommunikation",
        icon: MessagesSquareIcon,
        children: [
          collab[0],
          {
            href: "/documents",
            label: "Dokumente & Briefe",
            icon: FilesIcon,
          },
          {
            href: "/documents/brand-kit",
            label: "Brand-Kit",
            icon: PaletteIcon,
          },
        ],
      },
      {
        href: "/email",
        label: "Dienste",
        icon: AtSignIcon,
        children: [
          { href: "/email", label: "E-Mail", icon: AtSignIcon },
          { href: "/email/mailboxes", label: "Postfächer", icon: MailIcon },
          { href: "/email/domains", label: "Domains", icon: GlobeIcon },
          { href: "/print", label: "Druckservice", icon: PrinterIcon },
        ],
      },
      {
        href: "/billing",
        label: "Abrechnung",
        icon: ReceiptTextIcon,
        children: [
          {
            href: "/billing/subscriptions",
            label: "Abonnements",
            icon: PackageIcon,
          },
          {
            href: "/billing/quotes",
            label: "Angebote",
            icon: FileTextIcon,
          },
          {
            href: "/billing/invoices",
            label: "Rechnungen",
            icon: ReceiptTextIcon,
          },
          {
            href: "/billing/payment-method",
            label: "Zahlungsmethode",
            icon: CreditCardIcon,
          },
          { href: "/billing/credit", label: "Guthaben", icon: CoinsIcon },
          { href: "/licenses", label: "Lizenzen", icon: KeyRoundIcon },
        ],
      },
      {
        href: "/employees",
        label: "Unternehmen",
        icon: Building2Icon,
        children: [
          { href: "/employees", label: "Mitarbeiter", icon: UsersIcon },
          { href: "/marketplace", label: "Marktplatz", icon: StoreIcon },
          { href: "/privacy", label: "Datenschutz", icon: ShieldCheckIcon },
        ],
      },
    ],
  },
  {
    items: [
      {
        href: "/settings",
        label: "Einstellungen",
        icon: SettingsIcon,
        children: [
          { href: "/settings", label: "Konto", icon: SettingsIcon },
          { href: "/help", label: "Hilfe", icon: CircleHelpIcon },
        ],
      },
    ],
  },
]

const navigation = { staff, portal, portalFinance: portal, portalAdmin: portal }
export type Area = keyof typeof navigation

/** Was nur ohne führendes sevDesk eine Wirkung hat. */
const unmanaged = ["/orders"]

/** Alle Ziele eines Bereichs, Unterseiten eingeschlossen. */
function hrefsOf(section: Section) {
  return section.items.flatMap((item) => [
    item.href,
    ...(item.children ?? []).map((child) => child.href),
  ])
}

export function staffWorkspace(
  pathname: string,
  preferred: string | null
): StaffWorkspace {
  if (
    administration.some((section) =>
      hrefsOf(section).some((href) => isActive(pathname, href))
    )
  ) {
    return "administration"
  }
  return preferred === "administration" &&
    hrefsOf(shared).some((href) => isActive(pathname, href))
    ? "administration"
    : "verwaltung"
}

export function workspaceHref(href: string, workspace?: StaffWorkspace) {
  return workspace === "administration" && hrefsOf(shared).includes(href)
    ? `${href}?area=administration`
    : href
}

export function sectionsFor(
  area: Area,
  managed: boolean,
  workspace?: StaffWorkspace,
  hasBrandKit = false,
  canShop = area === "portalAdmin",
  /** Seiten ausgeschalteter Apps; sie verschwinden aus Navigation und Suche. */
  hidden: string[] = []
): Section[] {
  const sections =
    area !== "staff"
      ? navigation[area]
      : workspace === "administration"
        ? [...administration, shared]
        : workspace === "verwaltung"
          ? [...staff, shared]
          : [...staff, ...administration, shared]
  const visible = (item: NavigationLink) =>
    !hidden.some((page) => isActive(item.href, page)) &&
    (!managed || !unmanaged.includes(item.href)) &&
    (item.href !== "/employees" || area === "portalAdmin") &&
    ((item.href !== "/marketplace" && item.href !== "/licenses") || canShop)
  return sections.map((section) => ({
    ...section,
    items: section.items
      // Bereiche mit Unterseiten bleiben, solange eine Unterseite sichtbar ist.
      .filter((item) => item.children !== undefined || visible(item))
      .map((item) => {
        if (!item.children) return item
        let children = item.children.filter(
          (child) =>
            visible(child) &&
            (child.href !== "/documents/brand-kit" ||
              area === "staff" ||
              hasBrandKit)
        )
        if (area === "portal" && item.href === "/billing") {
          children = children.filter(
            ({ href }) =>
              href === "/billing/subscriptions" ||
              href === "/billing/quotes" ||
              href === "/billing/credit"
          )
        }
        // Der Bereich führt zur ersten sichtbaren Unterseite.
        return {
          ...item,
          href: children[0]?.href ?? item.href,
          overview: item.href,
          children,
        }
      })
      .filter((item) => !item.children || item.children.length > 0)
      // Mit nur einer Unterseite wird der Bereich zum einfachen Link dorthin.
      .map((item) =>
        item.children?.length === 1 ? { ...item.children[0] } : item
      ),
  }))
}

export function isActive(pathname: string, href: string) {
  if (href === "/") return pathname === "/"
  if (href === "/billing") {
    return ["/billing", "/quotes", "/orders", "/invoices", "/licenses"].some(
      (section) => `${pathname}/`.startsWith(`${section}/`)
    )
  }
  if (href === "/billing/quotes" && isActive(pathname, "/quotes")) return true
  if (href === "/billing/invoices" && isActive(pathname, "/invoices"))
    return true
  return `${pathname}/`.startsWith(`${href}/`)
}

export function navigationLinks(sections: Section[]) {
  return sections.flatMap((section) =>
    section.items.flatMap(({ children, ...item }) => [
      ...(children ?? []).map((child) => ({ ...child, section: item.label })),
      // Ein Hauptpunkt, der nur zu seiner ersten Unterseite führt, erscheint nicht doppelt.
      ...(children?.some((child) => child.href === item.href)
        ? []
        : [{ ...item, section: section.label }]),
    ])
  )
}

/** Ist ein Hauptpunkt oder eine seiner Unterseiten geöffnet? */
export function isActiveItem(
  pathname: string,
  item: NavigationLink & { children?: NavigationLink[]; overview?: string }
) {
  return (
    isActive(pathname, item.href) ||
    (item.overview !== undefined && pathname === item.overview) ||
    (item.children ?? []).some((child) => isActive(pathname, child.href))
  )
}

/** Übersichtsseite eines Bereichs (z. B. /billing), die selbst kein Menüeintrag ist. */
export function overviewPlace(sections: Section[], pathname: string) {
  for (const section of sections) {
    for (const item of section.items) {
      if (item.overview && item.overview === pathname) {
        return {
          href: item.overview,
          label: item.label,
          section: section.label,
        }
      }
    }
  }
  return undefined
}
