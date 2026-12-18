import { NewTabHint } from "@/components/new-tab-hint"
import {
  DownloadIcon,
  FileIcon,
  MoonIcon,
  PaletteIcon,
  SunIcon,
  Trash2Icon,
} from "lucide-react"

import { addBrandItem, deleteBrandItem } from "./actions"
import { CopyValue } from "./copy-value"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { FileField } from "@/components/file-field"
import { IconTip } from "@/components/icon-tip"
import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { UrlTabs } from "@/components/url-tabs"
import type { BrandItem, BrandKit } from "@/lib/api"
import { contrast, rgb } from "@/lib/color"
import { formatSize } from "@/lib/size"
import { cn } from "@/lib/utils"

type Kind = BrandItem["kind"]
type PreviewMode = "all" | "light" | "dark"

const sections: {
  kind: Kind
  title: string
  description: string
  add: string
  accept?: string
  supportsMode?: boolean
  variants: [string, string][]
}[] = [
  {
    kind: "logo",
    title: "Logos",
    description: "Je Variante mehrere Formate, zum Beispiel SVG, PNG und PDF.",
    add: "Logo hinzufügen",
    accept: ".svg,.png,.jpg,.jpeg,.webp,.pdf,.eps,.ai",
    supportsMode: true,
    variants: [
      ["primary", "Hauptlogo"],
      ["secondary", "Alternative"],
      ["wordmark", "Wortmarke"],
      ["symbol", "Bildmarke"],
      ["mono", "Einfarbig"],
    ],
  },
  {
    kind: "color",
    title: "Farben",
    description: "Mit HEX, RGB und auf Wunsch CMYK und Pantone.",
    add: "Farbe hinzufügen",
    supportsMode: true,
    variants: [
      ["primary", "Primärfarben"],
      ["secondary", "Sekundärfarben"],
      ["accent", "Akzentfarben"],
      ["neutral", "Neutrale Farben"],
    ],
  },
  {
    kind: "font",
    title: "Typografie",
    description: "Schriften mit Schnitten, Quelle und Dateien.",
    add: "Schrift hinzufügen",
    accept: ".woff2,.woff,.ttf,.otf,.zip",
    variants: [
      ["heading", "Überschriften"],
      ["body", "Fließtext"],
      ["accent", "Auszeichnung"],
    ],
  },
  {
    kind: "icon",
    title: "Icons",
    description: "Symbole und Favicons.",
    add: "Icon hinzufügen",
    accept: ".svg,.png,.ico,.zip",
    supportsMode: true,
    variants: [["", ""]],
  },
  {
    kind: "image",
    title: "Bildwelt",
    description: "Fotos, Muster und Illustrationen.",
    add: "Bild hinzufügen",
    accept: ".png,.jpg,.jpeg,.webp,.svg,.pdf,.tif,.tiff,.psd",
    variants: [["", ""]],
  },
  {
    kind: "template",
    title: "Vorlagen",
    description: "Briefpapier, Visitenkarten, Präsentationen und mehr.",
    add: "Vorlage hinzufügen",
    variants: [
      ["letter", "Briefpapier"],
      ["card", "Visitenkarten"],
      ["presentation", "Präsentationen"],
      ["social", "Social Media"],
      ["email", "E-Mail"],
      ["", "Sonstige"],
    ],
  },
  {
    kind: "guideline",
    title: "Richtlinien",
    description: "Styleguide und Regeln zur Verwendung.",
    add: "Richtlinie hinzufügen",
    accept: ".pdf,.pptx,.key,.docx,.zip",
    variants: [["", ""]],
  },
]

const url = (item: BrandItem) => `/documents/${item.documentId}/file`

function matchesMode(item: BrandItem, mode: PreviewMode) {
  if (mode === "all") return true
  const bg = item.data.background
  if (mode === "dark") return bg === "dark" || bg === "any"
  return bg !== "dark"
}

export function BrandKitView({
  kit,
  customer,
  canWrite,
  archive,
  tab,
}: {
  kit: BrandKit
  /** `null` im Portal. */
  customer: string | null
  canWrite: boolean
  /** Adresse des ZIP-Archivs im Portal. */
  archive?: string
  tab?: string
}) {
  const visible = sections.filter(
    ({ kind }) => canWrite || kit.items.some((item) => item.kind === kind)
  )
  const initialTab =
    visible.find(({ kind }) => kind === tab)?.kind ?? visible[0]?.kind
  return (
    <>
      {customer === null && (
        <PageHeader
          icon={PaletteIcon}
          title="Brand-Kit"
          info="Logos, Farben, Typografie und Vorlagen des Corporate Designs."
        >
          {archive && kit.items.length > 0 && (
            <Button
              variant="outline"
              nativeButton={false}
              render={<a href={archive} download />}
            >
              <DownloadIcon aria-hidden />
              Alles herunterladen
            </Button>
          )}
        </PageHeader>
      )}
      {visible.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Noch kein Brand-Kit vorhanden.
        </p>
      ) : (
        <UrlTabs defaultValue={initialTab}>
          <TabsList className="flex-wrap">
            {visible.map((section) => {
              const count = kit.items.filter(
                (item) => item.kind === section.kind
              ).length
              return (
                <TabsTrigger key={section.kind} value={section.kind}>
                  {section.title}
                  {count > 0 && (
                    <span className="ml-1 text-xs text-muted-foreground tabular-nums">
                      {count}
                    </span>
                  )}
                </TabsTrigger>
              )
            })}
          </TabsList>
          {visible.map((section) => {
            const items = kit.items.filter((item) => item.kind === section.kind)
            return (
              <TabsContent
                key={section.kind}
                value={section.kind}
                className="pt-4"
              >
                <SettingsSection
                  title={section.title}
                  description={section.description}
                  action={
                    canWrite && (
                      <AddDialog section={section} customer={customer} />
                    )
                  }
                >
                  {section.supportsMode ? (
                    <Tabs defaultValue="all" className="gap-4">
                      <TabsList variant="chips">
                        <TabsTrigger value="all">Alle</TabsTrigger>
                        <TabsTrigger value="light">
                          <SunIcon aria-hidden className="size-3.5" />
                          Light Mode
                        </TabsTrigger>
                        <TabsTrigger value="dark">
                          <MoonIcon aria-hidden className="size-3.5" />
                          Dark Mode
                        </TabsTrigger>
                      </TabsList>
                      {(["all", "light", "dark"] as const).map((mode) => (
                        <TabsContent key={mode} value={mode}>
                          <BrandSectionContent
                            section={section}
                            items={items.filter((item) =>
                              matchesMode(item, mode)
                            )}
                            mode={mode}
                            customer={customer}
                            canWrite={canWrite}
                          />
                        </TabsContent>
                      ))}
                    </Tabs>
                  ) : (
                    <BrandSectionContent
                      section={section}
                      items={items}
                      mode="all"
                      customer={customer}
                      canWrite={canWrite}
                    />
                  )}
                </SettingsSection>
              </TabsContent>
            )
          })}
        </UrlTabs>
      )}
    </>
  )
}

function BrandSectionContent({
  section,
  items,
  mode,
  customer,
  canWrite,
}: {
  section: (typeof sections)[number]
  items: BrandItem[]
  mode: PreviewMode
  customer: string | null
  canWrite: boolean
}) {
  if (items.length === 0) {
    return (
      <p className="rounded-lg border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
        {mode === "light"
          ? "Noch nichts für Light Mode hinterlegt."
          : mode === "dark"
            ? "Noch nichts für Dark Mode hinterlegt."
            : "Noch nichts hinterlegt."}
      </p>
    )
  }
  return (
    <div className="flex flex-col gap-6">
      {section.variants.map(([variant, label]) => {
        const group = items.filter((i) => i.variant === variant)
        if (group.length === 0) return null
        return (
          <div key={variant} className="flex flex-col gap-3">
            {label && (
              <h3 className="text-sm font-medium text-muted-foreground">
                {label}
              </h3>
            )}
            <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
              {group.map((item) => (
                <BrandCard
                  key={item.id}
                  item={item}
                  previewMode={mode}
                  canDelete={
                    canWrite && (customer !== null || item.side === "customer")
                  }
                />
              ))}
            </ul>
          </div>
        )
      })}
    </div>
  )
}

function AddDialog({
  section,
  customer,
}: {
  section: (typeof sections)[number]
  customer: string | null
}) {
  const { kind, variants } = section
  return (
    <CreateDialog
      compact
      trigger={section.add}
      title={section.add}
      action={addBrandItem.bind(null, customer, kind)}
      submit="Hinzufügen"
    >
      {variants.length > 1 && (
        <SelectField name="variant" label="Variante">
          {variants.map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </SelectField>
      )}
      <TextField name="name" label="Name" maxLength={100} required />
      {kind === "color" && (
        <>
          <TextField
            name="hex"
            label="HEX"
            placeholder="#0A3D62"
            pattern="#?[0-9a-fA-F]{6}"
            maxLength={7}
            required
          />
          <div className="flex flex-wrap gap-4">
            <TextField name="cmyk" label="CMYK" placeholder="90/60/30/20" />
            <TextField name="pantone" label="Pantone" placeholder="302 C" />
          </div>
        </>
      )}
      {section.supportsMode && (
        <SelectField name="background" label="Modus" defaultValue="light">
          <option value="light">Light Mode</option>
          <option value="dark">Dark Mode</option>
          <option value="any">Beides (Light &amp; Dark)</option>
        </SelectField>
      )}
      {kind === "font" && (
        <>
          <TextField
            name="weights"
            label="Schnitte"
            placeholder="Regular, Bold"
          />
          <TextField
            name="source"
            label="Quelle oder Lizenz"
            type="url"
            placeholder="https://"
          />
        </>
      )}
      {kind !== "color" && (
        <FileField
          accept={section.accept}
          required={kind !== "font"}
          hint={
            kind === "font"
              ? "Optional. Nur hochladen, wenn die Lizenz die Weitergabe erlaubt."
              : undefined
          }
        />
      )}
      <TextAreaField name="notes" label="Hinweise" maxLength={500} />
    </CreateDialog>
  )
}

function BrandCard({
  item,
  previewMode,
  canDelete,
}: {
  item: BrandItem
  previewMode: PreviewMode
  canDelete: boolean
}) {
  const image = item.mime?.startsWith("image/") ?? false
  const dark =
    previewMode === "dark" ||
    (previewMode === "all" && item.data.background === "dark")
  return (
    <li className="flex flex-col overflow-hidden rounded-lg border bg-card">
      {item.kind === "color" ? (
        <div
          className="flex h-28 items-end p-3"
          style={{
            backgroundColor: item.data.hex,
            color: contrast(item.data.hex ?? "#FFFFFF"),
          }}
        >
          <span className="font-mono text-sm font-medium">{item.data.hex}</span>
        </div>
      ) : item.kind === "font" ? (
        <FontPreview item={item} />
      ) : (
        <div
          className={cn(
            "flex h-40 items-center justify-center p-6",
            dark ? "bg-neutral-900" : "bg-white",
            item.kind === "image" && "p-0"
          )}
        >
          {image ? (
            // Eigene Auslieferung mit Sandbox; next/image bringt hier nichts.
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={`${url(item)}?inline`}
              alt={item.name}
              loading="lazy"
              decoding="async"
              loading="lazy"
              className={
                item.kind === "image"
                  ? "size-full object-cover"
                  : "max-h-full max-w-full object-contain"
              }
            />
          ) : (
            <span className="flex flex-col items-center gap-2 text-neutral-500">
              <FileIcon className="size-8" aria-hidden />
              <span className="text-xs uppercase">
                {item.filename?.split(".").pop()}
              </span>
            </span>
          )}
        </div>
      )}
      <div className="flex flex-1 flex-col gap-2 border-t p-3">
        <div className="flex items-start justify-between gap-2">
          <span className="min-w-0 text-sm font-medium break-words">
            {item.name}
          </span>
          <div className="flex shrink-0">
            {item.documentId && (
              <IconTip label={`${item.filename} herunterladen`}>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  nativeButton={false}
                  render={<a href={url(item)} download />}
                >
                  <DownloadIcon />
                </Button>
              </IconTip>
            )}
            {canDelete && (
              <ActionForm
                action={deleteBrandItem.bind(null, item.id)}
                submit={`${item.name} löschen`}
                icon={<Trash2Icon />}
                className="flex"
                confirm={`${item.name} wird aus dem Brand-Kit gelöscht.`}
              />
            )}
          </div>
        </div>
        {item.kind === "color" && item.data.hex && (
          <div className="flex flex-col gap-1">
            <CopyValue label="HEX" value={item.data.hex} />
            <CopyValue label="RGB" value={rgb(item.data.hex).join(", ")} />
            {item.data.cmyk && (
              <CopyValue label="CMYK" value={item.data.cmyk} />
            )}
            {item.data.pantone && (
              <CopyValue label="Pantone" value={item.data.pantone} />
            )}
          </div>
        )}
        {item.data.weights && (
          <span className="text-sm text-muted-foreground">
            {item.data.weights}
          </span>
        )}
        {item.data.source && (
          <a
            href={item.data.source}
            target="_blank"
            rel="noreferrer noopener"
            className="truncate text-sm text-link hover:underline"
          >
            {item.data.source}
            <NewTabHint />
          </a>
        )}
        {item.data.notes && (
          <span className="text-sm whitespace-pre-line text-muted-foreground">
            {item.data.notes}
          </span>
        )}
        <div className="mt-auto flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          {item.filename && (
            <Badge variant="outline">
              {item.filename.split(".").pop()?.toUpperCase()}
            </Badge>
          )}
          {item.size !== null && formatSize(item.size)}
          {item.data.background === "dark" && "Dark Mode"}
          {item.data.background === "light" && "Light Mode"}
          {item.data.background === "any" && "Light & Dark"}
        </div>
      </div>
    </li>
  )
}

/** Vorschau mit der hochgeladenen Schrift, sonst in der Systemschrift. */
function FontPreview({ item }: { item: BrandItem }) {
  const family = `brand-${item.id}`
  const loadable = item.mime?.startsWith("font/") ?? false
  return (
    <div className="flex h-28 items-center overflow-hidden px-4">
      {loadable && (
        <style>{`@font-face{font-family:"${family}";src:url("${url(item)}?inline");font-display:swap}`}</style>
      )}
      <span
        className="truncate text-3xl"
        style={loadable ? { fontFamily: `"${family}", sans-serif` } : undefined}
      >
        Aa Bb Cc 123
      </span>
    </div>
  )
}
