import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  PackageIcon,
  PencilIcon,
  Trash2Icon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { redirect } from "next/navigation"

import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextField } from "@/components/field"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  archiveArticle,
  deleteArticleCategory,
  updateArticleCategory,
} from "@/components/sales/article-actions"
import { ArticleCreateGroup } from "@/components/sales/article-create-group"
import { ArticleDialog } from "@/components/sales/article-dialog"
import { InventoryMovementDialog } from "@/components/sales/inventory-dialogs"
import { Badge } from "@/components/ui/badge"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type Article,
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

export default async function Page({ searchParams }: PageProps<"/articles">) {
  const params = await searchParams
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
  ] = await Promise.all([
    api<Me>("/v1/me"),
    api<ArticlePage>(`/v1/articles?${query}`),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(
      api<{ items: ArticleCategory[] }>("/v1/article-categories")
    ),
    optionalFeature(api<{ items: Warehouse[] }>("/v1/warehouses")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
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
  const validTabs = ["articles", "categories"] as const
  const tab = validTabs.find((name) => name === params.tab) ?? "articles"

  return (
    <>
      <PageHeader
        icon={PackageIcon}
        title="Artikel"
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

      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="articles">Artikel ({page.total})</TabsTrigger>
          <TabsTrigger value="categories">
            Kategorien ({categories.length})
          </TabsTrigger>
        </TabsList>

        <TabsContent value="articles" className="flex flex-col gap-4 pt-4">
          <ListView>
            <ListToolbar
              list="articles"
              extraFilters={
                categories.length > 0
                  ? [
                      {
                        name: "category",
                        label: "Kategorie",
                        options: categories.map((cat): [string, string] => [
                          cat.id,
                          `${cat.name} (${cat.articleCount})`,
                        ]),
                      },
                    ]
                  : []
              }
            />
            <DataTable
              columns={[
                "Nummer",
                "Artikel",
                "Kategorie",
                "Einheit & Varianten",
                "Bestand",
                "Preis netto",
                "USt.",
                "Status",
                ...(canEdit || canManageInventory ? ["Aktionen"] : []),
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
                <div key="units" className="flex flex-col gap-1">
                  <span>{article.unit || "–"}</span>
                  {article.unitVariants && article.unitVariants.length > 0 && (
                    <div className="flex flex-wrap gap-1">
                      {article.unitVariants.map((v, i) => (
                        <Badge
                          key={`${v.unit}-${i}`}
                          variant="secondary"
                          className="text-[11px] font-normal tabular-nums"
                        >
                          {v.label ? `${v.label}: ` : ""}
                          {v.unit} ({formatQuantity(v.multiplierMilli)}×) ·{" "}
                          {formatCents(v.priceCents ?? 0)}
                        </Badge>
                      ))}
                    </div>
                  )}
                </div>,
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
                <span key="price" className="whitespace-nowrap tabular-nums">
                  {formatCents(article.priceCents)}
                </span>,
                `${article.taxRate / 100} %`,
                <Badge
                  key="status"
                  variant={article.archivedAt ? "secondary" : "success"}
                >
                  {article.archivedAt ? "Archiviert" : "Aktiv"}
                </Badge>,
                ...(canEdit || canManageInventory
                  ? [
                      <ArticleActions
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
        </TabsContent>

        <TabsContent value="categories" className="flex flex-col gap-4 pt-4">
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
                  className="font-medium text-kumo-link hover:underline"
                >
                  {cat.name}
                </Link>,
                <span key="desc" className="text-muted-foreground">
                  {cat.description || "–"}
                </span>,
                <Badge key="count" variant="secondary" className="tabular-nums">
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
                          action={deleteArticleCategory.bind(null, cat.id)}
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
        </TabsContent>
      </UrlTabs>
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

function ArticleActions({
  article,
  allArticles,
  categories,
  warehouses,
  canEdit,
  canBookStock,
}: {
  article: Article
  allArticles: Article[]
  categories: ArticleCategory[]
  warehouses: Warehouse[]
  canEdit: boolean
  canBookStock: boolean
}) {
  const archived = !!article.archivedAt
  return (
    <div className="flex items-center justify-end gap-1">
      {!archived && canBookStock && warehouses.length > 0 && (
        <>
          <InventoryMovementDialog
            articles={allArticles}
            warehouses={warehouses}
            initialKind="in"
            initialArticleId={article.id}
            triggerLabel="Wareneingang buchen"
            compactIcon
          />
          <InventoryMovementDialog
            articles={allArticles}
            warehouses={warehouses}
            initialKind="out"
            initialArticleId={article.id}
            triggerLabel="Warenausgang buchen"
            compactIcon
          />
        </>
      )}
      {canEdit && !archived && (
        <ArticleDialog article={article} categories={categories} />
      )}
      {canEdit && (
        <ActionForm
          action={archiveArticle.bind(
            null,
            article.id,
            article.version,
            !archived
          )}
          submit={archived ? "Wiederherstellen" : "Archivieren"}
          icon={archived ? <ArchiveRestoreIcon /> : <ArchiveIcon />}
          confirm={
            archived
              ? undefined
              : "Dieser Artikel wird aus der Angebotsauswahl entfernt."
          }
        />
      )}
    </div>
  )
}
