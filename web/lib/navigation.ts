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
  items: (NavigationLink & { children?: NavigationLink[] })[]
}

type StaffWorkspace = "verwaltung" | "administration"

const shared: Section = {
  label: "System",
  items: [
    { href: "/integrations", label: "Integrationen", icon: PlugIcon },
    { href: "/automations", label: "Automatisierungen", icon: WorkflowIcon },
    { href: "/assistant", label: "KI-Assistent", icon: SparklesIcon },
    { href: "/settings", label: "Einstellungen", icon: SettingsIcon },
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

/** Bereiche der Seitenleiste; Breadcrumb und Schnellsuche leiten sich daraus ab. */
const staff: Section[] = [
  {
    items: [
      { href: "/overview", label: "Übersicht", icon: LayoutDashboardIcon },
      { href: "/reporting", label: "Reporting", icon: ChartColumnIcon },
    ],
  },
  {
    label: "Vertrieb",
    items: [
      { href: "/crm", label: "CRM", icon: UsersIcon },
      { href: "/customers", label: "Kontakte", icon: UsersIcon },
      { href: "/orders", label: "Aufträge", icon: ClipboardCheckIcon },
      { href: "/projects", label: "Projekte", icon: FolderKanbanIcon },
      { href: "/bookings", label: "Termine", icon: CalendarIcon },
    ],
  },
  {
    label: "Rechnungswesen",
    items: [
      { href: "/quotes", label: "Angebote", icon: FileTextIcon },
      invoices,
      {
        href: "/expenses",
        label: "Ausgaben",
        icon: ReceiptIcon,
      },
      {
        href: "/payments",
        label: "Zahlungen",
        icon: LandmarkIcon,
      },
    ],
  },
  {
    label: "Inventar",
    items: [
      { href: "/articles", label: "Artikel", icon: PackageIcon },
      { href: "/inventory", label: "Lager", icon: WarehouseIcon },
    ],
  },
  { label: "Kommunikation", items: collab },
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
      { href: "/websites", label: "Websites", icon: AppWindowIcon },
      { href: "/cms", label: "Inhalte", icon: LayersIcon },
      { href: "/forms", label: "Formulare", icon: FileSpreadsheetIcon },
    ],
  },
]

const portal: Section[] = [
  {
    items: [{ href: "/", label: "Meine Vorgänge", icon: LayoutDashboardIcon }],
  },
  { label: "Vorgänge", items: portalSales },
  {
    label: "Kommunikation",
    items: [
      collab[0],
      {
        href: "/documents",
        label: "Dokumente & Geschäftsbriefe",
        icon: FilesIcon,
        children: [
          {
            href: "/documents/brand-kit",
            label: "Brand-Kit",
            icon: PaletteIcon,
          },
        ],
      },
    ],
  },
  {
    label: "Managed Service",
    items: [
      {
        href: "/email",
        label: "E-Mail",
        icon: AtSignIcon,
        children: [
          { href: "/email/mailboxes", label: "Postfächer", icon: MailIcon },
          { href: "/email/domains", label: "Domains", icon: GlobeIcon },
        ],
      },
      { href: "/print", label: "Druckservice", icon: PrinterIcon },
    ],
  },
  {
    label: "Verwaltung",
    items: [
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
      { href: "/employees", label: "Mitarbeiter", icon: UsersIcon },
      { href: "/marketplace", label: "Marktplatz", icon: StoreIcon },
      { href: "/privacy", label: "Datenschutz", icon: ShieldCheckIcon },
    ],
  },
  {
    label: "Konto",
    items: [
      { href: "/settings", label: "Einstellungen", icon: SettingsIcon },
      { href: "/help", label: "Hilfe", icon: CircleHelpIcon },
    ],
  },
]

const navigation = { staff, portal, portalFinance: portal, portalAdmin: portal }
export type Area = keyof typeof navigation

/** Was nur ohne führendes sevDesk eine Wirkung hat. */
const unmanaged = ["/orders"]

export function staffWorkspace(
  pathname: string,
  preferred: string | null
): StaffWorkspace {
  if (
    administration.some((section) =>
      section.items.some(({ href }) => isActive(pathname, href))
    )
  ) {
    return "administration"
  }
  return preferred === "administration" &&
    shared.items.some(({ href }) => isActive(pathname, href))
    ? "administration"
    : "verwaltung"
}

export function workspaceHref(href: string, workspace?: StaffWorkspace) {
  return workspace === "administration" &&
    shared.items.some((item) => item.href === href)
    ? `${href}?area=administration`
    : href
}

export function sectionsFor(
  area: Area,
  managed: boolean,
  workspace?: StaffWorkspace,
  hasBrandKit = false,
  canShop = area === "portalAdmin"
): Section[] {
  const sections =
    area !== "staff"
      ? navigation[area]
      : workspace === "administration"
        ? [...administration, shared]
        : workspace === "verwaltung"
          ? [...staff, shared]
          : [...staff, ...administration, shared]
  return sections.map((section) => ({
    ...section,
    items: section.items
      .filter(
        (item) =>
          (!managed || !unmanaged.includes(item.href)) &&
          (item.href !== "/employees" || area === "portalAdmin") &&
          ((item.href !== "/marketplace" && item.href !== "/licenses") ||
            canShop)
      )
      .map((item) => {
        if (area !== "staff" && !hasBrandKit && item.href === "/documents")
          return { ...item, children: undefined }
        if (area === "portal" && item.href === "/billing")
          return {
            ...item,
            children: item.children?.filter(
              ({ href }) =>
                href === "/billing/subscriptions" ||
                href === "/billing/quotes" ||
                href === "/billing/credit"
            ),
          }
        if (area !== "staff" && item.href === "/billing" && !canShop)
          return {
            ...item,
            children: item.children?.filter(({ href }) => href !== "/licenses"),
          }
        return item
      }),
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
      { ...item, section: section.label },
    ])
  )
}
