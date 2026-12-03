"use client"

import {
  RowDialogItem,
  RowDialogMenu,
  RowDialogs,
} from "@/components/row-dialogs"

import {
  EyeIcon,
  EyeOffIcon,
  PackageIcon,
  PanelRightIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react"
import { useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  MailDetailFields,
  MailDetailsSheet,
} from "@/components/stalwart/mail-details-sheet"
import {
  MailRowAction,
  MailRowActions,
} from "@/components/stalwart/mail-row-actions"
import {
  formatMB,
  mailboxBillingCycles,
  MailListCell,
} from "@/components/stalwart/mailbox-cells"
import { deleteStalwartPackage } from "@/components/stalwart/actions"
import {
  PackageDialog,
  packageKindLabels,
  PRINT_CREDIT_KIND as PRINT_CREDIT,
  PRINT_SERVICE,
} from "@/components/stalwart/package-dialog"
import { saveCreditPack } from "@/components/printing/actions"
import { Badge } from "@/components/ui/badge"
import { DropdownMenuSeparator } from "@/components/ui/dropdown-menu"
import type { Article, PrintCreditPack, StalwartPackage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import type { Filter } from "@/lib/filters"
import { pageNumber, perPage } from "@/lib/paging"

const packageFilters: Filter[] = [
  {
    name: "kind",
    label: "Typ",
    options: [
      ...Object.entries(packageKindLabels),
      [PRINT_CREDIT, "Druckguthaben"],
    ],
  },
  {
    name: "article",
    label: "Artikelverknüpfung",
    options: [
      ["linked", "Verknüpft"],
      ["unlinked", "Ohne Artikel"],
    ],
  },
  {
    name: "cycle",
    label: "Rhythmus",
    options: Object.entries(mailboxBillingCycles),
  },
]

function DetailsItem() {
  return (
    <RowDialogItem name="details">
      <PanelRightIcon aria-hidden />
      Details
    </RowDialogItem>
  )
}

export function StalwartPackages({
  packages,
  creditPacks = [],
  articles,
  canManage,
  search,
}: {
  packages: StalwartPackage[]
  creditPacks?: PrintCreditPack[]
  articles: Article[]
  canManage: boolean
  search: string
}) {
  const router = useRouter()
  const params = useSearchParams()
  const service = params.get("service")
  const kind = params.get("kind")
  const article = params.get("article")
  const cycle = params.get("cycle")
  const term = search.toLowerCase()
  const services = [
    ...new Set([
      ...packages.map((pkg) => pkg.service),
      ...(creditPacks.length ? [PRINT_SERVICE] : []),
    ]),
  ].sort((a, b) => a.localeCompare(b, "de"))
  const tariffsByPackage = new Map<string, StalwartPackage[]>()
  for (const pkg of packages) {
    const id = pkg.familyId ?? pkg.id
    const tariffs = tariffsByPackage.get(id)
    if (tariffs) tariffs.push(pkg)
    else tariffsByPackage.set(id, [pkg])
  }
  const visiblePackages = packages
    .filter((pkg) => !pkg.familyId)
    .filter((pkg) => tariffsByPackage.get(pkg.id)?.some(matchesFilters))
  function matchesFilters(pkg: StalwartPackage) {
    if (service && pkg.service !== service) return false
    if (kind && pkg.kind !== kind) return false
    if (cycle && pkg.billingCycle !== cycle) return false
    if (article === "linked" && !pkg.articleId) return false
    if (article === "unlinked" && pkg.articleId) return false
    return [
      pkg.name,
      pkg.description,
      pkg.articleName,
      pkg.articleNumber,
      pkg.articleUnit,
      packageKindLabels[pkg.kind],
      mailboxBillingCycles[pkg.billingCycle],
    ]
      .join(" ")
      .toLowerCase()
      .includes(term)
  }
  const visibleCredit = creditPacks.filter((pack) => {
    if (service && service !== PRINT_SERVICE) return false
    if (kind && kind !== PRINT_CREDIT) return false
    if (cycle && cycle !== "one_time") return false
    if (article === "unlinked") return false
    return [pack.name, pack.articleName, PRINT_SERVICE, "Druckguthaben"]
      .join(" ")
      .toLowerCase()
      .includes(term)
  })
  const offset = (pageNumber(Object.fromEntries(params)) - 1) * perPage

  const [editingPkg, setEditingPkg] = React.useState<StalwartPackage | null>(
    null
  )
  const [editingCredit, setEditingCredit] =
    React.useState<PrintCreditPack | null>(null)

  async function toggleCredit(pack: PrintCreditPack) {
    const res = await saveCreditPack(pack.id, {
      name: pack.name,
      articleId: pack.articleId,
      creditCents: pack.creditCents,
      active: !pack.active,
    })
    if (res.ok) {
      toast.success(
        pack.active ? "Im Marktplatz ausgeblendet." : "Im Marktplatz angeboten."
      )
      router.refresh()
    } else {
      toast.error(res.error)
    }
  }

  return (
    <>
      <PageHeader
        icon={PackageIcon}
        title="Pakete"
        info="Lege Pakete nach Dienst an und verknüpfe pro Tarif einen Artikel."
      >
        {canManage && <PackageDialog articles={articles} />}
      </PageHeader>
      <ListView>
        <ListToolbar
          list="mailPackages"
          extraFilters={[
            {
              name: "service",
              label: "Dienst",
              options: services.map((name) => [name, name]),
            },
            ...packageFilters,
          ]}
        />
        <DataTable
          columns={["Paketname", "Dienst", "Kontingent", "Typ", ""]}
          empty={
            packages.length + creditPacks.length === 0
              ? "Noch keine Pakete angelegt."
              : "Keine passenden Pakete gefunden."
          }
          rows={[
            ...visiblePackages.map((pkg) => {
              const tariffs = tariffsByPackage.get(pkg.id) ?? [pkg]
              const linked = tariffs.filter((tariff) => tariff.articleId)
              return [
                <MailListCell
                  key="name"
                  primary={pkg.name}
                  secondary={pkg.description}
                />,
                <Badge key="service" variant="outline">
                  {pkg.service}
                </Badge>,
                <span
                  key="quota"
                  className="text-xs whitespace-nowrap tabular-nums"
                >
                  {[
                    pkg.quotaMb > 0
                      ? `${pkg.kind === "storage_addon" ? "+" : ""}${formatMB(pkg.quotaMb)}`
                      : "",
                    pkg.mailboxCount > 0
                      ? `${pkg.mailboxCount} ${pkg.mailboxCount === 1 ? "Postfach" : "Postfächer"}`
                      : "",
                  ]
                    .filter(Boolean)
                    .join(" · ") || "–"}
                </span>,
                <Badge key="type" variant="outline">
                  {packageKindLabels[pkg.kind]}
                </Badge>,
                <RowDialogs key={pkg.id}>
                  <PackageDetails packageInfo={pkg} tariffs={linked} />
                  {canManage ? (
                    <MailRowActions key={pkg.id} label={pkg.name}>
                      <DetailsItem />
                      <MailRowAction onClick={() => setEditingPkg(pkg)}>
                        <PencilIcon aria-hidden />
                        Bearbeiten
                      </MailRowAction>
                      <DropdownMenuSeparator />
                      <MailRowAction
                        variant="destructive"
                        onClick={async () => {
                          const result = await deleteStalwartPackage(pkg.id)
                          if (result.ok) {
                            toast.success("Paket gelöscht.")
                            router.refresh()
                          } else {
                            toast.error(result.error)
                          }
                        }}
                      >
                        <Trash2Icon aria-hidden />
                        Löschen
                      </MailRowAction>
                    </MailRowActions>
                  ) : (
                    <RowDialogMenu label={pkg.name}>
                      <DetailsItem />
                    </RowDialogMenu>
                  )}
                </RowDialogs>,
              ]
            }),
            ...visibleCredit.map((pack) => [
              <MailListCell
                key="name"
                primary={pack.name}
                secondary={pack.active ? "" : "Im Marktplatz ausgeblendet"}
              />,
              <Badge key="service" variant="outline">
                {PRINT_SERVICE}
              </Badge>,
              <span
                key="quota"
                className="text-xs whitespace-nowrap tabular-nums"
              >
                {formatCents(pack.creditCents)} Guthaben
              </span>,
              <Badge key="type" variant="outline">
                Druckguthaben
              </Badge>,
              <RowDialogs key={pack.id}>
                <MailDetailsSheet name={pack.name} description="Druckguthaben">
                  <MailDetailFields
                    title="Guthaben & Artikel"
                    fields={[
                      ["Dienst", PRINT_SERVICE],
                      ["Guthaben", formatCents(pack.creditCents)],
                      ["Artikel", pack.articleName],
                      ["Preis (netto)", formatCents(pack.priceCents)],
                      [
                        "Marktplatz",
                        pack.active ? "Wird angeboten" : "Ausgeblendet",
                      ],
                    ]}
                  />
                </MailDetailsSheet>
                {canManage ? (
                  <MailRowActions label={pack.name}>
                    <DetailsItem />
                    <MailRowAction onClick={() => setEditingCredit(pack)}>
                      <PencilIcon aria-hidden />
                      Bearbeiten
                    </MailRowAction>
                    <MailRowAction onClick={() => toggleCredit(pack)}>
                      {pack.active ? (
                        <EyeOffIcon aria-hidden />
                      ) : (
                        <EyeIcon aria-hidden />
                      )}
                      {pack.active
                        ? "Im Marktplatz ausblenden"
                        : "Im Marktplatz anbieten"}
                    </MailRowAction>
                  </MailRowActions>
                ) : (
                  <RowDialogMenu label={pack.name}>
                    <DetailsItem />
                  </RowDialogMenu>
                )}
              </RowDialogs>,
            ]),
          ].slice(offset, offset + perPage)}
        />
        <Pager total={visiblePackages.length + visibleCredit.length} />
      </ListView>
      {editingCredit && (
        <PackageDialog
          key={editingCredit.id}
          articles={articles}
          creditPack={editingCredit}
          onClose={() => setEditingCredit(null)}
        />
      )}
      {editingPkg && (
        <PackageDialog
          key={editingPkg.id}
          articles={articles}
          packageInfo={editingPkg}
          tariffs={tariffsByPackage.get(editingPkg.id)}
          onClose={() => setEditingPkg(null)}
        />
      )}
    </>
  )
}

function PackageDetails({
  packageInfo: pkg,
  tariffs,
}: {
  packageInfo: StalwartPackage
  tariffs: StalwartPackage[]
}) {
  const details: [string, React.ReactNode][] = [
    [
      "Pakettyp",
      <Badge key="kind" variant="outline">
        {packageKindLabels[pkg.kind]}
      </Badge>,
    ],
    ["Postfächer im Kontingent", pkg.mailboxCount.toLocaleString("de-DE")],
    ["Speicherkontingent", formatMB(pkg.quotaMb)],
    [
      "Abrechnungsrhythmus",
      (tariffs.length ? tariffs : [pkg])
        .map((tariff) => mailboxBillingCycles[tariff.billingCycle])
        .join(" · "),
    ],
    ["Angelegt am", formatDateTime(pkg.createdAt)],
  ]

  return (
    <MailDetailsSheet name={pkg.name} description="Paketdetails">
      {pkg.description && (
        <section className="space-y-2">
          <h3 className="font-medium">Beschreibung</h3>
          <p className="wrap-anywhere whitespace-pre-wrap text-muted-foreground">
            {pkg.description}
          </p>
        </section>
      )}
      <MailDetailFields title="Kontingent & Abrechnung" fields={details} />
      <section className="space-y-2">
        <h3 className="font-medium">Verknüpfte Artikel</h3>
        <div className="space-y-3 rounded-lg border bg-card p-3">
          {tariffs.map((tariff) => (
            <MailListCell
              key={tariff.id}
              primary={`${mailboxBillingCycles[tariff.billingCycle]} · ${tariff.articleName || "Artikel"}`}
              secondary={[
                tariff.articleNumber,
                tariff.articlePriceCents != null
                  ? formatCents(tariff.articlePriceCents)
                  : "",
                tariff.articleUnit,
              ]
                .filter(Boolean)
                .join(" · ")}
            />
          ))}
          {!tariffs.length && (
            <p className="text-muted-foreground">Kein Artikel verknüpft.</p>
          )}
        </div>
      </section>
    </MailDetailsSheet>
  )
}
