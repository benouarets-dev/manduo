"use client"

import type { PDFDocumentProxy } from "pdfjs-dist"
import * as React from "react"

/** Lädt das PDF einmal mit pdf.js (Seiten werden selbst gezeichnet, kein eingebetteter Viewer). */
export function usePdf(src: string) {
  const [pdf, setPdf] = React.useState<PDFDocumentProxy | null>(null)
  const [failed, setFailed] = React.useState(false)
  React.useEffect(() => {
    let active = true
    let destroy: (() => void) | undefined
    void (async () => {
      try {
        const { getDocument, GlobalWorkerOptions } = await import("pdfjs-dist")
        GlobalWorkerOptions.workerSrc = new URL(
          "pdfjs-dist/build/pdf.worker.min.mjs",
          import.meta.url
        ).toString()
        const task = getDocument({ url: src, useWasm: false })
        destroy = () => void task.destroy().catch(() => {})
        const loaded = await task.promise
        if (active) setPdf(loaded)
      } catch {
        if (active) setFailed(true)
      }
    })()
    return () => {
      active = false
      destroy?.()
    }
  }, [src])
  return { pdf, failed }
}

export function PdfPage({
  pdf,
  page,
  width,
  onRatio,
}: {
  pdf: PDFDocumentProxy
  page: number
  width: number
  onRatio?: (ratio: number) => void
}) {
  const canvas = React.useRef<HTMLCanvasElement>(null)
  React.useEffect(() => {
    const element = canvas.current
    if (!element || !width) return
    let active = true
    let cancel: (() => void) | undefined
    void (async () => {
      const sheet = await pdf.getPage(page)
      if (!active) return
      const base = sheet.getViewport({ scale: 1 })
      onRatio?.(base.height / base.width)
      const viewport = sheet.getViewport({ scale: width / base.width })
      const pixels = Math.min(window.devicePixelRatio || 1, 2)
      element.width = Math.ceil(viewport.width * pixels)
      element.height = Math.ceil(viewport.height * pixels)
      const task = sheet.render({
        canvas: element,
        viewport,
        transform: pixels === 1 ? undefined : [pixels, 0, 0, pixels, 0, 0],
      })
      cancel = () => task.cancel()
      await task.promise.catch(() => {})
    })()
    return () => {
      active = false
      cancel?.()
    }
  }, [pdf, page, width, onRatio])
  return <canvas ref={canvas} className="block h-full w-full" />
}

/** Breite eines Elements (für die Auflösung der gezeichneten Seiten). */
export function useWidth<T extends HTMLElement>() {
  const ref = React.useRef<T>(null)
  const [width, setWidth] = React.useState(0)
  React.useEffect(() => {
    const element = ref.current
    if (!element) return
    const observer = new ResizeObserver(([entry]) =>
      setWidth(Math.round(entry.contentRect.width))
    )
    observer.observe(element)
    return () => observer.disconnect()
  }, [])
  return [ref, width] as const
}
