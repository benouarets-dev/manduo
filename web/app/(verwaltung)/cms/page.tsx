import {
  DatabaseIcon,
  FileSpreadsheetIcon,
  FolderKanbanIcon,
  LayersIcon,
  MenuIcon,
  NewspaperIcon,
  RssIcon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import {
  deleteCMSCollection,
  deleteCMSEntry,
  saveCMSEntry,
  saveCMSMenu,
} from "@/components/cms/actions"
import { CollectionDialog } from "@/components/cms/collection-dialog"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import {
  SelectField,
  TextAreaField,
  DateField,
  TextField,
} from "@/components/field"
import { GuideSidebar } from "@/components/guide-sidebar"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type CMSCollection,
  type CMSEntry,
  type CMSMenu,
  type Me,
  type WebForm,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { canWriteSales } from "@/lib/roles"

export const metadata: Metadata = { title: "Inhalte" }

const statusMeta: Record<
  CMSEntry["status"],
  { label: string; variant: "success" | "secondary" | "warning" | "outline" }
> = {
  published: { label: "Veröffentlicht", variant: "success" },
  draft: { label: "Entwurf", variant: "outline" },
  scheduled: { label: "Geplant", variant: "warning" },
  archived: { label: "Archiviert", variant: "secondary" },
}

export default async function Page({ searchParams }: PageProps<"/cms">) {
  const query = await searchParams
  const [me, collections, entries, menus, forms] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: CMSCollection[] }>("/v1/cms/collections"),
    api<{ items: CMSEntry[] }>("/v1/cms/entries"),
    api<{ items: CMSMenu[] }>("/v1/cms/menus"),
    api<{ items: WebForm[] }>("/v1/forms"),
  ])
  const writable = canWriteSales(me)
  const tabs = ["data", "blog", "forms", "models", "menus"]
  const tab = tabs.find((t) => t === query.tab) ?? "data"

  const blogCollection = collections.items.find((c) => c.slug === "blog")
  const blogEntries = entries.items.filter((e) => e.collectionSlug === "blog")

  const renderEntryRows = (items: CMSEntry[]) =>
    items.map((entry) => {
      const meta = statusMeta[entry.status]
      const fieldCount = Object.keys(entry.fields ?? {}).length
      return [
        <div key="t" className="flex flex-col">
          <Link
            href={`/cms/${entry.id}`}
            className="font-medium underline-offset-4 hover:underline"
          >
            {entry.title}
          </Link>
          <span className="font-mono text-xs text-muted-foreground">
            /{entry.collectionSlug}/{entry.slug}
          </span>
        </div>,
        <Badge key="c" variant="outline">
          {entry.collectionName}
        </Badge>,
        <div key="g" className="flex flex-wrap gap-1">
          {entry.category && (
            <Badge variant="secondary">{entry.category}</Badge>
          )}
          {fieldCount > 0 && (
            <Badge variant="outline">{fieldCount} Felder</Badge>
          )}
          {entry.tags.slice(0, 2).map((tag) => (
            <Badge key={tag} variant="outline">
              #{tag}
            </Badge>
          ))}
        </div>,
        <Badge key="s" variant={meta.variant}>
          {meta.label}
        </Badge>,
        `v${entry.revision}`,
        formatDateTime(entry.updatedAt),
        <div key="a" className="flex items-center justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            nativeButton={false}
            render={<Link href={`/cms/${entry.id}`} />}
          >
            Editor öffnen
          </Button>
          {writable && (
            <ActionForm
              action={deleteCMSEntry.bind(null, entry.id)}
              submit="Löschen"
              variant="destructive"
              size="sm"
              confirm="Der Eintrag und alle Revisionen werden dauerhaft entfernt."
            />
          )}
        </div>,
      ]
    })

  return (
    <>
      <PageHeader
        icon={LayersIcon}
        title="Inhalte"
        info="Modulare Website-Daten mit eigenen Inhaltsmodellen & Feldern, Blog, Formularen, Revisionen und ETag-gecachter Headless-API."
      >
        {writable && collections.items.length > 0 && (
          <CreateDialog
            trigger="Eintrag anlegen"
            title="Neuer Inhaltseintrag"
            action={saveCMSEntry.bind(null, null)}
            submit="Erstellen"
          >
            <div className="grid gap-4 md:grid-cols-2">
              <SelectField
                name="collectionId"
                label="Inhaltsmodell (Collection)"
                defaultValue={collections.items[0]?.id}
              >
                {collections.items.map((col) => (
                  <option key={col.id} value={col.id}>
                    {col.name} ({col.slug})
                  </option>
                ))}
              </SelectField>
              <SelectField name="status" label="Status" defaultValue="draft">
                <option value="draft">Entwurf</option>
                <option value="published">Sofort veröffentlichen</option>
                <option value="scheduled">Geplant</option>
              </SelectField>
              <TextField
                name="title"
                label="Titel"
                placeholder="z. B. E-Rechnungspflicht 2027"
                maxLength={200}
                required
              />
              <TextField
                name="slug"
                label="URL-Slug"
                placeholder="z. B. e-rechnungspflicht-2027"
                maxLength={120}
                required
              />
              <TextField
                name="category"
                label="Kategorie (optional)"
                placeholder="z. B. Steuern"
              />
              <TextField
                name="tags"
                label="Tags (kommagetrennt)"
                placeholder="e-rechnung, gobd"
              />
              <TextField
                name="authorName"
                label="Autor"
                defaultValue={me.user}
              />
              <DateField
                name="publishedAt"
                label="Veröffentlichungsdatum (optional)"
              />
            </div>
            <TextField
              name="excerpt"
              label="Kurzbeschreibung / Teaser"
              placeholder="Wird in Übersichten und RSS angezeigt"
            />
            <TextAreaField
              name="body"
              label="Inhalt (Markdown) – eigene Felder lassen sich direkt danach im Detail-Editor pflegen"
              placeholder="# Überschrift&#10;&#10;Inhalt …"
              maxLength={50000}
            />
          </CreateDialog>
        )}
        <GuideSidebar
          title="Inhalte und Menüs einbinden"
          description="Das SDK lädt Inhalte, eigene Felder und Menüs mit ETag und SWR-Cache."
          code={`import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "${me.tenantSlug}",
})

const blog = await manduo.getCMSCollection("blog", { tag: "gobd" })
const post = await manduo.getCMSEntry("blog", "e-rechnung-2027")
// Eigene modulare Felder sind direkt unter post.fields verfügbar!
const nav  = await manduo.getCMSMenu("main")`}
        />
      </PageHeader>

      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="data">
            <DatabaseIcon aria-hidden className="size-4" />
            Daten ({entries.items.length})
          </TabsTrigger>
          <TabsTrigger value="blog">
            <NewspaperIcon aria-hidden className="size-4" />
            Blog ({blogEntries.length})
          </TabsTrigger>
          <TabsTrigger value="forms">
            <FileSpreadsheetIcon aria-hidden className="size-4" />
            Formulare ({forms.items.length})
          </TabsTrigger>
          <TabsTrigger value="models">
            <FolderKanbanIcon aria-hidden className="size-4" />
            Inhaltsmodelle &amp; Felder ({collections.items.length})
          </TabsTrigger>
          <TabsTrigger value="menus">
            <MenuIcon aria-hidden className="size-4" />
            Menüs
          </TabsTrigger>
        </TabsList>

        <TabsContent value="data" className="w-full pt-4">
          <SettingsSection
            title="Alle modularen Inhalte"
            description="Klicke auf einen Eintrag, um typisierte Felder, beliebige Zusatzwerte, Markdown-Live-Vorschau und die Revisionshistorie zu bearbeiten."
          >
            <DataTable
              columns={[
                "Titel",
                "Modell",
                "Kategorie / Felder",
                "Status",
                "Revision",
                "Aktualisiert",
                "",
              ]}
              empty="Noch keine Inhalte erstellt."
              rows={renderEntryRows(entries.items)}
            />
          </SettingsSection>
        </TabsContent>

        <TabsContent value="blog" className="w-full pt-4">
          <SettingsSection
            title="Blog"
            description="Redaktionelle Artikel mit RSS-2.0-Feed, SEO-Metadaten, Kategorien und Tags."
            action={
              writable && blogCollection ? (
                <CreateDialog
                  compact
                  trigger="Blogpost anlegen"
                  title="Neuer Blogbeitrag"
                  action={saveCMSEntry.bind(null, null)}
                  submit="Speichern"
                >
                  <input
                    type="hidden"
                    name="collectionId"
                    value={blogCollection.id}
                  />
                  <div className="grid gap-4 md:grid-cols-2">
                    <TextField name="title" label="Titel" required />
                    <TextField name="slug" label="URL-Slug" required />
                    <SelectField
                      name="status"
                      label="Status"
                      defaultValue="draft"
                    >
                      <option value="draft">Entwurf</option>
                      <option value="published">Sofort veröffentlichen</option>
                      <option value="scheduled">Geplant</option>
                    </SelectField>
                    <TextField name="category" label="Kategorie" />
                  </div>
                  <TextField name="excerpt" label="Teaser" />
                  <TextAreaField name="body" label="Artikel (Markdown)" />
                </CreateDialog>
              ) : undefined
            }
          >
            <DataTable
              columns={[
                "Titel",
                "Modell",
                "Kategorie / Felder",
                "Status",
                "Revision",
                "Aktualisiert",
                "",
              ]}
              empty="Noch keine Blogbeiträge vorhanden."
              rows={renderEntryRows(blogEntries)}
            />
          </SettingsSection>
        </TabsContent>

        <TabsContent value="forms" className="w-full pt-4">
          <SettingsSection
            title="Dynamische Website-Formulare"
            description="Öffne ein Formular für den visuellen Drag-&-Drop-Builder mit Live-Vorschau oder wechsle in den vollständigen Formularbereich."
            action={
              <Button
                variant="outline"
                size="sm"
                nativeButton={false}
                render={<Link href="/forms" />}
              >
                Formular-Studio öffnen
              </Button>
            }
          >
            <DataTable
              columns={["Formular", "Slug", "Felder", "Einsendungen", ""]}
              empty="Noch keine Website-Formulare angelegt."
              rows={forms.items.map((f) => [
                <Link
                  key="t"
                  href={`/forms/${f.id}`}
                  className="font-medium underline-offset-4 hover:underline"
                >
                  {f.title}
                </Link>,
                <code key="s" className="font-mono text-xs">
                  {f.slug}
                </code>,
                `${f.fields.length} Felder`,
                f.submissionCount,
                <Button
                  key="o"
                  variant="outline"
                  size="sm"
                  nativeButton={false}
                  render={<Link href={`/forms/${f.id}`} />}
                >
                  Visual Builder
                </Button>,
              ])}
            />
          </SettingsSection>
        </TabsContent>

        <TabsContent value="models" className="w-full pt-4">
          <SettingsSection
            title="Inhaltsmodelle &amp; eigene Felder"
            description="Jedes Inhaltsmodell definiert eigene typisierte Felder (Text, Zahl, Auswahl, Datum, Bild, URL, Ja/Nein) – vollständig modular wie EmDash."
            action={writable ? <CollectionDialog /> : undefined}
          >
            <DataTable
              columns={[
                "Modell",
                "Eigene Felder",
                "API-Endpunkt",
                "Einträge",
                "RSS",
                "",
              ]}
              empty="Keine Inhaltsmodelle vorhanden."
              rows={collections.items.map((col) => [
                <div key="n" className="flex flex-col">
                  <span className="font-medium">{col.name}</span>
                  {col.description && (
                    <span className="text-xs text-muted-foreground">
                      {col.description}
                    </span>
                  )}
                </div>,
                <div key="f" className="flex flex-wrap gap-1">
                  {col.fields.length === 0 ? (
                    <span className="text-xs text-muted-foreground">
                      Standardfelder
                    </span>
                  ) : (
                    col.fields.slice(0, 4).map((f) => (
                      <Badge
                        key={f.key}
                        variant="outline"
                        className="font-mono text-[11px]"
                      >
                        {f.key}:{f.type}
                      </Badge>
                    ))
                  )}
                  {col.fields.length > 4 && (
                    <Badge variant="secondary">+{col.fields.length - 4}</Badge>
                  )}
                </div>,
                <code key="s" className="font-mono text-xs">
                  /v1/public/cms/{me.tenantSlug}/{col.slug}
                </code>,
                col.entryCount,
                col.hasRss ? (
                  <Badge key="r" variant="secondary">
                    <RssIcon aria-hidden className="size-3.5" />
                    RSS
                  </Badge>
                ) : (
                  "–"
                ),
                writable ? (
                  <div key="a" className="flex items-center justify-end gap-2">
                    <CollectionDialog collection={col} />
                    {!["blog", "pages", "portfolio"].includes(col.slug) && (
                      <ActionForm
                        action={deleteCMSCollection.bind(null, col.id)}
                        submit="Löschen"
                        variant="destructive"
                        size="sm"
                        confirm="Das Inhaltsmodell und alle enthaltenen Einträge werden gelöscht."
                      />
                    )}
                  </div>
                ) : null,
              ])}
            />
          </SettingsSection>
        </TabsContent>

        <TabsContent value="menus" className="w-full pt-4">
          <div className="flex flex-col gap-6">
            <SettingsSection
              title="Website-Menüs"
              description="Navigationsmenüs (z. B. main, footer) als JSON über die gecachte Delivery-API."
              action={
                writable ? (
                  <CreateDialog
                    compact
                    trigger="Menü speichern"
                    title="Navigationsmenü anlegen / bearbeiten"
                    action={saveCMSMenu}
                    submit="Speichern"
                  >
                    <TextField
                      name="slug"
                      label="Menü-Slug"
                      defaultValue="main"
                      required
                    />
                    <TextField
                      name="name"
                      label="Bezeichnung"
                      defaultValue="Hauptnavigation"
                      required
                    />
                    <TextAreaField
                      name="itemsText"
                      label="Einträge (eine Zeile pro Link: Label | /pfad)"
                      defaultValue={
                        "Leistungen | /leistungen\nBlog | /blog\nKontakt | /kontakt"
                      }
                    />
                  </CreateDialog>
                ) : undefined
              }
            >
              <DataTable
                columns={["Menü", "Slug", "Links", "Version", "Aktualisiert"]}
                empty="Noch keine Website-Menüs gepflegt."
                rows={menus.items.map((m) => [
                  <span key="n" className="font-medium">
                    {m.name}
                  </span>,
                  <code key="s" className="font-mono text-xs">
                    {m.slug}
                  </code>,
                  `${m.items.length} Links`,
                  `v${m.version}`,
                  formatDateTime(m.updatedAt),
                ])}
              />
            </SettingsSection>
          </div>
        </TabsContent>
      </UrlTabs>
    </>
  )
}
