"use client"

import {
  Building2Icon,
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  FilesIcon,
  FolderIcon,
  FolderOpenIcon,
  FolderPlusIcon,
  HardDriveIcon,
  InboxIcon,
  PaletteIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { DocumentBreadcrumb } from "@/components/collab/document-breadcrumb"
import { createDocumentFolder, deleteDocumentFolder } from "./actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { DocumentFolder } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"

type FolderNode = DocumentFolder & { children: FolderNode[] }

const EXPANDED_STORAGE_KEY = "manduo.docs.expandedFolders.v1"
const expandedListeners = new Set<() => void>()

function subscribeExpanded(listener: () => void) {
  expandedListeners.add(listener)
  const onStorage = (e: StorageEvent) => {
    if (e.key === EXPANDED_STORAGE_KEY) listener()
  }
  if (typeof window !== "undefined") {
    window.addEventListener("storage", onStorage)
  }
  return () => {
    expandedListeners.delete(listener)
    if (typeof window !== "undefined") {
      window.removeEventListener("storage", onStorage)
    }
  }
}

function getExpandedSnapshot(): string {
  if (typeof window === "undefined") return "[]"
  try {
    return window.localStorage.getItem(EXPANDED_STORAGE_KEY) ?? "[]"
  } catch {
    return "[]"
  }
}

function getServerExpandedSnapshot(): string {
  return "[]"
}

function parseExpanded(raw: string): Set<string> {
  try {
    const parsed = JSON.parse(raw)
    if (Array.isArray(parsed)) {
      return new Set(
        parsed
          .filter((item): item is string => typeof item === "string")
          .map((item) => item.toLowerCase())
      )
    }
  } catch {
    // ungültiger Speicherwert wird ignoriert
  }
  return new Set<string>()
}

function writeExpanded(next: Set<string>) {
  if (typeof window === "undefined") return
  try {
    window.localStorage.setItem(
      EXPANDED_STORAGE_KEY,
      JSON.stringify(Array.from(next))
    )
  } catch {
    // Speicherlimit oder privater Modus
  }
  for (const listener of expandedListeners) listener()
}

function persistExpandedPath(path: string) {
  if (!path) return
  const next = parseExpanded(getExpandedSnapshot())
  const parts = path.split("/").filter(Boolean)
  let changed = false
  for (let i = 1; i <= parts.length; i++) {
    const key = parts.slice(0, i).join("/").toLowerCase()
    if (!next.has(key)) {
      next.add(key)
      changed = true
    }
  }
  if (changed) writeExpanded(next)
}

function buildTree(folders: DocumentFolder[]): FolderNode[] {
  const map = new Map<string, FolderNode>()
  for (const f of folders) {
    map.set(f.path.toLowerCase(), { ...f, children: [] })
  }
  const roots: FolderNode[] = []
  for (const node of map.values()) {
    if (node.parentPath) {
      const parent = map.get(node.parentPath.toLowerCase())
      if (parent) {
        parent.children.push(node)
        continue
      }
    }
    roots.push(node)
  }
  const sortNodes = (list: FolderNode[]) => {
    list.sort((a, b) => a.name.localeCompare(b.name, "de"))
    for (const n of list) sortNodes(n.children)
  }
  sortNodes(roots)
  return roots
}

/**
 * Explorer-Ordnerauswahl für Upload- & Bearbeiten-Dialoge (ersetzt das reine Freitextfeld).
 */
export function FolderPickerField({
  folders = [],
  defaultValue = "",
  label = "Ordner",
  onValueChange,
}: {
  folders?: DocumentFolder[]
  defaultValue?: string
  label?: string
  onValueChange?: (folder: string) => void
}) {
  const [selected, setSelected] = React.useState(defaultValue)
  const [creatingNew, setCreatingNew] = React.useState(false)
  const [customPath, setCustomPath] = React.useState("")

  const hasExact =
    selected === "" ||
    folders.some((f) => f.path.toLowerCase() === selected.toLowerCase())

  const effectiveFolder = creatingNew ? customPath.trim() : selected

  const updateSelected = (next: string) => {
    setSelected(next)
    onValueChange?.(next)
  }

  const updateCustom = (next: string) => {
    setCustomPath(next)
    onValueChange?.(next.trim())
  }

  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-sm font-medium">{label}</label>
      <input type="hidden" name="folder" value={effectiveFolder} />
      {!creatingNew ? (
        <div className="flex items-center gap-2">
          <OptionSelect
            aria-label={label}
            value={selected}
            onValueChange={(value) => {
              if (value === "__new__") {
                const nextCustom = selected ? `${selected}/` : ""
                setCreatingNew(true)
                setCustomPath(nextCustom)
                onValueChange?.(nextCustom.trim())
              } else {
                updateSelected(value)
              }
            }}
            className="w-full"
          >
            <option value="">Stammverzeichnis (kein Ordner)</option>
            {!hasExact && selected && (
              <option value={selected}>{selected}</option>
            )}
            {folders.map((f) => {
              const depth = f.path.split("/").length - 1
              const indent =
                depth > 0 ? `${"\u00A0\u00A0".repeat(depth)}└ ` : ""
              return (
                <option key={f.path} value={f.path}>
                  {indent}
                  {f.name}
                </option>
              )
            })}
            <option value="__new__">+ Neuen Ordner erstellen …</option>
          </OptionSelect>
        </div>
      ) : (
        <div className="flex flex-col gap-1.5">
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={customPath}
              onChange={(e) => updateCustom(e.target.value)}
              placeholder="z. B. Verträge oder Verträge/2026"
              autoFocus
              className="h-9 w-full rounded-lg border bg-background px-3 text-sm outline-none focus:border-ring focus:ring-2 focus:ring-ring/20"
            />
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-9 shrink-0"
              onClick={() => {
                setCreatingNew(false)
                setCustomPath("")
                onValueChange?.(selected)
              }}
            >
              Zurück
            </Button>
          </div>
          <span className="text-xs text-muted-foreground">
            Mit „/“ legst du direkt Unterordner an, z. B. Verträge/2026.
          </span>
        </div>
      )}
    </div>
  )
}

function StoragePathTreeRows({
  nodes,
  depth,
  selectedParent,
  onSelect,
}: {
  nodes: FolderNode[]
  depth: number
  selectedParent: string
  onSelect: (path: string) => void
}) {
  return (
    <>
      {nodes.map((node) => {
        const isSelected =
          selectedParent.toLowerCase() === node.path.toLowerCase()
        return (
          <React.Fragment key={node.path}>
            <button
              type="button"
              onClick={() => onSelect(node.path)}
              className={`flex w-full items-center gap-2 rounded-md py-1.5 pr-2.5 text-left text-sm transition-colors ${
                isSelected
                  ? "bg-primary/10 font-medium text-primary"
                  : "text-foreground hover:bg-muted/70"
              }`}
              style={{ paddingLeft: `${10 + depth * 16}px` }}
            >
              {isSelected ? (
                <FolderOpenIcon className="size-4 shrink-0 text-muted-foreground" />
              ) : (
                <FolderIcon className="size-4 shrink-0 text-muted-foreground/85" />
              )}
              <span className="min-w-0 flex-1 truncate">{node.name}</span>
              {isSelected && <CheckIcon className="size-3.5 shrink-0" />}
            </button>
            {node.children.length > 0 && (
              <StoragePathTreeRows
                nodes={node.children}
                depth={depth + 1}
                selectedParent={selectedParent}
                onSelect={onSelect}
              />
            )}
          </React.Fragment>
        )
      })}
    </>
  )
}

function CreateFolderFields({
  tree,
  initialParent,
}: {
  tree: FolderNode[]
  initialParent: string
}) {
  const [selectedParent, setSelectedParent] = React.useState(initialParent)
  const [folderName, setFolderName] = React.useState("")

  const parentSegments = selectedParent
    ? selectedParent.split("/").filter(Boolean)
    : []
  const previewName = folderName.trim()

  return (
    <div className="flex flex-col gap-4">
      <input type="hidden" name="parentPath" value={selectedParent} />

      <div className="flex flex-col gap-2">
        <span className="text-sm font-medium text-foreground">
          Speicherpfad
        </span>

        {/* Anklickbare Pfad-Breadcrumb-Vorschau */}
        <div className="flex flex-wrap items-center gap-1 rounded-lg border bg-muted/30 px-3 py-2 text-xs">
          <button
            type="button"
            onClick={() => setSelectedParent("")}
            className={`rounded px-1 py-0.5 font-medium transition-colors hover:bg-muted ${
              selectedParent === ""
                ? "text-primary"
                : "text-muted-foreground hover:text-foreground"
            }`}
          >
            Dokumente
          </button>
          {parentSegments.map((seg, idx) => {
            const path = parentSegments.slice(0, idx + 1).join("/")
            const isLast = idx === parentSegments.length - 1
            return (
              <React.Fragment key={path}>
                <ChevronRightIcon className="size-3.5 text-muted-foreground" />
                <button
                  type="button"
                  onClick={() => setSelectedParent(path)}
                  className={`rounded px-1 py-0.5 font-medium transition-colors hover:bg-muted ${
                    isLast
                      ? "text-primary"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {seg}
                </button>
              </React.Fragment>
            )
          })}
          {previewName && (
            <>
              <ChevronRightIcon className="size-3.5 text-muted-foreground" />
              <span className="rounded bg-primary/10 px-1.5 py-0.5 font-medium text-primary">
                {previewName}
              </span>
            </>
          )}
        </div>

        {/* Direkt anklickbarer Ordnerbaum */}
        <div className="max-h-56 overflow-y-auto rounded-lg border bg-card p-1.5">
          <button
            type="button"
            onClick={() => setSelectedParent("")}
            className={`flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-sm transition-colors ${
              selectedParent === ""
                ? "bg-primary/10 font-medium text-primary"
                : "text-foreground hover:bg-muted/70"
            }`}
          >
            <HardDriveIcon className="size-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">
              Dokumente (Stammverzeichnis)
            </span>
            {selectedParent === "" && (
              <CheckIcon className="size-3.5 shrink-0" />
            )}
          </button>

          {tree.length > 0 && (
            <div className="mt-0.5 flex flex-col gap-0.5">
              <StoragePathTreeRows
                nodes={tree}
                depth={1}
                selectedParent={selectedParent}
                onSelect={setSelectedParent}
              />
            </div>
          )}
        </div>
      </div>

      <TextField
        name="name"
        label="Ordnername"
        placeholder="z. B. Verträge, 2026 oder Vorlagen"
        value={folderName}
        onChange={(e) => setFolderName(e.target.value)}
        maxLength={120}
        required
      />
    </div>
  )
}

function FolderTreeRow({
  node,
  depth,
  activeFolder,
  activeAncestors,
  canWrite,
  persistedExpanded,
  collapsedOverrides,
  onToggle,
  onNavigate,
}: {
  node: FolderNode
  depth: number
  activeFolder: string
  activeAncestors: Set<string>
  canWrite: boolean
  persistedExpanded: Set<string>
  collapsedOverrides: Set<string>
  onToggle: (path: string, currentlyOpen: boolean) => void
  onNavigate: (path: string) => void
}) {
  const key = node.path.toLowerCase()
  const isActive = activeFolder.toLowerCase() === key
  const isAncestor = activeAncestors.has(key)
  const isOpen =
    !collapsedOverrides.has(key) && (persistedExpanded.has(key) || isAncestor)
  const hasChildren = node.children.length > 0

  return (
    <div>
      <div
        className={`group flex h-9 items-center gap-1 rounded-lg pr-1.5 text-sm transition-colors ${
          isActive
            ? "bg-primary/10 font-medium text-primary"
            : "text-foreground hover:bg-muted/70"
        }`}
        style={{ paddingLeft: `${8 + depth * 14}px` }}
      >
        {hasChildren ? (
          <button
            type="button"
            onClick={() => onToggle(node.path, isOpen)}
            aria-label={isOpen ? "Zuklappen" : "Aufklappen"}
            className="-my-0.5 flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            {isOpen ? (
              <ChevronDownIcon className="size-3.5" />
            ) : (
              <ChevronRightIcon className="size-3.5" />
            )}
          </button>
        ) : (
          <span className="inline-block w-5 shrink-0" />
        )}

        <Link
          href={`/documents?folder=${encodeURIComponent(node.path)}`}
          onClick={() => onNavigate(node.path)}
          className="flex h-full min-w-0 flex-1 items-center gap-2"
        >
          {isActive || (hasChildren && isOpen) ? (
            <FolderOpenIcon className="size-4 shrink-0 text-muted-foreground" />
          ) : (
            <FolderIcon className="size-4 shrink-0 text-muted-foreground/85" />
          )}
          <span className="truncate">{node.name}</span>
          {node.documentCount > 0 && (
            <span className="ml-auto font-mono text-[11px] text-muted-foreground tabular-nums">
              {node.documentCount}
            </span>
          )}
        </Link>

        {canWrite && node.canDelete && node.id && (
          <div className="flex shrink-0 items-center opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100 pointer-coarse:opacity-100 [&_button]:size-7">
            <ActionForm
              action={deleteDocumentFolder.bind(null, node.id)}
              submit="Ordner löschen"
              icon={<Trash2Icon />}
              confirm={`Leeren Ordner „${node.path}“ löschen?`}
            />
          </div>
        )}
      </div>

      {hasChildren && isOpen && (
        <div className="flex flex-col">
          {node.children.map((child) => (
            <FolderTreeRow
              key={child.path}
              node={child}
              depth={depth + 1}
              activeFolder={activeFolder}
              activeAncestors={activeAncestors}
              canWrite={canWrite}
              persistedExpanded={persistedExpanded}
              collapsedOverrides={collapsedOverrides}
              onToggle={onToggle}
              onNavigate={onNavigate}
            />
          ))}
        </div>
      )}
    </div>
  )
}

export function DocumentExplorerSidebar({
  folders,
  activeFolder,
  rootOnly,
  unassignedOnly,
  canWrite,
  brandKit = false,
}: {
  folders: DocumentFolder[]
  activeFolder: string
  rootOnly: boolean
  unassignedOnly: boolean
  canWrite: boolean
  brandKit?: boolean
}) {
  const tree = React.useMemo(() => buildTree(folders), [folders])
  const rawExpanded = React.useSyncExternalStore(
    subscribeExpanded,
    getExpandedSnapshot,
    getServerExpandedSnapshot
  )
  const persistedExpanded = React.useMemo(
    () => parseExpanded(rawExpanded),
    [rawExpanded]
  )
  const [collapsedOverrides, setCollapsedOverrides] = React.useState<
    Set<string>
  >(() => new Set())

  const activeAncestors = React.useMemo(() => {
    const set = new Set<string>()
    if (!activeFolder) return set
    const parts = activeFolder.split("/").filter(Boolean)
    for (let i = 1; i <= parts.length; i++) {
      set.add(parts.slice(0, i).join("/").toLowerCase())
    }
    return set
  }, [activeFolder])

  const handleToggle = (path: string, currentlyOpen: boolean) => {
    const key = path.toLowerCase()
    const next = new Set(persistedExpanded)
    if (currentlyOpen) {
      next.delete(key)
      writeExpanded(next)
      if (activeAncestors.has(key)) {
        setCollapsedOverrides((prev) => {
          const updated = new Set(prev)
          updated.add(key)
          return updated
        })
      }
    } else {
      next.add(key)
      writeExpanded(next)
      setCollapsedOverrides((prev) => {
        if (!prev.has(key)) return prev
        const updated = new Set(prev)
        updated.delete(key)
        return updated
      })
    }
  }

  const handleNavigate = (path: string) => {
    persistExpandedPath(path)
    const parts = path.split("/").filter(Boolean)
    setCollapsedOverrides((prev) => {
      if (prev.size === 0) return prev
      const updated = new Set(prev)
      for (let i = 1; i <= parts.length; i++) {
        updated.delete(parts.slice(0, i).join("/").toLowerCase())
      }
      return updated
    })
  }

  const allActive = !brandKit && !activeFolder && !rootOnly && !unassignedOnly
  const navLinkClass =
    "flex h-9 items-center gap-2 rounded-lg px-2.5 text-sm text-foreground transition-colors hover:bg-muted/70 aria-[current=page]:bg-primary/10 aria-[current=page]:font-medium aria-[current=page]:text-primary"

  return (
    <aside className="flex flex-col gap-3 rounded-xl border bg-card p-3">
      <div className="flex items-center justify-between px-1">
        <span className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          Explorer
        </span>
        {canWrite && (
          <CreateDialog
            compact
            icon={<FolderPlusIcon />}
            trigger="Neuer Ordner"
            title="Neuer Ordner"
            description="Wähle den Speicherpfad direkt im Ordnerbaum und vergib einen Namen."
            action={createDocumentFolder}
            submit="Erstellen"
          >
            <CreateFolderFields
              key={activeFolder || "__root__"}
              tree={tree}
              initialParent={activeFolder}
            />
          </CreateDialog>
        )}
      </div>

      <nav aria-label="Dokumentbereiche" className="flex flex-col gap-0.5">
        <Link
          href="/documents"
          aria-current={allActive ? "page" : undefined}
          className={navLinkClass}
        >
          <FilesIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
          <span className="truncate">Alle Dokumente</span>
        </Link>

        <Link
          href="/documents?root=1"
          aria-current={rootOnly ? "page" : undefined}
          className={navLinkClass}
        >
          <InboxIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
          <span className="truncate">Ohne Ordner</span>
        </Link>

        <Link
          href="/documents?unassigned=1"
          aria-current={unassignedOnly ? "page" : undefined}
          className={navLinkClass}
        >
          <Building2Icon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
          <span className="truncate">Allgemein</span>
        </Link>

        <Link
          href="/documents/brand-kit"
          aria-current={brandKit ? "page" : undefined}
          className={navLinkClass}
        >
          <PaletteIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
          <span className="truncate">Brand-Kit</span>
        </Link>
      </nav>

      <div className="-mx-3 border-t px-3 pt-2.5">
        <div className="mb-1.5 px-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          Ordner ({folders.length})
        </div>
        {tree.length === 0 ? (
          <p className="px-2 py-2 text-xs text-muted-foreground">
            Noch keine Ordner angelegt.
          </p>
        ) : (
          <div className="flex flex-col gap-0.5">
            {tree.map((node) => (
              <FolderTreeRow
                key={node.path}
                node={node}
                depth={0}
                activeFolder={activeFolder}
                activeAncestors={activeAncestors}
                canWrite={canWrite}
                persistedExpanded={persistedExpanded}
                collapsedOverrides={collapsedOverrides}
                onToggle={handleToggle}
                onNavigate={handleNavigate}
              />
            ))}
          </div>
        )}
      </div>
    </aside>
  )
}

export function DocumentExplorerHeader({
  folders,
  activeFolder,
  rootOnly,
  unassignedOnly,
}: {
  folders: DocumentFolder[]
  activeFolder: string
  rootOnly: boolean
  unassignedOnly: boolean
}) {
  const segments = activeFolder ? activeFolder.split("/") : []
  const childFolders = activeFolder
    ? folders.filter(
        (f) => f.parentPath.toLowerCase() === activeFolder.toLowerCase()
      )
    : !rootOnly && !unassignedOnly
      ? folders.filter((f) => f.parentPath === "")
      : []

  const showPath = Boolean(segments.length || rootOnly || unassignedOnly)
  if (!showPath && childFolders.length === 0) return null

  return (
    <div className="flex flex-col gap-3">
      {showPath && (
        <DocumentBreadcrumb
          segments={[
            ...(rootOnly ? [{ label: "Ohne Ordner" }] : []),
            ...(unassignedOnly ? [{ label: "Allgemein" }] : []),
            ...segments.map((label, index) => {
              const path = segments.slice(0, index + 1).join("/")
              return index === segments.length - 1
                ? { label }
                : {
                    label,
                    href: `/documents?folder=${encodeURIComponent(path)}`,
                    onClick: () => persistExpandedPath(path),
                  }
            }),
          ]}
        />
      )}

      {/* Unterordner-Kacheln */}
      {childFolders.length > 0 && (
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {childFolders.map((f) => (
            <Link
              key={f.path}
              href={`/documents?folder=${encodeURIComponent(f.path)}`}
              onClick={() => persistExpandedPath(f.path)}
              className="flex items-center justify-between gap-2 rounded-lg border bg-card px-3 py-2.5 text-sm transition-colors hover:border-primary/40 hover:bg-muted/40"
            >
              <span className="flex min-w-0 items-center gap-2">
                <FolderIcon className="size-4 shrink-0 text-muted-foreground" />
                <span className="truncate font-medium">{f.name}</span>
              </span>
              <Badge
                variant="secondary"
                className="shrink-0 font-mono text-[11px]"
              >
                {f.documentCount}
              </Badge>
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}
