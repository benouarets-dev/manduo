import {
  ArrowLeftIcon,
  FileSpreadsheetIcon,
  InboxIcon,
  LayoutTemplateIcon,
} from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { DataTable } from "@/components/data-table"
import { VisualFormBuilder } from "@/components/forms/visual-form-builder"
import { GuideSidebar } from "@/components/guide-sidebar"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import { api, type Me, type WebForm, type WebFormSubmission } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { canWriteSales } from "@/lib/roles"

export const metadata: Metadata = { title: "Visual Form Builder" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/forms/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const [me, forms, submissions] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: WebForm[] }>("/v1/forms"),
    api<{ items: WebFormSubmission[] }>(
      `/v1/forms/${encodeURIComponent(id)}/submissions`
    ),
  ])
  const form = forms.items.find((f) => f.id === id)
  if (!form) notFound()

  const writable = canWriteSales(me)
  const tabs = ["builder", "submissions"]
  const tab = tabs.find((t) => t === query.tab) ?? "builder"

  return (
    <>
      <PageHeader
        icon={FileSpreadsheetIcon}
        title={form.title}
        description={`Slug: ${form.slug} · Schema v${form.schemaVersion} · ${form.fields.length} Felder · ${submissions.items.length} Einsendungen`}
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/forms" />}
        >
          <ArrowLeftIcon aria-hidden className="size-4" />
          Alle Formulare
        </Button>
        <GuideSidebar
          title="Formular einbinden"
          description="Das SDK lädt das Schema mit ETag und SWR-Cache und rendert die Felder aus dem Visual Builder."
          defaultOpen={query.tab === "sdk"}
          code={`import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "${me.tenantSlug}",
})

await manduo.renderForm("#manduo-form", "${form.slug}", {
  onSuccess(res) {
    console.log("Anfrage erstellt:", res.requestId)
  },
})`}
        />
      </PageHeader>

      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="builder">
            <LayoutTemplateIcon aria-hidden className="size-4" />
            Visual Builder &amp; Vorschau
          </TabsTrigger>
          <TabsTrigger value="submissions">
            <InboxIcon aria-hidden className="size-4" />
            Einsendungen ({submissions.items.length})
          </TabsTrigger>
        </TabsList>

        <TabsContent value="builder" className="w-full pt-4">
          <VisualFormBuilder
            form={form}
            tenantSlug={me.tenantSlug}
            writable={writable}
          />
        </TabsContent>

        <TabsContent value="submissions" className="w-full pt-4">
          <SettingsSection
            title="Eingegangene Einsendungen"
            description="Bei aktivem Anfrage-Sync werden Einsendungen dem passenden Kontakt zugeordnet. Neue Kontakte werden als Interessenten angelegt. Honeypot-Treffer werden als Spam isoliert."
          >
            <DataTable
              columns={[
                "Zeitpunkt",
                "Status",
                "Kunde",
                "Eingaben",
                "DSGVO-Einwilligung",
                "Quelle",
              ]}
              empty="Noch keine Einsendungen eingegangen."
              rows={submissions.items.map((sub) => [
                formatDateTime(sub.createdAt),
                <Badge
                  key="s"
                  variant={
                    sub.status === "spam"
                      ? "destructive"
                      : sub.status === "new"
                        ? "success"
                        : "outline"
                  }
                >
                  {sub.status === "spam"
                    ? "Spam"
                    : sub.status === "new"
                      ? "Neu"
                      : sub.status}
                </Badge>,
                sub.customerId ? (
                  <Link
                    key="c"
                    href={`/customers/${sub.customerId}`}
                    className="font-medium underline-offset-4 hover:underline"
                  >
                    {sub.customerName || "Kunde öffnen"}
                  </Link>
                ) : (
                  "–"
                ),
                <div key="d" className="max-w-md space-y-0.5 text-xs">
                  {Object.entries(sub.data).map(([k, v]) => (
                    <div key={k}>
                      <span className="font-medium text-foreground">{k}:</span>{" "}
                      <span className="text-muted-foreground">{String(v)}</span>
                    </div>
                  ))}
                </div>,
                sub.consentGiven ? (
                  <Badge key="g" variant="secondary">
                    Erteilt
                  </Badge>
                ) : (
                  "–"
                ),
                <span key="u" className="text-xs text-muted-foreground">
                  {sub.sourceUrl || "–"}
                </span>,
              ])}
            />
          </SettingsSection>
        </TabsContent>
      </UrlTabs>
    </>
  )
}
