import Link from "next/link"

import { billingLabels } from "./billing"
import { DataTable } from "@/components/data-table"
import { Badge } from "@/components/ui/badge"
import type { Project } from "@/lib/api"
import { formatMinutes, formatSeconds } from "@/lib/time"

export function ProjectStatus({ project }: { project: Project }) {
  return project.status === "open" ? (
    <Badge variant="default">Offen</Badge>
  ) : (
    <Badge variant="success">Abgeschlossen</Badge>
  )
}

export function ProjectBillingTag({
  billing,
}: {
  billing: Project["billing"]
}) {
  return <Badge variant="outline">{billingLabels[billing]}</Badge>
}

export function ProjectTable({
  projects,
  staff,
}: {
  projects: Project[]
  staff?: boolean
}) {
  return (
    <DataTable
      columns={[
        "Nummer",
        "Titel",
        ...(staff ? ["Kunde"] : []),
        "Angebot",
        "Abrechnung",
        ...(staff ? ["Genaue Zeit"] : []),
        "Abrechenbar",
        "Status",
      ]}
      empty="Noch keine Projekte."
      rows={projects.map((project) => [
        <Link
          key="n"
          href={`/projects/${project.id}`}
          className="font-medium text-kumo-link hover:underline"
        >
          {project.number}
        </Link>,
        project.title,
        ...(staff ? [project.customer] : []),
        project.externalQuote ?? project.order ?? "–",
        <ProjectBillingTag key="b" billing={project.billing} />,
        ...(staff ? [formatSeconds(project.seconds ?? 0)] : []),
        project.billing === "hourly" && project.billableMinutes !== null
          ? formatMinutes(project.billableMinutes)
          : "–",
        <ProjectStatus key="s" project={project} />,
      ])}
    />
  )
}
