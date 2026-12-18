import { BulkBar, BulkSelection } from "@/components/bulk-selection"
import {
  ListIcon,
  PackageIcon,
  PencilIcon,
  TagsIcon,
  Trash2Icon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { redirect } from "next/navigation"

import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
import { TextField } from "@/components/field"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  deleteArticleCategory,
  updateArticleCategory,
} from "@/components/sales/article-actions"
import { ArticleCreateGroup } from "@/components/sales/article-create-group"
import { ArticleRowMenu } from "@/components/sales/article-row-menu"
import { Badge } from "@/components/ui/badge"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  api,
  type ArticleCategory,
  type ArticlePage,
  type Me,
  type NumberRange,
  type Warehouse,
} from "@/lib/api"
import { formatCents, formatQuantity } from "@/lib/money"
import { pageQuery } from "@/lib/paging"
import { canWriteSales, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Artikel" }

const articleViews: ViewDef[] = [
  {
    id: "default-category",
    name: "Nach Kategorie",
    layout: "board",
    config: { groupBy: "category" },
  },
  {
    id: "default-price",
    name: "Nach Preis",
    layout: "table",
    config: { sorts: [{ field: "price", dir: "desc" }] },
  },
]

export default async function Page({ searchParams }: PageProps<"/articles">) {
  const params = await searchParams
  // Kategorien waren früher ein Reiter in der Liste; jetzt eine eigene Ansicht.
  if (params.tab === "categories") redirect("/articles?v=categories")
  if (params.tab === "inventory" || params.tab === "movements") {
    const q = new URLSearchParams()
    if (typeof params.warehouse === "string" && params.warehouse) {
      q.set("warehouse", params.warehouse)
    }
    if (typeof params.kind === "string" && params.kind) {
      q.set("kind", params.kind)
    }
    const qs = q.toString()
    redirect(qs ? `/inventory?${qs}` : "/inventory")
  }

  const selectedCategory =
    typeof params.category === "string" && params.category !== ""
      ? params.category
      : ""

  const baseQuery = pageQuery(params, "articles")
  const query = selectedCategory
    ? `${baseQuery}&category=${encodeURIComponent(selectedCategory)}`
    : baseQuery

  const [
    me,
    page,
    allArticlesRes,
    categoriesRes,
    warehousesRes,
    numberRangesRes,
    db,
  ] = await Promise.all([
    api<Me>("/v1/me"),
    api<ArticlePage>(`/v1/articles?${query}`),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(
      api<{ items: ArticleCategory[] }>("/v1/article-categories")
    ),
    optionalFeature(api<{ items: Warehouse[] }>("/v1/warehouses")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
    loadDatabase("articles"),
  ])

  const categories = categoriesRes?.items ?? []
  const warehouses = warehousesRes?.items ?? []
  const allArticles = allArticlesRes?.items ?? page.items
  const suggestedArticleNumber = numberRangesRes?.items.find(
    (r) => r.kind === "article"
  )?.preview

  const categorySearch =
    typeof params.kat_q === "string" ? params.kat_q.trim().toLowerCase() : ""
  const filteredCategories = categorySearch
    ? categories.filter(
        (cat) =>
          cat.name.toLowerCase().includes(categorySearch) ||
          (cat.description ?? "").toLowerCase().includes(categorySearch)
      )
    : categories

  const canEdit = !me.managed && canWriteSales(me)
  const canManageInventory = canWriteSales(me)

  return (
    <>
      <PageHeader
        icon={PackageIcon}
        title="Artikel"
        description="Leistungen und Produkte mit Preisen, Einheiten und Kategorien."
        info={
          me.managed ? "Artikel werden mit sevDesk abgeglichen." : undefined
        }
      >
        <ArticleCreateGroup
          categories={categories}
          canCreateArticle={canEdit}
          canCreateCategory={canManageInventory}
          suggestedNumber={suggestedArticleNumber}
        />
      </PageHeader>

      <ObjectDatabase
        object="articles"
        bulk={canEdit ? { noun: ["Artikel", "Artikel"] } : undefined}
        records={db.records}
        total={db.total}
        properties={db.properties}
        defaults={articleViews}
        views={db.views}
        lead={{
          id: "list",
          name: "Liste",
          icon: <ListIcon />,
          content: (
            <div className="flex flex-col gap-4">
              <BulkSelection>
                <ListView>
                  <ListToolbar
                    list="articles"
                    extraFilters={
                      categories.length > 0
                        ? [
                            {
                              name: "category",
                              label: "Kategorie",
                              options: categories.map(
                                (cat): [string, string] => [
                                  cat.id,
                                  `${cat.name} (${cat.articleCount})`,
                                ]
                              ),
                            },
                          ]
                        : []
                    }
                  />
                  {canEdit && (
                    <BulkBar
                      entity="articles"
                      noun={["Artikel", "Artikel"]}
                      archived={params.archived === "true"}
                    />
                  )}
                  <DataTable
                    selectable={canEdit}
                    rowKeys={page.items.map((article) => article.id)}
                    columns={[
                      "Nummer",
                      "Artikel",
                      "Kategorie",
                      "Einheit & Varianten",
                      "Bestand",
                      "Preis netto",
                      "Status",
                      ...(canEdit || canManageInventory ? [""] : []),
                    ]}
                    empty="Keine Artikel gefunden."
                    rows={page.items.map((article) => [
                      <span
                        key="number"
                        className="font-mono text-xs text-muted-foreground"
                      >
                        {article.number}
                      </span>,
                      <span key="name" className="font-medium">
                        {article.name}
                      </span>,
                      article.categoryName ? (
                        <Badge key="cat" variant="outline">
                          {article.categoryName}
                        </Badge>
                      ) : (
                        <span key="cat" className="text-muted-foreground">
                          –
                        </span>
                      ),
                      <span key="units" className="flex items-center gap-1.5">
                        {article.unit || "–"}
                        {article.unitVariants &&
                          article.unitVariants.length > 0 && (
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <Badge
                                    variant="secondary"
                                    className="cursor-default text-xs font-normal tabular-nums"
                                  />
                                }
                              >
                                {`+${article.unitVariants.length} ${
                                  article.unitVariants.length === 1
                                    ? "Variante"
                                    : "Varianten"
                                }`}
                              </TooltipTrigger>
                              <TooltipContent className="flex flex-col gap-0.5 tabular-nums">
                                {article.unitVariants.map((v, i) => (
                                  <span key={`${v.unit}-${i}`}>
                                    {v.label ? `${v.label}: ` : ""}
                                    {v.unit} (
                                    {formatQuantity(v.multiplierMilli)}
                                    ×) · {formatCents(v.priceCents ?? 0)}
                                  </span>
                                ))}
                              </TooltipContent>
                            </Tooltip>
                          )}
                      </span>,
                      <span
                        key="stock"
                        className="font-mono text-xs whitespace-nowrap tabular-nums"
                      >
                        {article.totalStockMilli > 0 ? (
                          <Badge variant="outline" className="font-mono">
                            {formatQuantity(article.totalStockMilli)}{" "}
                            {article.unit || "Stk"}
                          </Badge>
                        ) : (
                          <span className="text-muted-foreground">0</span>
                        )}
                      </span>,
                      <span
                        key="price"
                        className="whitespace-nowrap tabular-nums"
                      >
                        {formatCents(article.priceCents)}
                      </span>,
                      <Badge
                        key="status"
                        variant={article.archivedAt ? "secondary" : "success"}
                      >
                        {article.archivedAt ? "Archiviert" : "Aktiv"}
                      </Badge>,
                      ...(canEdit || canManageInventory
                        ? [
                            <ArticleRowMenu
                              key={article.id}
                              article={article}
                              allArticles={allArticles}
                              categories={categories}
                              warehouses={warehouses}
                              canEdit={canEdit}
                              canBookStock={canManageInventory}
                            />,
                          ]
                        : []),
                    ])}
                  />
                  <Pager total={page.total} />
                </ListView>
              </BulkSelection>
            </div>
          ),
        }}
        extra={[
          {
            id: "categories",
            name: `Kategorien (${categories.length})`,
            icon: <TagsIcon />,
            content: (
              <div className="flex flex-col gap-4">
                <ListView>
                  <ListToolbar list="articleCategories" param="categories" />
                  <DataTable
                    columns={[
                      "Kategorie",
                      "Beschreibung",
                      "Artikel",
                      ...(canManageInventory ? ["Aktionen"] : []),
                    ]}
                    empty={
                      categorySearch
                        ? "Keine passende Kategorie gefunden."
                        : "Noch keine Artikel-Kategorien angelegt."
                    }
                    rows={filteredCategories.map((cat) => [
                      <Link
                        key="name"
                        href={`/articles?category=${encodeURIComponent(cat.id)}`}
                        className="font-medium text-link hover:underline"
                      >
                        {cat.name}
                      </Link>,
                      <span key="desc" className="text-muted-foreground">
                        {cat.description || "–"}
                      </span>,
                      <Badge
                        key="count"
                        variant="secondary"
                        className="tabular-nums"
                      >
                        {cat.articleCount}
                      </Badge>,
                      ...(canManageInventory
                        ? [
                            <div
                              key="actions"
                              className="flex items-center justify-end gap-1"
                            >
                              <CategoryDialog category={cat} />
                              <ActionForm
                                action={deleteArticleCategory.bind(
                                  null,
                                  cat.id
                                )}
                                submit="Kategorie löschen"
                                icon={<Trash2Icon />}
                                confirm={`Kategorie „${cat.name}“ löschen? Zugeordnete Artikel bleiben ohne Kategorie erhalten.`}
                              />
                            </div>,
                          ]
                        : []),
                    ])}
                  />
                </ListView>
              </div>
            ),
          },
        ]}
      />
    </>
  )
}

function CategoryDialog({ category }: { category: ArticleCategory }) {
  return (
    <CreateDialog
      trigger="Kategorie bearbeiten"
      title={category.name}
      description="Kategorien helfen beim Gruppieren und Filtern von Artikeln in Angeboten und Rechnungen."
      action={updateArticleCategory.bind(null, category.id)}
      submit="Speichern"
      icon={<PencilIcon />}
    >
      <TextField
        name="name"
        label="Name"
        placeholder="z. B. Beratung, Entwicklung, Material"
        defaultValue={category.name}
        maxLength={100}
        required
      />
      <TextField
        name="description"
        label="Beschreibung (optional)"
        placeholder="Kurze Einordnung für das Team"
        defaultValue={category.description}
        maxLength={500}
      />
    </CreateDialog>
  )
}
