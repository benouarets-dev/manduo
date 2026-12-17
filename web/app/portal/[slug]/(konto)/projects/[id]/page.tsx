import { FolderKanbanIcon } from "lucide-react"
import { DetailSheet } from "@/components/detail-sheet"
import type { Metadata } from "next"

import { replyProject } from "@/components/collab/actions"
import { Conversation } from "@/components/collab/conversation"
import { ProjectConversationFrame } from "@/components/projects/project-conversation-frame"
import { ProjectSidebar } from "@/components/collab/project-sidebar"
import type { SignatureRequestItem } from "@/components/collab/signature-actions"
import { SignaturesSection } from "@/components/collab/signatures-section"
import { DataTable } from "@/components/data-table"
import { MetricCard } from "@/components/overview"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { taskStatuses } from "@/components/projects/fields"
import {
  ProjectBillingTag,
  ProjectStatus,
} from "@/components/projects/project-table"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import {
  api,
  load,
  type CustomerTimePage,
  type DocumentPage,
  type MessagePage,
  type Project,
  type TaskPage,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { pageNumber, pageQuery, perPage } from "@/lib/paging"
import { canOrder, getPortalMe } from "@/lib/portal"
import { optionalFeature } from "@/lib/roles"
import { formatMinutes } from "@/lib/time"

export const metadata: Metadata = { title: "Projekt" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/projects/[id]">) {
  const me = await getPortalMe()
  if (!me) return null
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/portal/projects/${encodeURIComponent(id)}`
  const messagePage = pageNumber(query, "chat")
  const [project, tasks, messages, signatures, documents] = await load(
    Promise.all([
      api<Project>(path),
      api<TaskPage>(`${path}/tasks?${pageQuery(query, "tasks", "tasks")}`),
      api<MessagePage>(`${path}/messages?limit=${perPage}&page=${messagePage}`),
      optionalFeature(
        api<{ items: SignatureRequestItem[] }>(
          `/v1/portal/signatures?scopeType=project&scopeId=${encodeURIComponent(id)}`
        )
      ),
      api<DocumentPage>(
        `/v1/portal/documents?limit=200&project=${encodeURIComponent(id)}`
      ),
    ])
  )
  const times =
    project.billing === "hourly"
      ? await api<CustomerTimePage>(
          `${path}/times?${pageQuery(query, "customerTimes", "times")}`
        )
      : null
  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title={project.title}
        description={[
          project.number,
          project.externalQuote && `Angebot ${project.externalQuote}`,
        ]
          .filter(Boolean)
          .join(" · ")}
      >
        <ProjectStatus project={project} />
        <ProjectBillingTag billing={project.billing} />
      </PageHeader>
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,20rem)]">
        <ProjectConversationFrame fill={messages.total > 0}>
          <Conversation
            className={messages.total > 0 ? "h-full min-h-0" : undefined}
            messages={messages}
            page={messagePage}
            pageParam="chat"
            staff={false}
            action={
              !project.archivedAt && canOrder(me)
                ? replyProject.bind(null, id)
                : undefined
            }
            realtime={{ scope: "project", id }}
          />
        </ProjectConversationFrame>
        <DetailSheet>
          <ProjectSidebar
            project={project}
            documents={documents}
            staff={false}
          />
        </DetailSheet>
      </div>
      {signatures && signatures.items.length > 0 && (
        <SignaturesSection
          customerId={project.customerId}
          scopeType="project"
          scopeId={id}
          items={signatures.items}
          canRequest={false}
          canSign={!project.archivedAt && canOrder(me)}
        />
      )}
      <SettingsSection title="Aufgaben">
        <ListView>
          <ListToolbar list="tasks" param="tasks" />
          <DataTable
            columns={["Aufgabe", "Status", "Fällig"]}
            empty="Keine Aufgaben."
            rows={tasks.items.map((task) => [
              <span key="t" className="font-medium">
                {task.title}
              </span>,
              <Badge
                key="s"
                variant={task.status === "done" ? "success" : "outline"}
              >
                {taskStatuses[task.status]}
              </Badge>,
              task.dueDate ? formatDate(task.dueDate) : "–",
            ])}
          />
          <Pager total={tasks.total} param="tasks" />
        </ListView>
      </SettingsSection>
      {times && (
        <SettingsSection
          title="Leistungsnachweis"
          description="Jeder Eintrag ist auf angefangene 15 Minuten aufgerundet."
        >
          <div className="grid gap-3 sm:grid-cols-3">
            <MetricCard
              label="Gesamt"
              value={formatMinutes(project.billableMinutes ?? 0)}
            />
          </div>
          <ListView>
            <ListToolbar list="customerTimes" param="times" />
            <DataTable
              columns={["Datum", "Tätigkeit", "Dauer"]}
              empty="Noch keine Zeiten."
              rows={times.items.map((entry) => [
                formatDate(entry.date),
                entry.description || "–",
                formatMinutes(entry.billableMinutes),
              ])}
            />
            <Pager total={times.total} param="times" />
          </ListView>
        </SettingsSection>
      )}
    </>
  )
}
