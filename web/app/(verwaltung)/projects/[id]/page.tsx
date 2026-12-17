import { FolderKanbanIcon, PencilIcon, Trash2Icon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import { replyProject } from "@/components/collab/actions"
import { Conversation } from "@/components/collab/conversation"
import { ProjectConversationFrame } from "@/components/projects/project-conversation-frame"
import { DocumentTable, UploadDialog } from "@/components/collab/documents"
import { ProjectSidebar } from "@/components/collab/project-sidebar"
import type { SignatureRequestItem } from "@/components/collab/signature-actions"
import { SignaturesSection } from "@/components/collab/signatures-section"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { IdempotencyKey } from "@/components/idempotency-key"
import { MetricCard } from "@/components/overview"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  createTime,
  deleteTime,
  setProjectStatus,
  startTimer,
  updateTime,
} from "@/components/projects/actions"
import { BillingTab } from "@/components/projects/billing-tab"
import { Board } from "@/components/projects/board"
import { CompleteProjectButton } from "@/components/projects/complete-project-button"
import {
  MilestonesSection,
  type Milestone,
} from "@/components/projects/milestones-section"
import { ProjectSettings } from "@/components/projects/project-settings"
import { TimeFields, WorkFields } from "@/components/projects/fields"
import {
  ProjectBillingTag,
  ProjectStatus,
} from "@/components/projects/project-table"
import { RunningClock } from "@/components/projects/running-timer"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import {
  api,
  load,
  type Project,
  type Billing,
  type Board as BoardData,
  type DocumentPage,
  type ExternalQuotePage,
  type Me,
  type Members,
  type MessagePage,
  type TimePage,
  type TaxSettings,
  type Timer,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { pageNumber, pageQuery, perPage } from "@/lib/paging"
import {
  canBill,
  canManage,
  canTrack,
  canWriteSales,
  optional,
  optionalFeature,
} from "@/lib/roles"
import { berlinParts, formatMinutes, formatSeconds } from "@/lib/time"
import { ObjectProperties } from "@/components/objects/object-properties"

export const metadata: Metadata = { title: "Projekt" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/projects/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/projects/${encodeURIComponent(id)}`
  const messagePage = pageNumber(query, "chat")
  const [
    project,
    board,
    members,
    quotes,
    times,
    timer,
    me,
    billing,
    documents,
    messages,
    milestones,
    signatures,
  ] = await load(
    Promise.all([
      api<Project>(path),
      api<BoardData>(`${path}/board`),
      api<Members>("/v1/members"),
      api<ExternalQuotePage>("/v1/external-quotes?limit=200"),
      api<TimePage>(`${path}/times?${pageQuery(query, "times", "times")}`),
      api<Timer>("/v1/timer"),
      api<Me>("/v1/me"),
      optional(api<Billing>(`${path}/billing`)),
      api<DocumentPage>(
        `/v1/documents?limit=200&project=${encodeURIComponent(id)}`
      ),
      api<MessagePage>(`${path}/messages?limit=${perPage}&page=${messagePage}`),
      optionalFeature(api<{ items: Milestone[] }>(`${path}/milestones`)),
      optionalFeature(
        api<{ items: SignatureRequestItem[] }>(
          `/v1/signatures?scopeType=project&scopeId=${encodeURIComponent(id)}`
        )
      ),
    ])
  )
  const tabs = [
    "conversation",
    "milestones",
    "acceptances",
    "times",
    "documents",
    "settings",
  ]
  if (billing) tabs.push("billing")
  const tab = tabs.find((name) => name === query.tab) ?? "board"
  const archived = project.archivedAt !== null
  const taxSettings =
    !archived &&
    !me.managed &&
    canBill(me) &&
    billing?.installmentDrafts.some((draft) => !draft.invoiceId)
      ? await optionalFeature(api<TaxSettings>("/v1/tax-settings"))
      : null
  const open = project.status === "open" && !archived
  const hourly = project.billing === "hourly"
  const work = {
    tasks: board.items.filter((t) => t.status !== "done"),
    hourly,
  }

  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title={project.title}
        description={`${project.number} · ${project.customer}`}
      >
        <ProjectStatus project={project} />
        <ProjectBillingTag billing={project.billing} />
        {archived && <Badge variant="secondary">Archiviert</Badge>}
        {open && !timer.entry && (
          <CreateDialog
            outline
            trigger="Zeit starten"
            title="Zeit starten"
            description={project.title}
            action={startTimer.bind(null, id)}
            submit="Starten"
          >
            <IdempotencyKey />
            <WorkFields {...work} />
          </CreateDialog>
        )}
        {!archived &&
          (open ? (
            <CompleteProjectButton
              projectId={id}
              projectTitle={project.title}
              billing={billing ?? null}
              canCreateDraft={!me.managed && canBill(me)}
            />
          ) : (
            <ActionForm
              key={project.status}
              action={setProjectStatus.bind(null, id, "reopen")}
              submit="Wieder öffnen"
              variant="outline"
            />
          ))}
      </PageHeader>
      <ObjectProperties object="projects" id={id} canManage={canManage(me)} />
      <div className="grid gap-3 sm:grid-cols-3">
        <MetricCard
          label="Genaue Zeit (nur intern)"
          value={formatSeconds(project.seconds ?? 0)}
        />
        <MetricCard
          label={
            hourly
              ? "Abrechenbar (sieht der Kunde)"
              : "Auf 15 Minuten gerundet (nur intern)"
          }
          value={
            project.budgetMinutes
              ? `${formatMinutes(project.billableMinutes ?? 0)} / ${formatMinutes(project.budgetMinutes)}`
              : formatMinutes(project.billableMinutes ?? 0)
          }
        />
        {billing && billing.openExtraCount > 0 && (
          <MetricCard
            label="Offene Zusatzleistungen"
            value={
              billing.openExtraMinutes > 0
                ? `${formatMinutes(billing.openExtraMinutes)} · ${formatCents(billing.openExtraNetCents)}`
                : `${billing.openExtraCount} Posten · ${formatCents(billing.openExtraNetCents)}`
            }
            href={`/projects/${id}?tab=billing`}
          />
        )}
        {project.externalQuoteId && (
          <MetricCard
            label="Angebot"
            value={project.externalQuote}
            href={`/quotes/${project.externalQuoteId}`}
          />
        )}
        {project.quoteId && (
          <MetricCard
            label="Auftrag"
            value={project.order}
            href={`/quotes/${project.quoteId}`}
          />
        )}
      </div>
      <UrlTabs defaultValue={tab}>
        <TabsList>
          <TabsTrigger value="board">Board</TabsTrigger>
          <TabsTrigger value="conversation">Unterhaltung</TabsTrigger>
          <TabsTrigger value="milestones">Meilensteine</TabsTrigger>
          <TabsTrigger value="acceptances">Abnahmen</TabsTrigger>
          <TabsTrigger value="times">Zeiten</TabsTrigger>
          <TabsTrigger value="documents">Dokumente</TabsTrigger>
          {billing && <TabsTrigger value="billing">Abrechnung</TabsTrigger>}
          <TabsTrigger value="settings">Einstellungen</TabsTrigger>
        </TabsList>
        <TabsContent value="board" className="pt-4">
          <Board
            project={id}
            number={project.number}
            tasks={board.items}
            customColumns={board.columns}
            canManage={open && canWriteSales(me)}
            members={members.items}
            today={berlinParts(new Date()).date}
            readOnly={!open || !canTrack(me)}
          />
        </TabsContent>
        <TabsContent value="conversation" className="pt-4">
          <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,20rem)]">
            <ProjectConversationFrame>
              <Conversation
                className="h-full min-h-0"
                messages={messages}
                page={messagePage}
                pageParam="chat"
                staff
                action={
                  !archived && canTrack(me)
                    ? replyProject.bind(null, id)
                    : undefined
                }
                realtime={{ scope: "project", id }}
              />
            </ProjectConversationFrame>
            <ProjectSidebar project={project} documents={documents} staff />
          </div>
        </TabsContent>
        <TabsContent value="milestones" className="pt-4">
          <MilestonesSection
            projectId={id}
            milestones={milestones?.items ?? []}
            canWrite={open && canTrack(me)}
            canManage={open && canWriteSales(me)}
          />
        </TabsContent>
        <TabsContent value="acceptances" className="pt-4">
          <SignaturesSection
            customerId={project.customerId}
            scopeType="project"
            scopeId={id}
            items={signatures?.items ?? []}
            canRequest={open && canTrack(me)}
            canSign={open && canTrack(me)}
          />
        </TabsContent>
        <TabsContent value="times" className="pt-4">
          <SettingsSection
            title="Zeiten"
            description={
              hourly
                ? "Der Kunde sieht Tag, Tätigkeit und die auf 15 Minuten aufgerundete Dauer, nie Beginn und Ende."
                : "Festpreis: Der Kunde sieht keine Zeiten."
            }
            action={
              open && (
                <CreateDialog
                  compact
                  trigger="Zeit nachtragen"
                  title="Zeit nachtragen"
                  action={createTime.bind(null, id)}
                  submit="Speichern"
                >
                  <TimeFields {...work} />
                </CreateDialog>
              )
            }
          >
            <ListView>
              <ListToolbar list="times" param="times" />
              <DataTable
                columns={[
                  "Beginn",
                  "Ende",
                  "Person",
                  "Tätigkeit",
                  "Genau",
                  "Gerundet",
                  "",
                ]}
                empty="Noch keine Zeiten."
                rows={times.items.map((entry) => [
                  formatDateTime(entry.startedAt),
                  entry.endedAt ? (
                    berlinParts(entry.endedAt).time.slice(0, 5)
                  ) : (
                    <Badge key="r" variant="warning">
                      <RunningClock startedAt={entry.startedAt} />
                    </Badge>
                  ),
                  entry.user,
                  <span key="d" className="flex flex-col gap-0.5">
                    <span className="flex flex-wrap items-center gap-1.5">
                      <span>{entry.description || "–"}</span>
                      {entry.extraWork && (
                        <Badge variant="warning">Zusatzleistung</Badge>
                      )}
                    </span>
                    {entry.task && (
                      <span className="text-sm text-muted-foreground">
                        {entry.task}
                      </span>
                    )}
                  </span>,
                  entry.seconds === null ? "–" : formatSeconds(entry.seconds),
                  entry.endedAt && !entry.billable ? (
                    <Badge key="nb" variant="outline">
                      Nicht abrechenbar
                    </Badge>
                  ) : entry.billableMinutes === null ? (
                    "–"
                  ) : (
                    formatMinutes(entry.billableMinutes)
                  ),
                  entry.invoiced ? (
                    entry.invoiceId ? (
                      <Link
                        key="i"
                        href={`/invoices?edit=${encodeURIComponent(entry.invoiceId)}`}
                        className="inline-flex items-center text-xs font-medium text-link hover:underline"
                      >
                        Im Rechnungsentwurf
                      </Link>
                    ) : (
                      <Badge key="i" variant="secondary">
                        Abgerechnet
                      </Badge>
                    )
                  ) : (
                    open && (
                      <div
                        key={entry.version}
                        className="flex justify-end gap-1"
                      >
                        {entry.endedAt && (
                          <CreateDialog
                            icon={<PencilIcon />}
                            trigger="Bearbeiten"
                            title="Zeit bearbeiten"
                            action={updateTime.bind(
                              null,
                              id,
                              entry.id,
                              entry.version
                            )}
                            submit="Speichern"
                          >
                            <TimeFields
                              {...work}
                              tasks={board.items}
                              entry={entry}
                            />
                          </CreateDialog>
                        )}
                        <ActionForm
                          action={deleteTime.bind(null, id, entry.id)}
                          submit="Löschen"
                          icon={<Trash2Icon />}
                          confirm="Der Zeiteintrag wird gelöscht."
                        />
                      </div>
                    )
                  ),
                ])}
              />
              <Pager total={times.total} param="times" />
            </ListView>
          </SettingsSection>
        </TabsContent>
        {billing && (
          <TabsContent value="billing" className="pt-4">
            <BillingTab
              project={project}
              billing={billing}
              canBill={canBill(me) && !archived}
              canCreateDraft={!me.managed && canBill(me) && !archived}
              canRate={canWriteSales(me) && !archived}
              managed={me.managed}
              taxSettings={taxSettings}
            />
          </TabsContent>
        )}
        <TabsContent value="documents" className="flex flex-col gap-4 pt-4">
          {open && canTrack(me) && (
            <div>
              <UploadDialog
                staff
                compact
                customer={project.customerId}
                project={project.id}
              />
            </div>
          )}
          <DocumentTable
            documents={documents.items}
            staff
            canWrite={canTrack(me)}
            canDelete={canManage(me)}
          />
        </TabsContent>
        <TabsContent value="settings" className="pt-4">
          <ProjectSettings
            project={project}
            quotes={quotes.items}
            canWrite={canWriteSales(me)}
            canDelete={canManage(me)}
          />
        </TabsContent>
      </UrlTabs>
    </>
  )
}
