import type { Metadata } from "next"

import { BulkBar, BulkSelection } from "@/components/bulk-selection"
import { UpcomingContracts } from "@/components/collab/contract-terms"
import { DocumentTable } from "@/components/collab/documents"
import { DocumentWorkspace } from "@/components/collab/document-workspace"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import {
  api,
  type ContractTerms,
  type CustomerPage,
  type DocumentFolder,
  type DocumentPage,
  type Me,
} from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canManage, canTrack, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Dokumente" }

export default async function Page({ searchParams }: PageProps<"/documents">) {
  const query = await searchParams
  const activeFolder =
    typeof query.folder === "string" ? query.folder.trim() : ""
  const rootOnly = query.root === "1"
  const unassignedOnly = query.unassigned === "1"

  const docParams = new URLSearchParams(pageQuery(query, "documents"))
  if (activeFolder) {
    docParams.set("folder", activeFolder)
  } else if (rootOnly) {
    docParams.set("rootOnly", "true")
  }
  if (unassignedOnly) {
    docParams.set("unassigned", "true")
  }

  const [me, page, customers, foldersRes, termsRes] = await Promise.all([
    api<Me>("/v1/me"),
    api<DocumentPage>(`/v1/documents?${docParams.toString()}`),
    api<CustomerPage>("/v1/customers?limit=200"),
    optionalFeature(api<{ items: DocumentFolder[] }>("/v1/document-folders")),
    optionalFeature(api<{ items: ContractTerms[] }>("/v1/contract-terms")),
  ])

  const folders = foldersRes?.items ?? []
  const sortedCustomers = customers.items
    .map(({ id, displayName }) => ({ id, name: displayName }))
    .sort((a, b) => a.name.localeCompare(b.name, "de"))

  return (
    <DocumentWorkspace
      folders={folders}
      customers={customers.items}
      activeFolder={activeFolder}
      rootOnly={rootOnly}
      unassignedOnly={unassignedOnly}
      canWrite={canTrack(me)}
    >
      <BulkSelection>
        <ListView>
          <UpcomingContracts
            items={termsRes?.items ?? []}
            today={new Date().toISOString().slice(0, 10)}
          />
          <ListToolbar list="documents" />
          {canTrack(me) && (
            <BulkBar
              entity="documents"
              noun={["Dokument", "Dokumente"]}
              archived={query.archived === "true"}
            />
          )}
          <DocumentTable
            documents={page.items}
            staff
            selectable={canTrack(me)}
            canWrite={canTrack(me)}
            canDelete={canManage(me)}
            folders={folders}
            customers={sortedCustomers}
          />
          <Pager total={page.total} />
        </ListView>
      </BulkSelection>
    </DocumentWorkspace>
  )
}
