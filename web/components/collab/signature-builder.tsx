"use client"

import { RequiredMark } from "@/components/required-mark"
import {
  CheckIcon,
  ChevronDownIcon,
  PencilIcon,
  PlusIcon,
  XIcon,
} from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import type { SignatureField } from "@/lib/api"
import { cn, scrollBehavior } from "@/lib/utils"

import {
  type Area,
  clamp,
  DEFAULT_ROLES,
  DRAG_TYPE,
  type FieldType,
  hasAreas,
  hasOptions,
  meta,
  newId,
  OPTION_GAP,
  OPTION_H,
  OPTION_W,
  ROLE_COLORS,
  round2,
  withBox,
} from "./signature-builder-model"
import {
  FieldPalette,
  FieldSettings,
  PageThumbnails,
} from "./signature-builder-panels"
import { useEditor } from "./signature-editor"
import { PdfPage, usePdf, useWidth } from "./signature-pdf"

export { SignatureEditorProvider, useSignatureFields } from "./signature-editor"

export function SignatureBuilder({ readOnly }: { readOnly?: boolean }) {
  const { documentId, fields, setFields, setDirty } = useEditor()
  const { pdf, failed } = usePdf(
    `/documents/${encodeURIComponent(documentId)}/pdf`
  )
  const [roles, setRoles] = React.useState(() =>
    fields.length > 0 ? [...new Set(fields.map((f) => f.role))] : DEFAULT_ROLES
  )
  const [role, setRole] = React.useState(
    () => fields[0]?.role ?? DEFAULT_ROLES[0]
  )
  const [roleEdit, setRoleEdit] = React.useState<{
    mode: "add" | "rename"
    value: string
  } | null>(null)
  const [selectedId, setSelectedId] = React.useState<string | null>(null)
  const [placing, setPlacing] = React.useState<FieldType | null>(null)
  const [currentPage, setCurrentPage] = React.useState(1)
  const [ratio, setRatio] = React.useState(297 / 210)
  const [pagesRef, pageWidth] = useWidth<HTMLDivElement>()
  const idPrefix = React.useId()
  const pageId = (page: number) => `${idPrefix}-page-${page}`
  const [drag, setDrag] = React.useState<{
    id: string
    mode: "move" | "resize"
    /** Index der Option bei Radio und Mehrfach, sonst das ganze Feld. */
    option: number | null
    rect: DOMRect
    x: number
    y: number
    orig: Area
  } | null>(null)

  const pages = pdf?.numPages ?? 0
  const colorOf = (name: string) =>
    ROLE_COLORS[Math.max(0, roles.indexOf(name)) % ROLE_COLORS.length]
  const roleFields = fields.filter((f) => f.role === role)

  // Aktuelle Seite für die Miniaturen hervorheben.
  React.useEffect(() => {
    if (!pages) return
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => b.intersectionRatio - a.intersectionRatio)[0]
        if (visible)
          setCurrentPage(Number(visible.target.getAttribute("data-page")))
      },
      { threshold: [0.25, 0.5, 0.75] }
    )
    for (const element of pagesRef.current?.querySelectorAll("[data-page]") ??
      [])
      observer.observe(element)
    return () => observer.disconnect()
  }, [pages, pagesRef])

  function change(next: (prev: SignatureField[]) => SignatureField[]) {
    setFields(next)
    setDirty(true)
  }

  function update(id: string, patch: Partial<SignatureField>) {
    change((prev) => prev.map((f) => (f.id === id ? { ...f, ...patch } : f)))
  }

  function add(type: FieldType, page: number, xPct: number, yPct: number) {
    const m = meta(type)
    const count = fields.filter((f) => f.type === type).length + 1
    let field: SignatureField = {
      id: newId(),
      type,
      label: count > 1 ? `${m.label} ${count}` : m.label,
      role,
      page,
      xPct: round2(clamp(xPct - m.w / 2, 0, 100 - m.w)),
      yPct: round2(clamp(yPct - m.h / 2, 0, 100 - m.h)),
      wPct: m.w,
      hPct: m.h,
      required: type !== "checkbox",
      ...(hasOptions(type) ? { options: ["Option 1", "Option 2"] } : {}),
    }
    if (hasAreas(type)) {
      field = withBox({
        ...field,
        optionAreas: [0, 1].map((i) => ({
          page,
          xPct: round2(clamp(xPct - OPTION_W / 2, 0, 98)),
          yPct: round2(
            clamp(yPct - OPTION_H / 2 + i * (OPTION_H + OPTION_GAP), 0, 98)
          ),
          wPct: OPTION_W,
          hPct: OPTION_H,
        })),
      })
    }
    change((prev) => [...prev, field])
    setSelectedId(field.id)
    setPlacing(null)
  }

  function updateArea(id: string, option: number, patch: Partial<Area>) {
    change((prev) =>
      prev.map((f) =>
        f.id === id
          ? withBox({
              ...f,
              optionAreas: f.optionAreas?.map((a, i) =>
                i === option ? { ...a, ...patch } : a
              ),
            })
          : f
      )
    )
  }

  function setOption(field: SignatureField, option: number, value: string) {
    update(field.id, {
      options: (field.options ?? []).map((o, i) => (i === option ? value : o)),
    })
  }

  function addOption(field: SignatureField) {
    const options = [
      ...(field.options ?? []),
      `Option ${(field.options?.length ?? 0) + 1}`,
    ]
    const last = field.optionAreas?.at(-1)
    change((prev) =>
      prev.map((f) =>
        f.id !== field.id
          ? f
          : withBox({
              ...f,
              options,
              ...(last && {
                optionAreas: [
                  ...(f.optionAreas ?? []),
                  {
                    ...last,
                    yPct: round2(
                      clamp(
                        last.yPct + last.hPct + OPTION_GAP,
                        0,
                        98 - last.hPct
                      )
                    ),
                  },
                ],
              }),
            })
      )
    )
  }

  function removeOption(field: SignatureField, option: number) {
    change((prev) =>
      prev.map((f) =>
        f.id !== field.id
          ? f
          : withBox({
              ...f,
              options: f.options?.filter((_, i) => i !== option),
              optionAreas: f.optionAreas?.filter((_, i) => i !== option),
            })
      )
    )
  }

  function remove(id: string) {
    change((prev) => prev.filter((f) => f.id !== id))
    if (selectedId === id) setSelectedId(null)
  }

  function position(e: React.MouseEvent<HTMLElement>) {
    const rect = e.currentTarget.getBoundingClientRect()
    return {
      x: ((e.clientX - rect.left) / rect.width) * 100,
      y: ((e.clientY - rect.top) / rect.height) * 100,
    }
  }

  function scrollTo(page: number) {
    document
      .getElementById(pageId(page))
      ?.scrollIntoView({ behavior: scrollBehavior(), block: "start" })
  }

  function startDrag(
    e: React.PointerEvent,
    field: SignatureField,
    mode: "move" | "resize",
    option: number | null = null
  ) {
    if (readOnly) return
    e.stopPropagation()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    setSelectedId(field.id)
    setRole(field.role)
    setDrag({
      id: field.id,
      mode,
      rect: (e.currentTarget as HTMLElement)
        .closest("[data-page]")!
        .getBoundingClientRect(),
      x: e.clientX,
      y: e.clientY,
      option,
      orig: (option !== null && field.optionAreas?.[option]) || field,
    })
  }

  function onDrag(e: React.PointerEvent) {
    const d = drag
    if (!d) return
    const dx = ((e.clientX - d.x) / d.rect.width) * 100
    const dy = ((e.clientY - d.y) / d.rect.height) * 100
    const o = d.orig
    const small = d.option !== null
    const patch =
      d.mode === "move"
        ? {
            xPct: round2(clamp(o.xPct + dx, 0, 98)),
            yPct: round2(clamp(o.yPct + dy, 0, 98)),
          }
        : {
            wPct: round2(clamp(o.wPct + dx, small ? 1.5 : 3, 100 - o.xPct)),
            hPct: round2(clamp(o.hPct + dy, small ? 1.2 : 2, 100 - o.yPct)),
          }
    if (d.option === null) update(d.id, patch)
    else updateArea(d.id, d.option, patch)
  }

  function saveRole() {
    const name = roleEdit?.value.trim()
    const mode = roleEdit?.mode
    setRoleEdit(null)
    if (!name || name === role) return
    if (roles.includes(name)) {
      toast.error(`Die Rolle „${name}“ gibt es schon.`)
      return
    }
    if (mode === "rename") {
      const from = role
      setRoles((prev) => prev.map((r) => (r === from ? name : r)))
      if (fields.some((f) => f.role === from))
        change((prev) =>
          prev.map((f) => (f.role === from ? { ...f, role: name } : f))
        )
    } else {
      setRoles((prev) => [...prev, name])
    }
    setRole(name)
  }

  return (
    <section className="lg:-my-8">
      {failed ? (
        <p className="p-6 text-sm text-muted-foreground">
          Das PDF konnte nicht geladen werden.
        </p>
      ) : (
        <div className="grid lg:h-[calc(100dvh-9.25rem)] lg:min-h-[36rem] lg:grid-cols-[9rem_minmax(0,1fr)_19rem]">
          {/* Seitenminiaturen */}
          <PageThumbnails
            pdf={pdf}
            pages={pages}
            fields={fields}
            currentPage={currentPage}
            ratio={ratio}
            onSelectPage={scrollTo}
          />

          {/* Seiten mit Feldern */}
          <div
            className="[scrollbar-gutter:stable_both-edges] overflow-y-auto bg-muted/40 p-4 sm:p-6"
            onPointerMove={onDrag}
            onPointerUp={() => setDrag(null)}
          >
            <div
              ref={pagesRef}
              className="mx-auto flex max-w-[52rem] flex-col gap-6"
            >
              {!pdf && <Skeleton className="aspect-[210/297] w-full" />}
              {pdf &&
                Array.from({ length: pages }, (_, i) => i + 1).map((page) => (
                  // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Platzieren per Klick; Tastatur nutzt die Feldliste
                  <div
                    key={page}
                    data-page={page}
                    id={pageId(page)}
                    className={cn(
                      "relative scroll-mt-4 bg-white shadow-sm ring-1 ring-foreground/10 select-none",
                      placing && "cursor-crosshair"
                    )}
                    style={{ aspectRatio: `1 / ${ratio}` }}
                    onClick={(e) => {
                      if (!placing || readOnly) return
                      const { x, y } = position(e)
                      add(placing, page, x, y)
                    }}
                    onDragOver={(e) => {
                      if (!readOnly && e.dataTransfer.types.includes(DRAG_TYPE))
                        e.preventDefault()
                    }}
                    onDrop={(e) => {
                      const type = e.dataTransfer.getData(
                        DRAG_TYPE
                      ) as FieldType
                      if (!type || readOnly) return
                      e.preventDefault()
                      const { x, y } = position(e)
                      add(type, page, x, y)
                    }}
                  >
                    <PdfPage
                      pdf={pdf}
                      page={page}
                      width={pageWidth}
                      onRatio={page === 1 ? setRatio : undefined}
                    />
                    {fields
                      .flatMap((field) =>
                        hasAreas(field.type) && field.optionAreas?.length
                          ? field.optionAreas.map((area, option) => ({
                              field,
                              area,
                              option: option as number | null,
                            }))
                          : [{ field, area: field as Area, option: null }]
                      )
                      .filter(({ area }) => area.page === page)
                      .map(({ field, area, option }) => {
                        const m = meta(field.type)
                        const Icon = m.icon
                        const selected = field.id === selectedId
                        const withTag = option === null || option === 0
                        return (
                          <div
                            key={`${field.id}-${option ?? "feld"}`}
                            role="button"
                            tabIndex={0}
                            aria-label={
                              option === null
                                ? `${field.label} (${field.role})`
                                : `${field.label}: ${field.options?.[option] ?? ""} (${field.role})`
                            }
                            title={
                              option === null
                                ? undefined
                                : field.options?.[option]
                            }
                            onClick={(e) => {
                              e.stopPropagation()
                              setSelectedId(field.id)
                              setRole(field.role)
                            }}
                            onKeyDown={(e) => {
                              if (
                                !readOnly &&
                                (e.key === "Delete" || e.key === "Backspace")
                              )
                                remove(field.id)
                            }}
                            onPointerDown={(e) =>
                              startDrag(e, field, "move", option)
                            }
                            style={{
                              left: `${area.xPct}%`,
                              top: `${area.yPct}%`,
                              width: `${area.wPct}%`,
                              height: `${area.hPct}%`,
                            }}
                            className={cn(
                              "group/field absolute rounded-[3px] border select-none",
                              colorOf(field.role).field,
                              selected
                                ? "z-20 border-solid shadow-md"
                                : "z-10 border-dashed hover:border-solid hover:shadow-sm",
                              readOnly ? "cursor-default" : "cursor-move"
                            )}
                          >
                            <span
                              className={cn(
                                "flex size-full items-center justify-center gap-1 overflow-hidden text-xs leading-none font-medium",
                                option === null && "px-1"
                              )}
                            >
                              <Icon aria-hidden className="size-3.5 shrink-0" />
                              {option === null && field.wPct >= 8 && (
                                <span className="truncate">
                                  {field.autoDate
                                    ? "Unterschriftsdatum"
                                    : field.label}
                                  {field.required && !field.autoDate && " *"}
                                </span>
                              )}
                            </span>
                            {/* Etikett über dem Feld: Partei und Typ, beim Auswählen mit Entfernen. */}
                            {withTag && (
                              <span
                                className={cn(
                                  "absolute bottom-full left-[-1px] mb-1 flex max-w-[16rem] items-center gap-1 rounded-[3px] py-0.5 pr-0.5 pl-1.5 text-[10px] leading-4 font-medium whitespace-nowrap text-white shadow-sm",
                                  colorOf(field.role).tag,
                                  selected
                                    ? "flex"
                                    : "hidden group-hover/field:flex"
                                )}
                              >
                                <span className="truncate">
                                  {field.role} ·{" "}
                                  {option === null ? m.label : field.label}
                                </span>
                                {selected && !readOnly && (
                                  <button
                                    type="button"
                                    aria-label={`${field.label} entfernen`}
                                    onPointerDown={(e) => e.stopPropagation()}
                                    onClick={(e) => {
                                      e.stopPropagation()
                                      remove(field.id)
                                    }}
                                    className="grid size-4 place-items-center rounded-[2px] hover:bg-white/25"
                                  >
                                    <XIcon className="size-3" />
                                  </button>
                                )}
                              </span>
                            )}
                            {selected && !readOnly && (
                              <span
                                aria-hidden
                                onPointerDown={(e) =>
                                  startDrag(e, field, "resize", option)
                                }
                                className={cn(
                                  "absolute right-0 bottom-0 size-2.5 translate-x-1/2 translate-y-1/2 cursor-nwse-resize rounded-[2px] border-2 border-white shadow-sm",
                                  colorOf(field.role).tag
                                )}
                              />
                            )}
                          </div>
                        )
                      })}
                  </div>
                ))}
            </div>
          </div>

          {/* Rolle, Felder der Rolle, Palette */}
          <aside className="flex flex-col gap-3 overflow-y-auto border-t p-3 lg:border-t-0 lg:border-l lg:pt-6">
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    variant="outline"
                    className="w-full justify-between"
                  />
                }
              >
                <span className="flex min-w-0 items-center gap-2">
                  <span
                    className={cn(
                      "size-2.5 shrink-0 rounded-full",
                      colorOf(role).dot
                    )}
                  />
                  <span className="truncate">{role}</span>
                </span>
                <ChevronDownIcon aria-hidden />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="min-w-56">
                {roles.map((name) => (
                  <DropdownMenuItem key={name} onClick={() => setRole(name)}>
                    <span
                      className={cn("size-2.5 rounded-full", colorOf(name).dot)}
                    />
                    {name}
                    <span className="ml-auto text-xs text-muted-foreground">
                      {fields.filter((f) => f.role === name).length}
                    </span>
                  </DropdownMenuItem>
                ))}
                {!readOnly && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      onClick={() =>
                        setRoleEdit({ mode: "rename", value: role })
                      }
                    >
                      <PencilIcon aria-hidden />„{role}“ umbenennen
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onClick={() =>
                        setRoleEdit({
                          mode: "add",
                          value: `Partei ${roles.length + 1}`,
                        })
                      }
                    >
                      <PlusIcon aria-hidden />
                      Partei hinzufügen
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
            {roleEdit && (
              <form
                className="flex gap-1"
                onSubmit={(e) => {
                  e.preventDefault()
                  saveRole()
                }}
              >
                <Input
                  autoFocus
                  aria-label={
                    roleEdit.mode === "rename"
                      ? "Neuer Name"
                      : "Name der Partei"
                  }
                  value={roleEdit.value}
                  maxLength={60}
                  placeholder="z. B. Kunde, Bürge"
                  onFocus={(e) => e.currentTarget.select()}
                  onKeyDown={(e) => e.key === "Escape" && setRoleEdit(null)}
                  onChange={(e) =>
                    setRoleEdit({ ...roleEdit, value: e.target.value })
                  }
                />
                <Button
                  type="submit"
                  size="icon"
                  aria-label={
                    roleEdit.mode === "rename" ? "Umbenennen" : "Hinzufügen"
                  }
                >
                  <CheckIcon aria-hidden />
                </Button>
              </form>
            )}

            <ul className="flex flex-col gap-1.5">
              {roleFields.length === 0 && (
                <li className="rounded-lg border border-dashed px-3 py-4 text-center text-xs text-muted-foreground">
                  Noch keine Felder für „{role}“.
                </li>
              )}
              {roleFields.map((field) => {
                const Icon = meta(field.type).icon
                const selected = field.id === selectedId
                return (
                  <li
                    key={field.id}
                    className={cn(
                      "rounded-lg border bg-card transition-colors",
                      selected
                        ? "border-foreground/20 shadow-xs"
                        : "hover:bg-muted/40"
                    )}
                  >
                    <div className="flex items-center gap-2 px-3 py-2">
                      <Icon
                        aria-hidden
                        className="size-4 shrink-0 text-muted-foreground"
                      />
                      <button
                        type="button"
                        className="min-w-0 flex-1 truncate text-left text-sm"
                        onClick={() => {
                          setSelectedId(field.id)
                          scrollTo(field.page)
                        }}
                      >
                        {field.label}
                        {field.required && <RequiredMark />}
                      </button>
                      <span className="text-xs text-muted-foreground tabular-nums">
                        S. {field.page}
                      </span>
                    </div>
                    {selected && !readOnly && (
                      <FieldSettings
                        field={field}
                        roles={roles}
                        colorOf={colorOf}
                        update={update}
                        setRole={setRole}
                        setOption={setOption}
                        addOption={addOption}
                        removeOption={removeOption}
                      />
                    )}
                  </li>
                )
              })}
            </ul>

            {!readOnly && (
              <FieldPalette placing={placing} onPlacingChange={setPlacing} />
            )}
            {placing && (
              <p className="text-xs text-muted-foreground">
                Auf die Seite klicken, um „{meta(placing).label}“ für {role} zu
                platzieren.
              </p>
            )}
          </aside>
        </div>
      )}
    </section>
  )
}
