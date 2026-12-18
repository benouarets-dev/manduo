"use client"

import {
  ChevronLeftIcon,
  ChevronRightIcon,
  DownloadIcon,
  FileTextIcon,
  MinusIcon,
  PlusIcon,
} from "lucide-react"
import type {
  PDFDocumentLoadingTask,
  PDFDocumentProxy,
  RenderTask,
} from "pdfjs-dist"
import { useEffect, useRef, useState } from "react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"

export function PdfDocumentViewer({
  src,
  downloadHref,
  title,
  badge,
  heightClass = "h-[72vh] min-h-[420px]",
  showDownload = true,
}: {
  src: string
  downloadHref?: string
  title: string
  badge?: string
  heightClass?: string
  showDownload?: boolean
}) {
  return (
    <PdfPreview
      key={src}
      src={src}
      title={title}
      badge={badge}
      downloadHref={showDownload ? (downloadHref ?? src) : undefined}
      heightClass={heightClass}
    />
  )
}

function PdfPreview({
  src,
  title,
  badge,
  downloadHref,
  heightClass,
}: {
  src: string
  title: string
  badge?: string
  downloadHref?: string
  heightClass: string
}) {
  const [pdf, setPdf] = useState<PDFDocumentProxy>()
  const [page, setPage] = useState(1)
  const [zoom, setZoom] = useState(100)
  const [width, setWidth] = useState(0)
  const [rendered, setRendered] = useState("")
  const [loadFailed, setLoadFailed] = useState(false)
  const [renderFailed, setRenderFailed] = useState("")
  const container = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const pageKey = `${page}/${zoom}/${width}`
  const ready = rendered === pageKey
  const failed = loadFailed || renderFailed === pageKey

  useEffect(() => {
    const element = container.current
    if (!element) return
    const measure = new ResizeObserver(([entry]) => {
      setWidth(Math.max(0, Math.floor(entry.contentRect.width) - 24))
    })
    measure.observe(element)
    return () => measure.disconnect()
  }, [])

  useEffect(() => {
    let active = true
    let task: PDFDocumentLoadingTask | undefined

    async function load() {
      try {
        const { getDocument, GlobalWorkerOptions } = await import("pdfjs-dist")
        if (!active) return
        GlobalWorkerOptions.workerSrc = new URL(
          "pdfjs-dist/build/pdf.worker.min.mjs",
          import.meta.url
        ).toString()
        task = getDocument({ url: src, useWasm: false })
        const loaded = await task.promise
        if (active) setPdf(loaded)
      } catch {
        if (active) setLoadFailed(true)
      }
    }
    void load()
    return () => {
      active = false
      void task?.destroy().catch(() => {})
    }
  }, [src])

  useEffect(() => {
    const element = canvas.current
    if (!pdf || !width || !element) return
    let active = true
    let task: RenderTask | undefined

    async function render() {
      if (!pdf || !element) return
      try {
        const sheet = await pdf.getPage(page)
        if (!active) return
        const base = sheet.getViewport({ scale: 1 })
        const viewport = sheet.getViewport({
          scale: ((width / base.width) * zoom) / 100,
        })
        const pixels = Math.min(window.devicePixelRatio || 1, 2)
        element.width = Math.ceil(viewport.width * pixels)
        element.height = Math.ceil(viewport.height * pixels)
        element.style.width = `${viewport.width}px`
        element.style.height = `${viewport.height}px`
        task = sheet.render({
          canvas: element,
          viewport,
          transform: pixels === 1 ? undefined : [pixels, 0, 0, pixels, 0, 0],
        })
        await task.promise
        if (active) {
          setRendered(pageKey)
          setRenderFailed("")
        }
      } catch {
        if (active) setRenderFailed(pageKey)
      }
    }
    void render()
    return () => {
      active = false
      task?.cancel()
    }
  }, [pdf, page, width, zoom, pageKey])

  function changePage(next: number) {
    container.current?.scrollTo({ top: 0, left: 0 })
    setPage(next)
  }

  return (
    <div
      className="overflow-hidden rounded-xl border bg-card"
      data-document-preview="pdf"
    >
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b px-3 py-2.5">
        <div className="flex min-w-0 items-center gap-2">
          <FileTextIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
          <span className="truncate text-sm font-medium">{title}</span>
          {badge && <Badge variant="secondary">{badge}</Badge>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {pdf && (
            <>
              <ButtonGroup aria-label="PDF-Seiten">
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="Vorherige Seite"
                  disabled={page <= 1}
                  onClick={() => changePage(page - 1)}
                >
                  <ChevronLeftIcon aria-hidden />
                </Button>
                <span
                  className="self-center px-2 text-xs whitespace-nowrap tabular-nums"
                  aria-live="polite"
                >
                  {page} / {pdf.numPages}
                </span>
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="Nächste Seite"
                  disabled={page >= pdf.numPages}
                  onClick={() => changePage(page + 1)}
                >
                  <ChevronRightIcon aria-hidden />
                </Button>
              </ButtonGroup>
              <ButtonGroup aria-label="PDF-Zoom">
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="Verkleinern"
                  disabled={zoom <= 75}
                  onClick={() => setZoom(zoom - 25)}
                >
                  <MinusIcon aria-hidden />
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  aria-label="An Breite anpassen"
                  title="An Breite anpassen"
                  onClick={() => setZoom(100)}
                >
                  {zoom} %
                </Button>
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="Vergrößern"
                  disabled={zoom >= 200}
                  onClick={() => setZoom(zoom + 25)}
                >
                  <PlusIcon aria-hidden />
                </Button>
              </ButtonGroup>
            </>
          )}
          {downloadHref && (
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label="PDF herunterladen"
              title="PDF herunterladen"
              nativeButton={false}
              render={<a href={downloadHref} download />}
            >
              <DownloadIcon aria-hidden />
            </Button>
          )}
        </div>
      </div>
      <div
        ref={container}
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- Scrollbereich muss per Tastatur erreichbar sein
        tabIndex={0}
        aria-label="PDF-Vorschau"
        aria-busy={!ready && !failed}
        className={`relative [scrollbar-gutter:stable] overflow-auto bg-muted/60 ${heightClass}`}
      >
        <div
          className={`flex min-h-full w-max min-w-full justify-center p-3 ${ready && !failed ? "" : "invisible absolute top-0 left-0"}`}
        >
          <canvas
            ref={canvas}
            role="img"
            aria-label={`${title}, Seite ${page}`}
            className="h-auto shrink-0 self-start bg-white shadow-sm"
          />
        </div>
        {failed ? (
          <p
            role="alert"
            className="px-4 py-12 text-center text-sm text-muted-foreground"
          >
            Die PDF-Vorschau konnte nicht geladen werden.
          </p>
        ) : (
          !ready && (
            <p
              role="status"
              className="px-4 py-12 text-center text-sm text-muted-foreground"
            >
              Vorschau wird geladen …
            </p>
          )
        )}
      </div>
    </div>
  )
}
