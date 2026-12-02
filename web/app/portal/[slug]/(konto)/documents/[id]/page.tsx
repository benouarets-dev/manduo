import type { Metadata } from "next"

import { DocuSealSubmissionsSection } from "@/components/collab/docuseal-submissions"
import { VersionTable } from "@/components/collab/documents"
import {
  api,
  load,
  type DocuSealSubmission,
  type Document,
  type VersionPage,
} from "@/lib/api"
import { pageNumber, perPage } from "@/lib/paging"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Dokument" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/documents/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/portal/documents/${encodeURIComponent(id)}`
  const [document, versions, submissions] = await load(
    Promise.all([
      api<Document>(path),
      api<VersionPage>(
        `${path}/versions?limit=${perPage}&page=${pageNumber(query)}`
      ),
      optionalFeature(
        api<{ items: DocuSealSubmission[] }>(
          `/v1/portal/docuseal/submissions?documentId=${encodeURIComponent(id)}`
        )
      ),
    ])
  )
  return (
    <>
      <VersionTable document={document} versions={versions} />
      <DocuSealSubmissionsSection
        documentId={id}
        submissions={submissions?.items ?? []}
        portal
        fields={document.signatureFields ?? []}
      />
    </>
  )
}
