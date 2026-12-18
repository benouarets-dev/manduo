"use client"

import { FileCode2Icon, FileTextIcon, UploadCloudIcon } from "lucide-react"
import * as React from "react"

import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import { InfoHint } from "@/components/info-hint"

/** Linke Spalte: Beleg-Upload per Drag & Drop, Vorschau (Bild, PDF, XML) und OCR-Hinweis. */
export function ExpenseReceiptPanel({
  previewUrl,
  activeFilename,
  isImage,
  isPdf,
  isXml,
  onFileSelected,
}: {
  previewUrl: string | null
  activeFilename: string
  isImage: boolean
  isPdf: boolean
  isXml: boolean
  onFileSelected: (file: File | null | undefined) => void
}) {
  const [dragging, setDragging] = React.useState(false)
  const fileInputRef = React.useRef<HTMLInputElement>(null)

  return (
    <div className="flex min-h-0 flex-col border-b bg-muted/20 p-5 lg:border-r lg:border-b-0">
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-sm font-medium">
          <span>Beleg-Scan &amp; Vorschau</span>
          <InfoHint
            title="Automatische Belegerkennung"
            content="Lade eine XRechnung (.xml), ein ZUGFeRD-/Factur-X-PDF, eine reguläre PDF-Rechnung oder ein Foto (.jpg/.png) hoch. Manduo liest Belegnummer, Datum, Fälligkeit, Lieferant und Beträge automatisch aus."
          />
        </div>
      </div>

      <input
        ref={fileInputRef}
        type="file"
        accept=".pdf,.png,.jpg,.jpeg,.webp,.xml,application/pdf,image/*,application/xml,text/xml"
        className="hidden"
        onChange={(e) => onFileSelected(e.target.files?.[0])}
      />

      <div
        onDragOver={(e) => {
          e.preventDefault()
          setDragging(true)
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault()
          setDragging(false)
          onFileSelected(e.dataTransfer.files?.[0])
        }}
        className={`relative flex min-h-[280px] flex-1 flex-col items-center justify-center overflow-hidden rounded-xl border-2 border-dashed transition-colors ${
          dragging
            ? "border-primary bg-primary/5"
            : previewUrl
              ? "border-border bg-background"
              : "border-border/80 bg-background/70 hover:border-primary/50"
        }`}
      >
        {previewUrl ? (
          isImage ? (
            /* eslint-disable-next-line @next/next/no-img-element */
            <img
              src={previewUrl}
              alt={activeFilename || "Belegvorschau"}
              className="h-full max-h-[calc(92vh-140px)] w-full object-contain p-2"
            />
          ) : isPdf ? (
            // Gleicher Reader wie bei Rechnungen und Angeboten, Start bei 100 % (Seitenbreite).
            <div className="h-full w-full">
              <PdfDocumentViewer
                src={previewUrl}
                title={activeFilename || "PDF-Beleg"}
                showDownload={false}
                heightClass="h-[calc(92vh-190px)] min-h-[420px]"
              />
            </div>
          ) : (
            <div className="flex flex-col items-center gap-3 p-6 text-center">
              {isXml ? (
                <FileCode2Icon className="size-12 text-muted-foreground" />
              ) : (
                <FileTextIcon className="size-12 text-muted-foreground" />
              )}
              <div>
                <p className="text-sm font-medium">{activeFilename}</p>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {isXml
                    ? "Elektronische Rechnung (XML) geladen und ausgelesen"
                    : "Belegdatei angehängt"}
                </p>
              </div>
            </div>
          )
        ) : (
          <button
            type="button"
            onClick={() => fileInputRef.current?.click()}
            className="flex h-full w-full flex-col items-center justify-center gap-3 p-8 text-center"
          >
            <div className="flex size-14 items-center justify-center rounded-2xl bg-muted">
              <UploadCloudIcon className="size-7 text-muted-foreground" />
            </div>
            <div className="space-y-1">
              <p className="text-sm font-medium">
                Beleg hier ablegen oder Datei auswählen
              </p>
              <p className="text-xs text-muted-foreground">
                Unterstützt PDF (inkl. ZUGFeRD), XRechnung XML sowie
                JPG/PNG-Fotos per OCR (max. 10 MB)
              </p>
            </div>
          </button>
        )}
      </div>
    </div>
  )
}
