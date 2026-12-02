import Link from "next/link"
import { FileSpreadsheetIcon } from "lucide-react"
import type { Metadata } from "next"

import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import { deleteWebForm } from "@/components/forms/actions"
import { FormBuilderDialog } from "@/components/forms/form-builder-dialog"
import { GuideSidebar } from "@/components/guide-sidebar"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { api, type Me, type WebForm } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { canWriteSales } from "@/lib/roles"

export const metadata: Metadata = { title: "Formulare" }

export default async function Page() {
  const [me, forms] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: WebForm[] }>("/v1/forms"),
  ])
  const writable = canWriteSales(me)
  const sampleSlug = forms.items[0]?.slug ?? "kontakt"

  return (
    <>
      <PageHeader
        icon={FileSpreadsheetIcon}
        title="Formulare"
        info="Formularfelder zentral in Manduo pflegen, gecacht über @manduo/sdk auf deiner Website rendern und Einsendungen automatisch als Anfrage erhalten."
      >
        {writable && <FormBuilderDialog tenantSlug={me.tenantSlug} />}
        <GuideSidebar
          title="Formulare einbinden"
          description="Kopiere den Code in deine Website, um das Formular über @manduo/sdk mit ETag und SWR-Cache zu laden."
          code={`import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "${me.tenantSlug}",
  cacheTtlMs: 60_000, // 60s In-Memory + localStorage SWR-Cache mit HTTP 304 ETag
})

await manduo.renderForm("#kontakt-formular", "${sampleSlug}")`}
        />
      </PageHeader>

      <SettingsSection
        title="Formulare"
        description="Jede Änderung erhöht automatisch die Schema-Version und invalidiert den HTTP-ETag für den SDK-Cache."
      >
        <DataTable
          columns={[
            "Formular",
            "Slug / Version",
            "Felder",
            "Einsendungen",
            "Anfrage-Sync",
            "Aktualisiert",
            "",
          ]}
          empty="Noch keine Formulare angelegt."
          rows={forms.items.map((form) => [
            <Link
              key="t"
              href={`/forms/${form.id}`}
              className="font-medium underline-offset-4 hover:underline"
            >
              {form.title}
            </Link>,
            <span key="s" className="font-mono text-xs text-muted-foreground">
              {form.slug} · v{form.schemaVersion}
            </span>,
            `${form.fields.length} Felder`,
            <Link
              key="c"
              href={`/forms/${form.id}`}
              className="font-medium tabular-nums underline-offset-4 hover:underline"
            >
              {form.submissionCount}
            </Link>,
            <Badge key="r" variant={form.createRequest ? "success" : "outline"}>
              {form.createRequest ? "Auto-Anfrage" : "Nur Speichern"}
            </Badge>,
            formatDateTime(form.updatedAt),
            <div key="a" className="flex items-center justify-end gap-2">
              <Button
                variant="outline"
                size="sm"
                nativeButton={false}
                render={<Link href={`/forms/${form.id}`} />}
              >
                Visual Builder
              </Button>
              {writable && (
                <>
                  <FormBuilderDialog form={form} tenantSlug={me.tenantSlug} />
                  <ActionForm
                    action={deleteWebForm.bind(null, form.id)}
                    submit="Löschen"
                    variant="destructive"
                    size="sm"
                    confirm="Das Formular und seine gespeicherten Einsendungen werden gelöscht."
                  />
                </>
              )}
            </div>,
          ])}
        />
      </SettingsSection>
    </>
  )
}
