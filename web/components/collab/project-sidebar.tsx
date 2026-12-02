import {
  Building2Icon,
  CalendarDaysIcon,
  CircleDotIcon,
  Clock3Icon,
  FileCheckIcon,
  FileTextIcon,
  HashIcon,
  ReceiptTextIcon,
} from "lucide-react"
import Link from "next/link"

import { Detail, SidebarCard, SidebarDocuments } from "./ticket-sidebar"
import {
  ProjectBillingTag,
  ProjectStatus,
} from "@/components/projects/project-table"
import { Badge } from "@/components/ui/badge"
import type { DocumentPage, Project } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatMinutes } from "@/lib/time"

export function ProjectSidebar({
  project,
  documents,
  staff,
}: {
  project: Project
  documents?: DocumentPage
  staff: boolean
}) {
  return (
    <aside
      aria-label="Projektdetails"
      className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-16"
    >
      <SidebarCard title="Details">
        <dl className="px-4 pb-2">
          <Detail icon={CircleDotIcon} label="Status">
            <span className="flex flex-wrap justify-end gap-1">
              <ProjectStatus project={project} />
              {project.archivedAt && (
                <Badge variant="secondary">Archiviert</Badge>
              )}
            </span>
          </Detail>
          <Detail icon={ReceiptTextIcon} label="Abrechnung">
            <ProjectBillingTag billing={project.billing} />
          </Detail>
          <Detail icon={HashIcon} label="Nummer">
            <span className="tabular-nums">{project.number}</span>
          </Detail>
          {staff && (
            <Detail icon={Building2Icon} label="Kunde">
              <Link
                className="text-kumo-link hover:underline"
                href={`/customers/${project.customerId}`}
              >
                {project.customer}
              </Link>
            </Detail>
          )}
          {project.externalQuote && (
            <Detail icon={FileTextIcon} label="Angebot">
              {project.externalQuoteId ? (
                <Link
                  className="text-kumo-link hover:underline"
                  href={`/quotes/${project.externalQuoteId}`}
                >
                  {project.externalQuote}
                </Link>
              ) : (
                project.externalQuote
              )}
            </Detail>
          )}
          {project.order && (
            <Detail icon={FileCheckIcon} label="Auftrag">
              {project.quoteId ? (
                <Link
                  className="text-kumo-link hover:underline"
                  href={`/quotes/${project.quoteId}`}
                >
                  {project.order}
                </Link>
              ) : (
                project.order
              )}
            </Detail>
          )}
          {project.billableMinutes !== null && (
            <Detail icon={Clock3Icon} label="Abrechenbar">
              <span className="tabular-nums">
                {formatMinutes(project.billableMinutes)}
              </span>
            </Detail>
          )}
          <Detail icon={CalendarDaysIcon} label="Erstellt">
            <time className="tabular-nums" dateTime={project.createdAt}>
              {formatDateTime(project.createdAt)}
            </time>
          </Detail>
        </dl>
      </SidebarCard>
      {documents && documents.total > 0 && (
        <SidebarDocuments title="Dokumente" documents={documents} />
      )}
    </aside>
  )
}
