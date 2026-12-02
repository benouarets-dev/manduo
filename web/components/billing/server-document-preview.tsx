"use client"

import * as React from "react"

import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import {
  previewDocument,
  type PreviewTarget,
} from "@/components/billing/preview-actions"
import { Spinner } from "@/components/ui/spinner"

/** Fingerabdruck der Formulardaten; Dateien zählen nur mit Name und Größe. */
function fingerprint(form: HTMLFormElement) {
  const entries: [string, string][] = []
  for (const [key, value] of new FormData(form)) {
    if (key === "idempotencyKey" || key.startsWith("$ACTION")) continue
    entries.push([
      key,
      typeof value === "string" ? value : `${value.name}:${value.size}`,
    ])
  }
  return JSON.stringify(entries)
}

/**
 * Vorschau beim Erstellen, gerendert vom selben Renderer wie der Export: Das Formular läuft
 * durch die Speicher-Aktion im Vorschaumodus, die API liefert das PDF und speichert nichts.
 */
export function ServerDocumentPreview({
  formId,
  target,
  title,
  heightClass = "h-[calc(100vh-180px)] min-h-[520px]",
}: {
  formId: string
  target: PreviewTarget
  title: string
  heightClass?: string
}) {
  const [pdfUrl, setPdfUrl] = React.useState<string | null>(null)
  const [error, setError] = React.useState("")
  const [loading, setLoading] = React.useState(false)
  const targetKey = JSON.stringify(target)

  React.useEffect(() => {
    let last = ""
    let timer: ReturnType<typeof setTimeout> | undefined
    let request = 0
    let url: string | null = null
    let active = true

    async function render(form: HTMLFormElement, key: string) {
      const id = ++request
      setLoading(true)
      const res = await previewDocument(
        JSON.parse(key.split("\u0000")[0]) as PreviewTarget,
        new FormData(form)
      ).catch(() => ({
        pdf: undefined,
        error: "Die Vorschau ist gerade nicht erreichbar.",
      }))
      if (!active || id !== request) return
      setLoading(false)
      if (res.pdf) {
        const bytes = Uint8Array.from(atob(res.pdf), (c) => c.charCodeAt(0))
        const next = URL.createObjectURL(
          new Blob([bytes], { type: "application/pdf" })
        )
        if (url) URL.revokeObjectURL(url)
        url = next
        setPdfUrl(next)
        setError("")
      } else {
        setError(res.error ?? "Die Vorschau ist noch nicht verfügbar.")
      }
    }

    // Formulare setzen viele Werte über versteckte Felder; deshalb wird der Inhalt regelmäßig
    // verglichen und erst nach einer kurzen Ruhepause neu gerendert.
    const poll = setInterval(() => {
      const form = document.getElementById(formId)
      if (!(form instanceof HTMLFormElement)) return
      const key = `${targetKey}\u0000${fingerprint(form)}`
      if (key === last) return
      last = key
      if (timer) clearTimeout(timer)
      timer = setTimeout(() => void render(form, key), 700)
    }, 400)

    return () => {
      active = false
      clearInterval(poll)
      if (timer) clearTimeout(timer)
      if (url) URL.revokeObjectURL(url)
    }
  }, [formId, targetKey])

  return (
    <div className="relative flex flex-col gap-2">
      {pdfUrl ? (
        <PdfDocumentViewer
          src={pdfUrl}
          title={title}
          badge={loading ? "Wird aktualisiert …" : "Vorschau"}
          showDownload={false}
          heightClass={heightClass}
        />
      ) : (
        <div
          className={`flex items-center justify-center rounded-xl border bg-muted/40 text-sm text-muted-foreground ${heightClass}`}
        >
          {loading ? (
            <span className="flex items-center gap-2">
              <Spinner />
              Vorschau wird erstellt …
            </span>
          ) : (
            error || "Vorschau wird vorbereitet …"
          )}
        </div>
      )}
      {pdfUrl && error && (
        <p role="status" className="text-xs text-muted-foreground">
          Vorschau nicht aktualisiert: {error}
        </p>
      )}
    </div>
  )
}
