import {
  ArrowUpRightIcon,
  ClipboardCheckIcon,
  FileTextIcon,
  FolderKanbanIcon,
  ReceiptTextIcon,
  Table2Icon,
  UsersRoundIcon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { PackageImport } from "@/components/crm/package-import"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { api, type Me, type Schemas } from "@/lib/api"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "CRM" }

const modules = [
  {
    href: "/customers",
    name: "Kontakte",
    details: "Kundenakten und Kontakthistorie",
    icon: UsersRoundIcon,
  },
  {
    href: "/quotes",
    name: "Angebote",
    details: "Konditionen und Angebote",
    icon: FileTextIcon,
  },
  {
    href: "/orders",
    name: "Aufträge",
    details: "Beauftragte Leistungen",
    icon: ClipboardCheckIcon,
  },
  {
    href: "/projects",
    name: "Projekte",
    details: "Umsetzung und Zusammenarbeit",
    icon: FolderKanbanIcon,
  },
  {
    href: "/invoices",
    name: "Rechnungen",
    details: "Fakturierung und Zahlungsstand",
    icon: ReceiptTextIcon,
  },
]

export default async function Page() {
  const [catalog, me] = await Promise.all([
    api<Schemas["CRMCatalog"]>("/v1/crm"),
    api<Me>("/v1/me"),
  ])
  return (
    <>
      <PageHeader icon={UsersRoundIcon} title="CRM">
        {canManage(me) && (
          <PackageImport
            showTemplate={
              !catalog.tables.some((table) => table.key === "opportunities")
            }
          />
        )}
      </PageHeader>

      <section aria-labelledby="crm-modules" className="space-y-3">
        <h2 id="crm-modules" className="text-sm font-semibold">
          Stammdaten, Vertrieb und Buchhaltung
        </h2>
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {modules
            .filter(
              ({ href }) =>
                href !== "/invoices" ||
                (me.role !== "support" && me.role !== "readonly")
            )
            .map(({ href, name, details, icon: Icon }) => (
              <Link
                key={href}
                href={href}
                className="group flex items-start gap-3 rounded-xl border bg-card p-4 hover:bg-accent/40"
              >
                <Icon
                  className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                  aria-hidden
                />
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium">{name}</div>
                  <div className="mt-1 text-sm text-muted-foreground">
                    {details}
                  </div>
                </div>
                <ArrowUpRightIcon
                  className="size-4 text-muted-foreground"
                  aria-hidden
                />
              </Link>
            ))}
        </div>
      </section>

      <section aria-labelledby="crm-tables" className="space-y-3">
        <h2 id="crm-tables" className="text-sm font-semibold">
          Eigene Tabellen
        </h2>
        {catalog.tables.length === 0 ? (
          <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
            {canManage(me)
              ? "Importiere eine CRM-Vorlage oder ein eigenes Paket."
              : "Für diesen Mandanten sind noch keine eigenen Tabellen eingerichtet."}
          </p>
        ) : (
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            {catalog.tables.map((table) => {
              const workspacePackage = catalog.packages.find(({ tables }) =>
                tables?.some(({ key }) => key === table.key)
              )
              return (
                <Link
                  key={table.key}
                  href={`/crm/${table.key}`}
                  className="flex items-start gap-3 rounded-xl border bg-card p-4 hover:bg-accent/40"
                >
                  <Table2Icon
                    className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                    aria-hidden
                  />
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-medium">{table.name}</div>
                    {table.description && (
                      <div className="mt-1 text-sm text-muted-foreground">
                        {table.description}
                      </div>
                    )}
                    {workspacePackage && (
                      <Badge variant="outline" className="mt-2">
                        Version {workspacePackage.version}
                      </Badge>
                    )}
                  </div>
                  <ArrowUpRightIcon
                    className="size-4 text-muted-foreground"
                    aria-hidden
                  />
                </Link>
              )
            })}
          </div>
        )}
      </section>
    </>
  )
}
