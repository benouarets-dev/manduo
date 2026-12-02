import { FolderKanbanIcon } from "lucide-react"
import type { Metadata } from "next"

import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { ProjectTable } from "@/components/projects/project-table"
import { api, type ProjectPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Projekte" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/projects">) {
  const me = await getPortalMe()
  if (!me) return null
  const page = await api<ProjectPage>(
    `/v1/portal/projects?${pageQuery(await searchParams, "projects")}`
  )
  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title="Projekte"
        description={`Eure Projekte bei ${me.tenant}.`}
      />
      <ListView>
        <ListToolbar list="projects" />
        <ProjectTable projects={page.items} />
        <Pager total={page.total} />
      </ListView>
    </>
  )
}
