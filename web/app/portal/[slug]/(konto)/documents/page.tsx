import { FilesIcon } from "lucide-react"
import type { Metadata } from "next"

import { UploadDialog } from "@/components/collab/documents"
import { CustomerFiles } from "@/components/customers/customer-records"
import { PageHeader } from "@/components/page-header"
import { api, type CustomerFilePage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Dokumente & Geschäftsbriefe" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/documents">) {
  const me = await getPortalMe()
  if (!me) return null
  const query = pageQuery(await searchParams, "portalFiles")
  const page = await api<CustomerFilePage>(`/v1/portal/files?${query}`)
  return (
    <>
      <PageHeader icon={FilesIcon} title="Dokumente & Geschäftsbriefe">
        {canOrder(me) && <UploadDialog />}
      </PageHeader>
      <CustomerFiles page={page} portal canUpload={canOrder(me)} />
    </>
  )
}
