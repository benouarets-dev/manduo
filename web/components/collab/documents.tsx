import { DownloadIcon, FileSignatureIcon, FilesIcon } from "lucide-react"
import Link from "next/link"

import { uploadDocument } from "./actions"
import { FolderPickerField } from "./document-explorer"
import { DocumentRowMenu } from "./document-row-menu"
import { RetentionSlider } from "./retention-slider"
import {
  SignableModeField,
  SignableProvider,
  VisibilityField,
} from "./signable-fields"
import { CreateDialog, type FormSection } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextField } from "@/components/field"
import { FileField } from "@/components/file-field"
import { IconTip } from "@/components/icon-tip"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { Document, DocumentFolder, VersionPage } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { formatSize } from "@/lib/size"
import { NewTabHint } from "@/components/new-tab-hint"

function StepIntro({ children }: { children: React.ReactNode }) {
  return <p className="-mt-2 text-sm text-muted-foreground">{children}</p>
}

/**
 * Schritte „Signatur“, „Freigabe“ und „Aufbewahrung“ beim Hochladen und Bearbeiten in der
 * Verwaltung. Der Dialog muss in einem SignableProvider liegen.
 */
function staffSections(document?: Document): FormSection[] {
  return [
    {
      value: "signatur",
      label: "Signatur",
      content: (
        <>
          <StepIntro>
            Soll das Dokument unterschrieben werden? Nur dann lassen sich
            Signaturfelder platzieren.
          </StepIntro>
          <SignableModeField />
        </>
      ),
    },
    {
      value: "freigabe",
      label: "Freigabe",
      content: (
        <>
          <StepIntro>Wer das Dokument im Portal sehen darf.</StepIntro>
          <VisibilityField document={document} />
        </>
      ),
    },
    {
      value: "aufbewahrung",
      label: "Aufbewahrung",
      content: (
        <>
          <StepIntro>
            Gesetzliche Aufbewahrungsfrist, z. B. für Verträge oder
            Geschäftsbriefe.
          </StepIntro>
          <RetentionSlider
            defaultValue={document?.retention ?? 0}
            minValue={document?.retention ?? 0}
          />
        </>
      ),
    },
  ]
}

export function UploadDialog({
  staff,
  customers,
  customer,
  project,
  folders = [],
  defaultFolder = "",
  compact,
  outline,
  open,
  onOpenChange,
  hideTrigger,
}: {
  staff?: boolean
  customers?: { id: string; name: string }[]
  customer?: string
  project?: string
  folders?: DocumentFolder[]
  defaultFolder?: string
  compact?: boolean
  outline?: boolean
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const dialog = (
    <CreateDialog
      compact={compact}
      outline={outline}
      open={open}
      onOpenChange={onOpenChange}
      hideTrigger={hideTrigger}
      trigger="Dokument hochladen"
      title="Dokument hochladen"
      action={uploadDocument}
      submit="Hochladen"
      sections={[
        {
          value: "datei",
          label: "Datei",
          content: (
            <>
              {customer && (
                <input type="hidden" name="customerId" value={customer} />
              )}
              {project && (
                <input type="hidden" name="projectId" value={project} />
              )}
              <FileField required />
              <TextField
                name="name"
                label="Name"
                hint="Leer lassen, um den Dateinamen zu übernehmen."
              />
              {customers && (
                <SelectField
                  name="customerId"
                  label="Kunde (optional)"
                  hint="Leer lassen für allgemeine bzw. interne Dokumente (z. B. Musterverträge)."
                >
                  <option value="">Kein Kunde (allgemein / intern)</option>
                  {customers.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </SelectField>
              )}
              {staff ? (
                <FolderPickerField
                  folders={folders}
                  defaultValue={defaultFolder}
                />
              ) : (
                <TextField
                  name="folder"
                  label="Ordner"
                  placeholder="Verträge"
                />
              )}
            </>
          ),
        },
        ...(staff ? staffSections() : []),
      ]}
    />
  )
  return staff ? <SignableProvider>{dialog}</SignableProvider> : dialog
}

const visibilityLabels = {
  internal: "Intern",
  customer: "Kunde",
  contacts: "Ausgewählte Kontakte",
} as const

export function DocumentTable({
  documents,
  staff,
  canWrite,
  canDelete,
  folders = [],
  customers,
  selectable = false,
}: {
  documents: Document[]
  staff?: boolean
  canWrite?: boolean
  canDelete?: boolean
  folders?: DocumentFolder[]
  customers?: { id: string; name: string }[]
  /** Checkboxen für Sammelaktionen (im BulkSelection-Rahmen). */
  selectable?: boolean
}) {
  return (
    <DataTable
      selectable={selectable}
      rowKeys={documents.map((d) => d.id)}
      columns={[
        "Name",
        "Ordner",
        ...(staff ? ["Kunde", "Sichtbarkeit"] : []),
        "Größe",
        "Version",
        "Geändert",
        "",
      ]}
      empty="Keine Dokumente in dieser Ansicht."
      rows={documents.map((document) => [
        <span key="n" className="flex flex-col">
          <Link
            href={`/documents/${document.id}`}
            className="font-medium text-link hover:underline"
          >
            {document.name}
          </Link>
          {document.filename !== document.name && (
            <span className="text-sm text-muted-foreground">
              {document.filename}
            </span>
          )}
        </span>,
        document.folder ? (
          <Link
            key="f"
            href={`/documents?folder=${encodeURIComponent(document.folder)}`}
            className="text-sm text-muted-foreground hover:text-foreground hover:underline"
          >
            {document.folder}
          </Link>
        ) : (
          "–"
        ),
        ...(staff
          ? [
              document.customer ? (
                document.customer
              ) : (
                <span key="nocust" className="text-xs text-muted-foreground">
                  Allgemein (ohne Kunde)
                </span>
              ),
              <span key="v" className="flex flex-wrap gap-1">
                <Badge
                  variant={
                    document.visibility === "customer" ? "default" : "outline"
                  }
                >
                  {visibilityLabels[document.visibility]}
                </Badge>
                {document.signable && (
                  <Badge variant="secondary" className="gap-1">
                    <FileSignatureIcon className="size-3" />
                    Signatur
                  </Badge>
                )}
                {document.archivedAt && (
                  <Badge variant="secondary">Archiviert</Badge>
                )}
                {document.retainedUntil && (
                  <Badge variant="warning">
                    Bis {formatDate(document.retainedUntil)}
                  </Badge>
                )}
              </span>,
            ]
          : []),
        formatSize(document.size),
        <Badge key="ver" variant="secondary" className="font-mono text-xs">
          v{document.version}
        </Badge>,
        <span key="a" className="flex flex-col">
          {formatDateTime(document.updatedAt)}
          <span className="text-sm text-muted-foreground">
            {document.author}
          </span>
        </span>,
        <div
          key={`${document.version}-${document.archivedAt}`}
          className="flex justify-end"
        >
          <SignableProvider key={String(document.signable)} document={document}>
            <DocumentRowMenu
              document={document}
              staff={staff}
              canWrite={canWrite}
              canDelete={canDelete}
              editSections={
                staff
                  ? [
                      {
                        value: "allgemein",
                        label: "Allgemein",
                        content: (
                          <>
                            <input
                              type="hidden"
                              name="projectId"
                              value={document.projectId ?? ""}
                            />
                            <TextField
                              name="name"
                              label="Name"
                              defaultValue={document.name}
                              required
                            />
                            {customers && (
                              <SelectField
                                name="customerId"
                                label="Kunde (optional)"
                                defaultValue={document.customerId ?? ""}
                              >
                                <option value="">
                                  Kein Kunde (allgemein / intern)
                                </option>
                                {customers.map((c) => (
                                  <option key={c.id} value={c.id}>
                                    {c.name}
                                  </option>
                                ))}
                              </SelectField>
                            )}
                            <FolderPickerField
                              folders={folders}
                              defaultValue={document.folder}
                            />
                          </>
                        ),
                      },
                      ...staffSections(document),
                    ]
                  : undefined
              }
            />
          </SignableProvider>
        </div>,
      ])}
    />
  )
}

export function VersionTable({
  document,
  versions,
  action,
}: {
  document: Document
  versions: VersionPage
  action?: React.ReactNode
}) {
  return (
    <>
      <PageHeader
        icon={FilesIcon}
        title={document.name}
        description={[
          document.customer || "Allgemein (ohne Kunde)",
          document.project,
          document.folder,
        ]
          .filter(Boolean)
          .join(" · ")}
      >
        {action}
      </PageHeader>
      <DataTable
        columns={["Version", "Datei", "Größe", "Von", "Datum", ""]}
        empty="Keine Versionen."
        rows={versions.items.map((version) => [
          <Badge key="v" variant="secondary" className="font-mono text-xs">
            v{version.version}
          </Badge>,
          <a
            key="f"
            href={`/documents/${document.id}/file?inline=1&version=${version.version}`}
            target="_blank"
            rel="noreferrer"
            className="font-medium text-link hover:underline"
          >
            {version.filename}
            <NewTabHint />
          </a>,
          formatSize(version.size),
          version.author,
          formatDateTime(version.createdAt),
          <div key="d" className="flex justify-end">
            <IconTip label={`Version ${version.version} herunterladen`}>
              <Button
                variant="ghost"
                size="icon-sm"
                nativeButton={false}
                render={
                  <a
                    href={`/documents/${document.id}/file?version=${version.version}`}
                    download
                  />
                }
              >
                <DownloadIcon />
              </Button>
            </IconTip>
          </div>,
        ])}
      />
      <Pager total={versions.total} />
    </>
  )
}
