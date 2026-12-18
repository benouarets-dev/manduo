"use client"

import {
  FileIcon,
  FileTextIcon,
  PlusIcon,
  UploadCloudIcon,
  XIcon,
} from "lucide-react"
import * as React from "react"

import { useFormState } from "@/components/action-form"
import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentGroup,
  AttachmentMedia,
  AttachmentTitle,
  AttachmentTrigger,
} from "@/components/ui/attachment"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { formatSize } from "@/lib/size"
import { cn } from "@/lib/utils"

const maxBytes = 25 * 1024 * 1024
const maxChatFiles = 10
const imageExtensions = /\.(avif|bmp|gif|jpe?g|png|svg|webp)$/i

type PreviewKind = "image" | "pdf" | null

function detectPreviewKind(file: File): PreviewKind {
  const mime = file.type.toLowerCase()
  const name = file.name.toLowerCase()
  if (mime.startsWith("image/") || imageExtensions.test(name)) return "image"
  if (mime === "application/pdf" || name.endsWith(".pdf")) return "pdf"
  return null
}

function matchesAccept(file: File, accept?: string) {
  if (!accept) return true
  const name = file.name.toLowerCase()
  const mime = file.type.toLowerCase()
  return accept.split(",").some((value) => {
    const type = value.trim().toLowerCase()
    if (!type) return false
    if (type.startsWith(".")) return name.endsWith(type)
    if (type.endsWith("/*")) return mime.startsWith(type.slice(0, -1))
    return mime === type
  })
}

function selectionError(files: FileList, accept?: string) {
  if (files.length !== 1) return "Bitte wähle genau eine Datei aus."
  const file = files[0]
  if (file.size === 0) return "Die Datei ist leer."
  if (file.size > maxBytes) return "Die Datei ist größer als 25 MB."
  if (!matchesAccept(file, accept))
    return "Dieser Dateityp ist hier nicht vorgesehen."
  return ""
}

function useFileSelection(accept?: string) {
  const { errors } = useFormState()
  const id = React.useId()
  const input = React.useRef<HTMLInputElement>(null)
  const dragDepth = React.useRef(0)
  const [dragging, setDragging] = React.useState(false)
  const [selected, setSelected] = React.useState<File | null>(null)
  const [previewUrl, setPreviewUrl] = React.useState<string | null>(null)
  const [localError, setLocalError] = React.useState("")
  const previewUrlRef = React.useRef<string | null>(null)
  const error = localError || errors?.file

  const replacePreviewUrl = React.useCallback((next: string | null) => {
    if (previewUrlRef.current) URL.revokeObjectURL(previewUrlRef.current)
    previewUrlRef.current = next
    setPreviewUrl(next)
  }, [])

  React.useEffect(() => {
    return () => {
      if (previewUrlRef.current) {
        URL.revokeObjectURL(previewUrlRef.current)
        previewUrlRef.current = null
      }
    }
  }, [])

  const clear = React.useCallback(() => {
    if (input.current) {
      input.current.value = ""
      input.current.setCustomValidity("")
    }
    dragDepth.current = 0
    setDragging(false)
    setSelected(null)
    replacePreviewUrl(null)
    setLocalError("")
  }, [replacePreviewUrl])

  React.useEffect(() => {
    const form = input.current?.form
    function reset(event: Event) {
      if (!event.defaultPrevented) clear()
    }
    form?.addEventListener("reset", reset)
    return () => form?.removeEventListener("reset", reset)
  }, [clear])

  function select(files: FileList, dropped = false) {
    const field = input.current
    if (!field) return
    const invalid = selectionError(files, accept)
    if (invalid) field.value = ""
    else if (dropped) field.files = files
    field.setCustomValidity(invalid)
    const file = invalid ? null : files[0]
    setSelected(file)
    replacePreviewUrl(
      file && detectPreviewKind(file) ? URL.createObjectURL(file) : null
    )
    setLocalError(invalid)
  }

  function drop(event: React.DragEvent<HTMLDivElement>) {
    if (!event.dataTransfer.types.includes("Files")) return
    event.preventDefault()
    dragDepth.current = 0
    setDragging(false)
    select(event.dataTransfer.files, true)
    input.current?.focus()
  }

  const dropProps = {
    onDragEnter(event: React.DragEvent<HTMLDivElement>) {
      if (!event.dataTransfer.types.includes("Files")) return
      event.preventDefault()
      dragDepth.current++
      setDragging(true)
    },
    onDragLeave() {
      dragDepth.current = Math.max(0, dragDepth.current - 1)
      if (!dragDepth.current) setDragging(false)
    },
    onDragOver(event: React.DragEvent<HTMLDivElement>) {
      if (!event.dataTransfer.types.includes("Files")) return
      event.preventDefault()
      event.dataTransfer.dropEffect = "copy"
    },
    onDrop: drop,
  }

  function resetSelection() {
    clear()
    input.current?.focus()
  }

  return {
    id,
    error,
    localError,
    selected,
    previewUrl,
    previewKind: selected ? detectPreviewKind(selected) : null,
    dragging,
    dropProps,
    resetSelection,
    inputProps: {
      ref: input,
      id,
      name: "file",
      type: "file",
      accept,
      "aria-invalid": !!error,
      "aria-describedby": `${id}-hint${error ? ` ${id}-error` : ""}`,
      onChange(event: React.ChangeEvent<HTMLInputElement>) {
        if (event.target.files?.length) select(event.target.files)
        else clear()
      },
    },
  }
}

export function FileField({
  label = "Datei",
  hint,
  accept,
  required,
}: {
  label?: string
  hint?: string
  accept?: string
  required?: boolean
}) {
  const {
    id,
    error,
    localError,
    selected,
    dragging,
    dropProps,
    resetSelection,
    inputProps,
  } = useFileSelection(accept)

  return (
    <Field data-invalid={!!error} className="min-w-0 gap-2">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex min-w-0 items-stretch gap-2">
        <div
          data-dragging={dragging}
          className={cn(
            "relative flex min-h-16 min-w-0 flex-1 items-center gap-3 rounded-xl border border-dashed bg-muted/20 px-3.5 py-2.5 text-left transition-colors focus-within:border-primary focus-within:ring-2 focus-within:ring-primary/30 hover:border-primary hover:bg-info-tint/50 sm:px-4",
            dragging && "border-primary bg-info-tint",
            error && "border-destructive/70",
            selected && "border-solid"
          )}
          {...dropProps}
        >
          <input
            {...inputProps}
            required={required}
            className="absolute inset-0 z-10 size-full cursor-pointer opacity-0"
          />
          <span className="pointer-events-none flex size-9 shrink-0 items-center justify-center rounded-lg bg-info-tint text-info">
            {selected && !dragging ? (
              <FileIcon size={17} aria-hidden />
            ) : (
              <UploadCloudIcon size={18} aria-hidden />
            )}
          </span>
          <div className="pointer-events-none min-w-0 flex-1">
            <p className="truncate text-sm font-medium" title={selected?.name}>
              {dragging
                ? "Datei hier ablegen"
                : (selected?.name ?? "Datei hierher ziehen")}
            </p>
            <p className="text-xs text-muted-foreground">
              {selected && !dragging
                ? `${formatSize(selected.size)} · Datei ersetzen`
                : "oder Datei auswählen"}
            </p>
          </div>
          <span role="status" className="sr-only">
            {selected
              ? `Ausgewählt: ${selected.name}, ${formatSize(selected.size)}`
              : ""}
          </span>
        </div>
        {(selected || localError) && (
          <Button
            type="button"
            variant="outline"
            size="icon"
            className="self-center"
            aria-label={
              selected ? "Datei entfernen" : "Dateiauswahl zurücksetzen"
            }
            onClick={resetSelection}
          >
            <XIcon aria-hidden />
          </Button>
        )}
      </div>
      <FieldDescription id={`${id}-hint`}>
        Höchstens 25 MB.{hint && ` ${hint}`}
      </FieldDescription>
      {error && (
        <FieldError id={`${id}-error`} role="alert">
          {error}
        </FieldError>
      )}
    </Field>
  )
}

function validateFile(file: File, accept?: string) {
  if (file.size === 0) return `Die Datei „${file.name}“ ist leer.`
  if (file.size > maxBytes)
    return `Die Datei „${file.name}“ ist größer als 25 MB.`
  if (!matchesAccept(file, accept))
    return `Dieser Dateityp ist hier nicht vorgesehen („${file.name}“).`
  return ""
}

function syncInputFiles(input: HTMLInputElement, files: File[]) {
  if (files.length === 0) {
    input.value = ""
    return
  }
  const transfer = new DataTransfer()
  for (const file of files) transfer.items.add(file)
  input.files = transfer.files
}

type AttachedFile = {
  id: string
  file: File
  previewUrl: string | null
  previewKind: PreviewKind
}

function useMultiFileSelection(accept?: string) {
  const { errors } = useFormState()
  const id = React.useId()
  const input = React.useRef<HTMLInputElement>(null)
  const dragDepth = React.useRef(0)
  const nextId = React.useRef(0)
  const urlsRef = React.useRef<Set<string>>(new Set())
  const itemsRef = React.useRef<AttachedFile[]>([])
  const [dragging, setDragging] = React.useState(false)
  const [items, setItems] = React.useState<AttachedFile[]>([])
  const [localError, setLocalError] = React.useState("")
  const error = localError || errors?.file

  const revokeAll = React.useCallback(() => {
    for (const url of urlsRef.current) URL.revokeObjectURL(url)
    urlsRef.current.clear()
  }, [])

  React.useEffect(() => revokeAll, [revokeAll])

  const clear = React.useCallback(() => {
    if (input.current) {
      input.current.value = ""
      input.current.setCustomValidity("")
    }
    dragDepth.current = 0
    setDragging(false)
    revokeAll()
    itemsRef.current = []
    setItems([])
    setLocalError("")
  }, [revokeAll])

  React.useEffect(() => {
    const form = input.current?.form
    function reset(event: Event) {
      if (!event.defaultPrevented) clear()
    }
    form?.addEventListener("reset", reset)
    return () => form?.removeEventListener("reset", reset)
  }, [clear])

  function addFiles(fileList: FileList) {
    const field = input.current
    if (!field) return
    const current = itemsRef.current
    let totalBytes = current.reduce((sum, entry) => sum + entry.file.size, 0)
    const added: AttachedFile[] = []
    let firstError = ""

    for (const file of Array.from(fileList)) {
      const invalid = validateFile(file, accept)
      if (invalid) {
        if (!firstError) firstError = invalid
        continue
      }
      const duplicate = [...current, ...added].some(
        (entry) =>
          entry.file.name === file.name &&
          entry.file.size === file.size &&
          entry.file.lastModified === file.lastModified
      )
      if (duplicate) continue
      if (current.length + added.length >= maxChatFiles) {
        firstError ||= "Pro Nachricht sind höchstens 10 Anhänge erlaubt."
        break
      }
      if (totalBytes + file.size > maxBytes) {
        if (!firstError)
          firstError = "Alle Anhänge zusammen dürfen höchstens 25 MB groß sein."
        continue
      }
      totalBytes += file.size
      const previewKind = detectPreviewKind(file)
      const previewUrl = previewKind ? URL.createObjectURL(file) : null
      if (previewUrl) urlsRef.current.add(previewUrl)
      added.push({
        id: `${id}-${++nextId.current}`,
        file,
        previewUrl,
        previewKind,
      })
    }

    const next = [...current, ...added]
    itemsRef.current = next
    setItems(next)
    syncInputFiles(
      field,
      next.map((entry) => entry.file)
    )
    field.setCustomValidity(firstError)
    setLocalError(firstError)
  }

  function removeItem(itemId: string) {
    const field = input.current
    const target = itemsRef.current.find((entry) => entry.id === itemId)
    if (target?.previewUrl) {
      URL.revokeObjectURL(target.previewUrl)
      urlsRef.current.delete(target.previewUrl)
    }
    const next = itemsRef.current.filter((entry) => entry.id !== itemId)
    itemsRef.current = next
    setItems(next)
    if (field) {
      syncInputFiles(
        field,
        next.map((entry) => entry.file)
      )
      field.setCustomValidity("")
    }
    setLocalError("")
  }

  function clearError() {
    setLocalError("")
    input.current?.setCustomValidity("")
  }

  const dropProps = {
    onDragEnter(event: React.DragEvent<HTMLDivElement>) {
      if (!event.dataTransfer.types.includes("Files")) return
      event.preventDefault()
      dragDepth.current++
      setDragging(true)
    },
    onDragLeave() {
      dragDepth.current = Math.max(0, dragDepth.current - 1)
      if (!dragDepth.current) setDragging(false)
    },
    onDragOver(event: React.DragEvent<HTMLDivElement>) {
      if (!event.dataTransfer.types.includes("Files")) return
      event.preventDefault()
      event.dataTransfer.dropEffect = "copy"
    },
    onDrop(event: React.DragEvent<HTMLDivElement>) {
      if (!event.dataTransfer.types.includes("Files")) return
      event.preventDefault()
      dragDepth.current = 0
      setDragging(false)
      addFiles(event.dataTransfer.files)
      input.current?.focus()
    },
  }

  return {
    id,
    error,
    localError,
    items,
    dragging,
    dropProps,
    removeItem,
    clearError,
    inputProps: {
      ref: input,
      id,
      name: "file",
      type: "file",
      multiple: true,
      accept,
      "aria-invalid": !!error,
      "aria-describedby": `${id}-hint${error ? ` ${id}-error` : ""}`,
      onChange(event: React.ChangeEvent<HTMLInputElement>) {
        if (event.target.files?.length) addFiles(event.target.files)
      },
    },
  }
}

type CompactFileControls = {
  button: React.ReactNode
  preview: React.ReactNode
  dragging: boolean
  dropProps: ReturnType<typeof useMultiFileSelection>["dropProps"]
}

/** Kompakte Mehrfach-Dateiauswahl mit Ablagefläche um das Nachrichtenfeld. */
export function CompactFileField({
  children,
}: {
  children: (controls: CompactFileControls) => React.ReactNode
}) {
  const {
    id,
    error,
    localError,
    items,
    dragging,
    dropProps,
    removeItem,
    clearError,
    inputProps,
  } = useMultiFileSelection()
  const [activePreviewId, setActivePreviewId] = React.useState<string | null>(
    null
  )
  const activePreview =
    items.find(
      (entry) =>
        entry.id === activePreviewId && entry.previewUrl && entry.previewKind
    ) ?? null

  function handleRemove(itemId: string) {
    if (activePreviewId === itemId) setActivePreviewId(null)
    removeItem(itemId)
  }

  return children({
    dragging,
    dropProps,
    button: (
      <label
        className="relative flex size-8 items-center justify-center rounded-full border border-foreground/15 text-muted-foreground transition-colors focus-within:ring-2 focus-within:ring-ring hover:bg-foreground/5 hover:text-foreground"
        title="Dateien anhängen"
      >
        <input
          {...inputProps}
          aria-label="Dateien anhängen"
          className="absolute inset-0 size-full cursor-pointer rounded-full opacity-0"
        />
        <PlusIcon aria-hidden className="pointer-events-none size-4" />
      </label>
    ),
    preview: (
      <>
        <span id={`${id}-hint`} className="sr-only">
          Bis zu 10 Dateien mit insgesamt höchstens 25 MB.
        </span>
        {(items.length > 0 || error || dragging) && (
          <div className="min-w-0 space-y-1.5">
            {dragging && (
              <p className="rounded-xl border border-dashed border-info px-3 py-2 text-sm text-info">
                Dateien hier ablegen
              </p>
            )}
            {items.length > 0 && (
              <AttachmentGroup className="gap-2 py-0">
                {items.map((item) => {
                  const canPreview = Boolean(
                    item.previewUrl && item.previewKind
                  )
                  const removeButton = (
                    <button
                      type="button"
                      aria-label={`${item.file.name} entfernen`}
                      onClick={() => handleRemove(item.id)}
                      className="pointer-events-none absolute inset-0 z-20 flex cursor-pointer items-center justify-center rounded-lg bg-black/60 text-white opacity-0 transition-opacity group-hover/attachment:pointer-events-auto group-hover/attachment:opacity-100 hover:bg-black/75 focus-visible:pointer-events-auto focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
                    >
                      <XIcon aria-hidden className="size-4" />
                    </button>
                  )
                  return (
                    <Attachment
                      key={item.id}
                      size="default"
                      className="max-w-56 flex-nowrap sm:max-w-64"
                    >
                      {item.previewKind === "image" && item.previewUrl ? (
                        <AttachmentMedia
                          variant="image"
                          className="size-11 border border-border/50"
                        >
                          {/* eslint-disable-next-line @next/next/no-img-element */}
                          <img
                            src={item.previewUrl}
                            alt={item.file.name}
                            decoding="async"
                          />
                          {removeButton}
                        </AttachmentMedia>
                      ) : item.previewKind === "pdf" && item.previewUrl ? (
                        <AttachmentMedia
                          variant="icon"
                          className="size-11 border border-border/50 bg-background"
                        >
                          <FileTextIcon
                            aria-hidden
                            className="text-muted-foreground"
                          />
                          <iframe
                            src={`${item.previewUrl}#toolbar=0&navpanes=0&scrollbar=0&page=1&view=FitH`}
                            title={item.file.name}
                            tabIndex={-1}
                            aria-hidden
                            className="pointer-events-none absolute top-0 left-0 h-[400%] w-[400%] origin-top-left scale-25 border-0 bg-white"
                          />
                          {removeButton}
                        </AttachmentMedia>
                      ) : (
                        <AttachmentMedia variant="icon" className="size-11">
                          <FileIcon aria-hidden />
                          {removeButton}
                        </AttachmentMedia>
                      )}
                      <AttachmentContent className="pr-1.5">
                        <AttachmentTitle title={item.file.name}>
                          {item.file.name}
                        </AttachmentTitle>
                        <AttachmentDescription>
                          {item.previewKind === "pdf"
                            ? `PDF · ${formatSize(item.file.size)}`
                            : formatSize(item.file.size)}
                        </AttachmentDescription>
                      </AttachmentContent>
                      {canPreview && (
                        <AttachmentTrigger
                          className="cursor-pointer rounded-xl"
                          aria-label={`Vorschau für ${item.file.name} öffnen`}
                          onClick={() => setActivePreviewId(item.id)}
                        />
                      )}
                    </Attachment>
                  )
                })}
              </AttachmentGroup>
            )}
            {error && (
              <div className="flex items-center gap-2">
                <FieldError id={`${id}-error`} role="alert">
                  {error}
                </FieldError>
                {localError && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    aria-label="Fehlermeldung schließen"
                    onClick={clearError}
                  >
                    <XIcon aria-hidden />
                  </Button>
                )}
              </div>
            )}
          </div>
        )}
        {activePreview && activePreview.previewUrl && (
          <Dialog
            open
            onOpenChange={(open) => {
              if (!open) setActivePreviewId(null)
            }}
          >
            <DialogContent
              className={
                activePreview.previewKind === "pdf"
                  ? "w-[calc(100%-2rem)] sm:max-w-4xl"
                  : "w-[calc(100%-2rem)] sm:max-w-3xl"
              }
            >
              <DialogHeader className="min-w-0 pr-8">
                <DialogTitle className="truncate">
                  {activePreview.file.name}
                </DialogTitle>
                <DialogDescription>
                  {activePreview.previewKind === "pdf" ? "PDF · " : ""}
                  {formatSize(activePreview.file.size)}
                </DialogDescription>
              </DialogHeader>
              {activePreview.previewKind === "image" ? (
                <div className="flex max-h-[75vh] items-center justify-center overflow-hidden rounded-lg bg-muted/30">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={activePreview.previewUrl}
                    alt={activePreview.file.name}
                    className="max-h-[75vh] w-auto max-w-full object-contain"
                  />
                </div>
              ) : (
                <iframe
                  src={activePreview.previewUrl}
                  title={activePreview.file.name}
                  className="h-[75vh] w-full rounded-lg border bg-muted/20"
                />
              )}
            </DialogContent>
          </Dialog>
        )}
        <span role="status" className="sr-only">
          {items.length > 0
            ? `${items.length} ${items.length === 1 ? "Datei" : "Dateien"} ausgewählt: ${items.map((item) => item.file.name).join(", ")}`
            : ""}
        </span>
      </>
    ),
  })
}
