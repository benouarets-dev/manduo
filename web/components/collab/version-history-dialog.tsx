"use client"

import { ChevronLeftIcon, ChevronRightIcon, DownloadIcon } from "lucide-react"
import { useEffect, useState, useTransition } from "react"

import { listVersions } from "./actions"
import { IconTip } from "@/components/icon-tip"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import type { Document, VersionPage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatSize } from "@/lib/size"
import { NewTabHint } from "@/components/new-tab-hint"

const perPage = 10

type DocumentRef = Pick<Document, "id" | "name" | "version">

/** Versionshistorie eines Dokuments; lädt die Versionen beim Öffnen. */
export function VersionHistoryDialog({
  document,
  open,
  onOpenChange,
}: {
  document: DocumentRef
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Versionshistorie</DialogTitle>
          <DialogDescription>
            {document.name} · aktuell v{document.version}
          </DialogDescription>
        </DialogHeader>
        <VersionHistory document={document} />
      </DialogContent>
    </Dialog>
  )
}

function VersionHistory({ document }: { document: DocumentRef }) {
  const [versions, setVersions] = useState<VersionPage | null>(null)
  const [page, setPage] = useState(1)
  const [loading, startLoading] = useTransition()

  const fetchPage = (next: number) =>
    startLoading(async () => {
      setVersions(await listVersions(document.id, next))
    })

  useEffect(() => {
    fetchPage(1)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [document.id])

  const go = (next: number) => {
    setPage(next)
    fetchPage(next)
  }

  return (
    <>
      <VersionList document={document} versions={versions} loading={loading} />
      {versions && versions.total > perPage && (
        <DialogFooter className="items-center sm:justify-between">
          <span className="text-xs text-muted-foreground">
            Seite {page} von {Math.ceil(versions.total / perPage)}
          </span>
          <div className="flex gap-1">
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Vorherige Seite"
              disabled={loading || page <= 1}
              onClick={() => go(page - 1)}
            >
              <ChevronLeftIcon />
            </Button>
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Nächste Seite"
              disabled={loading || page * perPage >= versions.total}
              onClick={() => go(page + 1)}
            >
              <ChevronRightIcon />
            </Button>
          </div>
        </DialogFooter>
      )}
    </>
  )
}

function VersionList({
  document,
  versions,
  loading,
}: {
  document: DocumentRef
  versions: VersionPage | null
  loading: boolean
}) {
  if (!versions) {
    return (
      <div className="flex min-h-32 items-center justify-center text-muted-foreground">
        {loading ? <Spinner /> : "Die Versionen konnten nicht geladen werden."}
      </div>
    )
  }
  return (
    <ul
      aria-busy={loading}
      className="divide-y rounded-lg border aria-busy:opacity-60"
    >
      {versions.items.map((version) => (
        <li
          key={version.version}
          className="flex items-center gap-3 px-3 py-2.5"
        >
          <Badge
            variant={
              version.version === document.version ? "default" : "secondary"
            }
            className="font-mono text-xs"
          >
            v{version.version}
          </Badge>
          <span className="flex min-w-0 flex-1 flex-col">
            <a
              href={`/documents/${document.id}/file?inline=1&version=${version.version}`}
              target="_blank"
              rel="noreferrer"
              className="truncate font-medium text-link hover:underline"
            >
              {version.filename}
              <NewTabHint />
            </a>
            <span className="text-xs text-muted-foreground">
              {formatDateTime(version.createdAt)} · {version.author} ·{" "}
              {formatSize(version.size)}
            </span>
          </span>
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
        </li>
      ))}
    </ul>
  )
}
