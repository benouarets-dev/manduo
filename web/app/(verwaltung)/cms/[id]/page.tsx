import { ArrowLeftIcon, HistoryIcon, NewspaperIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import { restoreCMSEntryRevision } from "@/components/cms/actions"
import { CMSEntryEditor } from "@/components/cms/entry-editor"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  api,
  load,
  type CMSCollection,
  type CMSEntry,
  type CMSEntryRevision,
  type Me,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { canWriteSales } from "@/lib/roles"

export const metadata: Metadata = { title: "Inhalt bearbeiten" }

export default async function Page({ params }: PageProps<"/cms/[id]">) {
  const { id } = await params
  const [me, entry, collections, revisions] = await Promise.all([
    api<Me>("/v1/me"),
    load(api<CMSEntry>(`/v1/cms/entries/${encodeURIComponent(id)}`)),
    api<{ items: CMSCollection[] }>("/v1/cms/collections"),
    api<{ items: CMSEntryRevision[] }>(
      `/v1/cms/entries/${encodeURIComponent(id)}/revisions`
    ),
  ])
  const writable = canWriteSales(me)
  const collection =
    collections.items.find((c) => c.id === entry.collectionId) ?? null

  return (
    <>
      <PageHeader
        icon={NewspaperIcon}
        title={entry.title}
        description={`Collection: ${entry.collectionName} · /${entry.collectionSlug}/${entry.slug} · Aktuelle Revision v${entry.revision}`}
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/cms" />}
        >
          <ArrowLeftIcon aria-hidden className="size-4" />
          Zurück zu Inhalten
        </Button>
      </PageHeader>

      <div className="grid gap-6 xl:grid-cols-[1fr_340px]">
        <div className="rounded-xl border bg-card p-6">
          <CMSEntryEditor
            entry={entry}
            collection={collection}
            writable={writable}
          />
        </div>

        <aside className="flex flex-col gap-3 rounded-xl border bg-card p-5">
          <div className="flex items-center gap-2 text-sm font-semibold">
            <HistoryIcon aria-hidden className="size-4" />
            Revisionshistorie ({revisions.items.length})
          </div>
          <p className="text-xs text-muted-foreground">
            Jede Speicherung legt eine unveränderliche Fassung an. Du kannst
            jederzeit eine ältere Revision als neue Version wiederherstellen.
          </p>
          <ul className="flex max-h-[620px] flex-col gap-2.5 overflow-y-auto pt-1">
            {revisions.items.map((rev) => {
              const isCurrent = rev.revision === entry.revision
              return (
                <li
                  key={rev.id}
                  className={`rounded-md border p-3 text-xs ${
                    isCurrent ? "border-primary bg-primary/5" : "bg-background"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono font-semibold">
                      v{rev.revision}
                    </span>
                    <Badge variant={isCurrent ? "success" : "outline"}>
                      {isCurrent ? "Aktuell" : rev.status}
                    </Badge>
                  </div>
                  <div className="mt-1 font-medium">{rev.title}</div>
                  <div className="mt-0.5 text-[11px] text-muted-foreground">
                    {formatDateTime(rev.createdAt)}
                  </div>
                  {writable && !isCurrent && (
                    <div className="mt-2">
                      <ActionForm
                        action={restoreCMSEntryRevision.bind(
                          null,
                          entry.id,
                          rev.revision
                        )}
                        submit={`v${rev.revision} wiederherstellen`}
                        variant="outline"
                        size="sm"
                        confirm={`Fassung v${rev.revision} als neue aktuelle Revision v${entry.revision + 1} wiederherstellen?`}
                      />
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </aside>
      </div>
    </>
  )
}
