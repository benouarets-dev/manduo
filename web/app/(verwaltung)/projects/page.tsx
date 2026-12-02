import { FolderKanbanIcon } from "lucide-react"
import type { Metadata } from "next"

import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  GlobalBoard,
  type GlobalTask,
} from "@/components/projects/global-board"
import { ProjectDialog } from "@/components/projects/project-dialog"
import { ProjectTable } from "@/components/projects/project-table"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  type CustomerPage,
  type ExternalQuotePage,
  type Members,
  type ProjectPage,
} from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { optionalFeature } from "@/lib/roles"
import { berlinParts } from "@/lib/time"

export const metadata: Metadata = { title: "Projekte" }

export default async function Page({ searchParams }: PageProps<"/projects">) {
  const query = await searchParams
  const [page, customers, quotes, board, members] = await Promise.all([
    api<ProjectPage>(`/v1/projects?${pageQuery(query, "projects")}`),
    api<CustomerPage>("/v1/customers?limit=200"),
    api<ExternalQuotePage>("/v1/external-quotes?limit=200"),
    optionalFeature(api<{ items: GlobalTask[] }>("/v1/board")),
    api<Members>("/v1/members"),
  ])
  const tab = query.tab === "board" ? "board" : "list"
  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title="Projekte"
        info="Verknüpfte Projekte legst du in der Auftragsliste über „Projekt erstellen“ an. Leistungen über einem Festpreis können als Zusatzleistung erfasst und bei Projektabschluss direkt als Rechnungsentwurf abgerechnet werden."
      >
        <ProjectDialog
          customers={customers.items
            .map(({ id, displayName }) => ({ id, name: displayName }))
            .sort((a, b) => a.name.localeCompare(b.name, "de"))}
          quotes={quotes.items}
        />
      </PageHeader>
      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="list">Liste</TabsTrigger>
          <TabsTrigger value="board">Board</TabsTrigger>
        </TabsList>
        <TabsContent value="list" className="flex flex-col gap-4 pt-4">
          <ListView>
            <ListToolbar list="projects" />
            <ProjectTable projects={page.items} staff />
            <Pager total={page.total} />
          </ListView>
        </TabsContent>
        <TabsContent value="board" className="pt-4">
          <GlobalBoard
            tasks={board?.items ?? []}
            members={members.items}
            today={berlinParts(new Date()).date}
          />
        </TabsContent>
      </UrlTabs>
    </>
  )
}
