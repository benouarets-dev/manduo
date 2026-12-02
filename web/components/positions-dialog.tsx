"use client"

import { DownloadIcon, EyeIcon } from "lucide-react"

import { DocumentDetailLayout } from "@/components/billing/document-detail-layout"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import { IconTip } from "@/components/icon-tip"
import { PositionsList } from "@/components/positions-list"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"

/**
 * Zeigt Belegpositionen mit der zugehörigen PDF-Vorschau.
 */
export function PositionsDialog({
  title,
  description,
  status,
  facts,
  download,
  previewSrc,
  previewBadge,
  ...list
}: {
  title: string
  description?: string
  /** Statusabzeichen neben dem Titel. */
  status?: React.ReactNode
  facts?: { label: string; value: string }[]
  /** Adresse der PDF-Datei zum Herunterladen. */
  download?: string
  /** Adresse des PDFs für die Vorschau. */
  previewSrc?: string
  /** Herkunftskennzeichnung, z. B. „sevDesk-Dokument“ oder „ZUGFeRD-PDF“. */
  previewBadge?: string
} & React.ComponentProps<typeof PositionsList>) {
  const positions = (
    <>
      {facts && facts.length > 0 && (
        <dl className="flex flex-wrap gap-x-10 gap-y-3">
          {facts.map((fact) => (
            <div key={fact.label} className="flex flex-col gap-0.5">
              <dt className="text-xs text-muted-foreground">{fact.label}</dt>
              <dd className="text-sm font-medium">{fact.value}</dd>
            </div>
          ))}
        </dl>
      )}
      <PositionsList {...list} />
    </>
  )

  return (
    <Dialog>
      <IconTip
        label={
          previewSrc ? `Dokument ${title} anzeigen` : `Positionen von ${title}`
        }
      >
        <DialogTrigger render={<Button variant="ghost" size="icon-sm" />}>
          <EyeIcon />
        </DialogTrigger>
      </IconTip>
      <DialogContent className="flex max-h-[90svh] flex-col gap-0 overflow-hidden p-0 sm:max-w-6xl">
        <DialogHeader className="gap-2 border-b px-6 py-4 pr-14">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-3">
              <DialogTitle className="text-lg font-semibold">
                {title}
              </DialogTitle>
              {status}
            </div>
          </div>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-6 py-5">
          {previewSrc ? (
            <DocumentDetailLayout
              preview={
                <PdfDocumentViewer
                  src={previewSrc}
                  downloadHref={download ?? previewSrc}
                  title={title}
                  badge={previewBadge}
                  heightClass="h-[62vh] min-h-[360px]"
                />
              }
            >
              {positions}
            </DocumentDetailLayout>
          ) : (
            positions
          )}
        </div>
        {download && !previewSrc && (
          <div className="flex justify-end border-t px-6 py-4">
            <Button
              variant="outline"
              nativeButton={false}
              render={<a href={download} download />}
            >
              <DownloadIcon />
              PDF herunterladen
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
