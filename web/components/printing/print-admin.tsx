"use client"

import { CalculatorIcon, PlusIcon, SaveIcon, Trash2Icon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { DataTable } from "@/components/data-table"
import { IconTip } from "@/components/icon-tip"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { OptionSelect } from "@/components/ui/option-select"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import type {
  Article,
  PostageRate,
  PrintEnvelope,
  PrintQuote,
  PrintSettings,
} from "@/lib/api"
import { formatCents, parseDecimal } from "@/lib/money"

import { postageFormId, pricingFormId } from "./form-ids"
import { quotePrint, savePostageRates, savePrintSettings } from "./actions"

const euros = (cents: number) =>
  (cents / 100).toLocaleString("de-DE", { minimumFractionDigits: 2 })
const centsOf = (text: string) => parseDecimal(text || "0", 2)

function ArticleSelect({
  articles,
  value,
  onChange,
  optional = true,
}: {
  articles: Article[]
  value: string | null | undefined
  onChange: (id: string | null) => void
  optional?: boolean
}) {
  return (
    <OptionSelect
      className="w-full"
      value={value ?? ""}
      onValueChange={(v) => onChange(v || null)}
    >
      {optional && <option value="">Kein Artikel</option>}
      {articles.map((a) => (
        <option key={a.id} value={a.id}>
          {a.name} · {formatCents(a.priceCents)}
        </option>
      ))}
    </OptionSelect>
  )
}

/** Meldet dem Speichern-Knopf im Seitenkopf, ob gerade gespeichert wird. */
function announceSaving(form: string, saving: boolean) {
  window.dispatchEvent(new CustomEvent(`${form}:saving`, { detail: saving }))
}

/** Speichern im Seitenkopf: sendet das Formular des aktiven Reiters ab. */
export function SaveFormButton({
  form,
  children,
}: {
  form: string
  children: React.ReactNode
}) {
  const [saving, setSaving] = React.useState(false)
  React.useEffect(() => {
    const onSaving = (e: Event) => setSaving((e as CustomEvent<boolean>).detail)
    window.addEventListener(`${form}:saving`, onSaving)
    return () => window.removeEventListener(`${form}:saving`, onSaving)
  }, [form])
  return (
    <Button type="submit" form={form} disabled={saving}>
      {saving ? <Spinner /> : <SaveIcon aria-hidden />}
      {children}
    </Button>
  )
}

const sizes = [
  ["S", "Standardbrief"],
  ["K", "Kompaktbrief"],
  ["G", "Großbrief"],
  ["M", "Maxibrief"],
] as const

/** Preise über Artikel, Papier und Umschläge. */
export function PrintPricingSettings({
  settings,
  articles,
}: {
  settings: PrintSettings
  articles: Article[]
}) {
  const [state, setState] = React.useState(settings)
  const set = (patch: Partial<PrintSettings>) =>
    setState((s) => ({ ...s, ...patch }))
  const setEnvelope = (i: number, patch: Partial<PrintEnvelope>) =>
    set({
      envelopes: state.envelopes.map((e, idx) =>
        idx === i ? { ...e, ...patch } : e
      ),
    })
  const setSize = (size: "S" | "K" | "G" | "M", id: string | null) =>
    set({ invoiceArticles: { ...(state.invoiceArticles ?? {}), [size]: id } })

  async function save() {
    announceSaving(pricingFormId, true)
    const res = await savePrintSettings({
      paperGsm: state.paperGsm,
      sheetThicknessUm: state.sheetThicknessUm,
      inkBwArticleId: state.inkBwArticleId ?? null,
      inkColorArticleId: state.inkColorArticleId ?? null,
      paperArticleId: state.paperArticleId ?? null,
      invoiceArticles: state.invoiceArticles,
      envelopes: state.envelopes,
      lowCreditCents: state.lowCreditCents ?? 0,
    })
    announceSaving(pricingFormId, false)
    if (res.ok) {
      setState(res.data)
      toast.success("Einstellungen gespeichert.")
    } else toast.error(res.error)
  }

  const select = (
    value: string | null | undefined,
    onChange: (id: string | null) => void
  ) => (
    <div className="w-full sm:w-72">
      <ArticleSelect articles={articles} value={value} onChange={onChange} />
    </div>
  )

  return (
    <form
      id={pricingFormId}
      className="flex flex-col gap-8"
      onSubmit={(e) => {
        e.preventDefault()
        void save()
      }}
    >
      <SettingsSection
        title="Druck und Papier"
        subtitle="Der Preis kommt aus dem verknüpften Artikel."
      >
        <SettingsCard>
          <SettingsRow label="Druck s/w" subtitle="je bedruckte Seite">
            {select(state.inkBwArticleId, (id) => set({ inkBwArticleId: id }))}
          </SettingsRow>
          <SettingsRow label="Druck Farbe" subtitle="je bedruckte Seite">
            {select(state.inkColorArticleId, (id) =>
              set({ inkColorArticleId: id })
            )}
          </SettingsRow>
          <SettingsRow label="Papier" subtitle="je Blatt">
            {select(state.paperArticleId, (id) => set({ paperArticleId: id }))}
          </SettingsRow>
          <SettingsRow
            label="Papiergewicht"
            description="Bestimmt mit dem Umschlag das Briefgewicht und damit das Porto."
          >
            <UnitInput
              unit="g/m²"
              min={40}
              max={300}
              value={state.paperGsm}
              onChange={(v) => set({ paperGsm: v })}
            />
          </SettingsRow>
          <SettingsRow
            label="Blattstärke"
            subtitle="80 g/m² ≈ 100 µm"
            description="Bestimmt mit den Faltlagen die Briefhöhe (Kompakt-, Groß- oder Maxibrief)."
          >
            <UnitInput
              unit="µm"
              min={40}
              max={500}
              value={state.sheetThicknessUm}
              onChange={(v) => set({ sheetThicknessUm: v })}
            />
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Druckguthaben"
        subtitle="Kunden rechtzeitig ans Aufladen erinnern."
      >
        <SettingsCard>
          <SettingsRow
            label="Warnschwelle"
            subtitle="0 € schaltet die Warnung aus"
            description="Fällt das Guthaben eines Kunden darunter, bekommt er einmal eine E-Mail und eine Benachrichtigung im Portal. Nach dem Aufladen wird die Warnung wieder scharf."
          >
            <UnitInput
              unit="€"
              min={0}
              max={1000000}
              value={Math.round((state.lowCreditCents ?? 0) / 100)}
              onChange={(v) => set({ lowCreditCents: Math.max(0, v) * 100 })}
            />
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Buchungstext je Paketgröße"
        description="Optional. Der Artikelname erscheint im Kontoauszug des Kunden, sonst „Druckservice (S)“ usw."
      >
        <SettingsCard>
          {sizes.map(([size, label]) => (
            <SettingsRow key={size} label={`${size} – ${label}`}>
              {select(state.invoiceArticles?.[size], (id) => setSize(size, id))}
            </SettingsRow>
          ))}
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Umschläge"
        description="Manduo wählt je Auftrag den günstigsten Umschlag samt Porto, in den die Blätter passen. Ohne Artikel wird ein Umschlag nicht verwendet."
        subtitle={
          state.defaultEnvelopes
            ? "Vorgaben von Manduo, gespeichert wird erst beim Speichern."
            : undefined
        }
        action={
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              set({
                envelopes: [
                  ...state.envelopes,
                  {
                    name: "Neuer Umschlag",
                    lengthMm: 229,
                    widthMm: 162,
                    weightMg: 8000,
                    foldLayers: 2,
                    maxSheets: null,
                    articleId: null,
                  },
                ],
              })
            }
          >
            <PlusIcon aria-hidden /> Umschlag hinzufügen
          </Button>
        }
      >
        <DataTable
          columns={[
            "Name",
            "Format L × B (mm)",
            "Gewicht (g)",
            "Faltlagen",
            "Max. Blätter",
            "Artikel (Preis)",
            "",
          ]}
          empty="Keine Umschläge."
          rows={state.envelopes.map((e, i) => [
            <Input
              key="name"
              aria-label="Name"
              className="min-w-44"
              value={e.name}
              onChange={(ev) => setEnvelope(i, { name: ev.target.value })}
            />,
            <div key="size" className="flex items-center gap-1">
              <Input
                type="number"
                aria-label="Länge (mm)"
                className="w-20"
                value={e.lengthMm}
                onChange={(ev) =>
                  setEnvelope(i, { lengthMm: Number(ev.target.value) })
                }
              />
              <span className="text-muted-foreground">×</span>
              <Input
                type="number"
                aria-label="Breite (mm)"
                className="w-20"
                value={e.widthMm}
                onChange={(ev) =>
                  setEnvelope(i, { widthMm: Number(ev.target.value) })
                }
              />
            </div>,
            <Input
              key="weight"
              aria-label="Gewicht (g)"
              inputMode="decimal"
              className="w-20 text-right tabular-nums"
              defaultValue={(e.weightMg / 1000).toLocaleString("de-DE")}
              onBlur={(ev) => {
                const mg = parseDecimal(ev.target.value || "0", 3)
                if (mg !== null) setEnvelope(i, { weightMg: mg })
              }}
            />,
            <Input
              key="folds"
              type="number"
              aria-label="Faltlagen"
              min={1}
              max={4}
              className="w-16"
              value={e.foldLayers}
              onChange={(ev) =>
                setEnvelope(i, { foldLayers: Number(ev.target.value) })
              }
            />,
            <Input
              key="sheets"
              type="number"
              aria-label="Max. Blätter"
              min={1}
              placeholder="–"
              className="w-16"
              value={e.maxSheets ?? ""}
              onChange={(ev) =>
                setEnvelope(i, {
                  maxSheets: ev.target.value ? Number(ev.target.value) : null,
                })
              }
            />,
            <div key="article" className="w-56">
              <ArticleSelect
                articles={articles}
                value={e.articleId}
                onChange={(id) => setEnvelope(i, { articleId: id })}
              />
            </div>,
            <div key="del" className="flex justify-end">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`${e.name} entfernen`}
                disabled={state.envelopes.length === 1}
                onClick={() =>
                  set({
                    envelopes: state.envelopes.filter((_, idx) => idx !== i),
                  })
                }
              >
                <Trash2Icon aria-hidden />
              </Button>
            </div>,
          ])}
        />
      </SettingsSection>
    </form>
  )
}

/** Zahlenfeld mit Einheit, rechtsbündig wie in den übrigen Einstellungen. */
function UnitInput({
  unit,
  value,
  onChange,
  min,
  max,
}: {
  unit: string
  value: number
  onChange: (value: number) => void
  min: number
  max: number
}) {
  return (
    <div className="flex items-center gap-2">
      <Input
        type="number"
        min={min}
        max={max}
        className="w-24 text-right tabular-nums"
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
      />
      <span className="w-10 text-sm text-muted-foreground">{unit}</span>
    </div>
  )
}

const emptyRate = (): PostageRate => ({
  kind: "letter",
  code: "",
  label: "",
  size: "S",
  maxWeightG: 20,
  minLengthMm: 0,
  maxLengthMm: 235,
  minWidthMm: 0,
  maxWidthMm: 125,
  maxHeightMm: 5,
  priceCents: 0,
  validFrom: new Date().toISOString().slice(0, 10),
})

/** Portotabelle mit Gültigkeitsdatum. */
export function PostageRatesEditor({
  rates,
  isDefault,
}: {
  rates: PostageRate[]
  isDefault: boolean
}) {
  const [items, setItems] = React.useState(rates)
  const setItem = (i: number, patch: Partial<PostageRate>) =>
    setItems((prev) =>
      prev.map((r, idx) => (idx === i ? { ...r, ...patch } : r))
    )

  async function save() {
    announceSaving(postageFormId, true)
    const res = await savePostageRates(items)
    announceSaving(postageFormId, false)
    if (res.ok) {
      setItems(res.data.items)
      toast.success("Portotabelle gespeichert.")
    } else toast.error(res.error)
  }

  return (
    <form
      id={postageFormId}
      onSubmit={(e) => {
        e.preventDefault()
        void save()
      }}
    >
      <SettingsSection
        title="Portotabelle"
        description="Je Kürzel gilt der jüngste Satz, dessen „gültig ab“ erreicht ist. So trägst du Preisänderungen der Post vorab ein."
        subtitle={
          isDefault
            ? "Vorgaben der Deutschen Post (Stand 2026), gespeichert wird erst beim Speichern."
            : undefined
        }
        action={
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setItems((prev) => [...prev, emptyRate()])}
          >
            <PlusIcon aria-hidden /> Satz hinzufügen
          </Button>
        }
      >
        <DataTable
          columns={[
            "Art",
            "Kürzel",
            "Bezeichnung",
            "Größe",
            "Max. Gewicht (g)",
            "Max. L × B × H (mm)",
            "Preis (€)",
            "Gültig ab",
            "",
          ]}
          empty="Keine Portosätze."
          rows={items.map((r, i) => [
            <OptionSelect
              key="kind"
              className="w-28"
              value={r.kind}
              onValueChange={(v) =>
                setItem(i, { kind: v === "service" ? "service" : "letter" })
              }
            >
              <option value="letter">Brief</option>
              <option value="service">Zusatz</option>
            </OptionSelect>,
            <Input
              key="code"
              className="w-36 font-mono text-xs"
              value={r.code}
              onChange={(e) => setItem(i, { code: e.target.value })}
            />,
            <Input
              key="label"
              className="w-40"
              value={r.label}
              onChange={(e) => setItem(i, { label: e.target.value })}
            />,
            r.kind === "letter" ? (
              <OptionSelect
                key="size"
                className="w-20"
                value={r.size ?? "S"}
                onValueChange={(v) => setItem(i, { size: v as "S" })}
              >
                <option value="S">S</option>
                <option value="K">K</option>
                <option value="G">G</option>
                <option value="M">M</option>
              </OptionSelect>
            ) : (
              "–"
            ),
            r.kind === "letter" ? (
              <Input
                key="w"
                type="number"
                className="w-full min-w-20"
                value={r.maxWeightG ?? ""}
                onChange={(e) =>
                  setItem(i, { maxWeightG: Number(e.target.value) })
                }
              />
            ) : (
              "–"
            ),
            r.kind === "letter" ? (
              <div key="dim" className="flex items-center gap-1">
                <Input
                  type="number"
                  className="w-16"
                  value={r.maxLengthMm ?? ""}
                  onChange={(e) =>
                    setItem(i, { maxLengthMm: Number(e.target.value) })
                  }
                />
                ×
                <Input
                  type="number"
                  className="w-16"
                  value={r.maxWidthMm ?? ""}
                  onChange={(e) =>
                    setItem(i, { maxWidthMm: Number(e.target.value) })
                  }
                />
                ×
                <Input
                  type="number"
                  step="0.5"
                  className="w-16"
                  value={r.maxHeightMm ?? ""}
                  onChange={(e) =>
                    setItem(i, { maxHeightMm: Number(e.target.value) })
                  }
                />
              </div>
            ) : (
              "–"
            ),
            <Input
              key="price"
              inputMode="decimal"
              className="w-20 text-right tabular-nums"
              defaultValue={euros(r.priceCents)}
              onBlur={(e) => {
                const cents = centsOf(e.target.value)
                if (cents !== null) setItem(i, { priceCents: cents })
              }}
            />,
            <Input
              key="from"
              type="date"
              className="w-36"
              value={r.validFrom}
              onChange={(e) => setItem(i, { validFrom: e.target.value })}
            />,
            <Button
              key="del"
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Satz entfernen"
              onClick={() =>
                setItems((prev) => prev.filter((_, idx) => idx !== i))
              }
            >
              <Trash2Icon />
            </Button>,
          ])}
        />
      </SettingsSection>
    </form>
  )
}

/** Preisrechner zum Prüfen der Einstellungen. */
export function PrintCalculator({ services }: { services: PostageRate[] }) {
  const [pages, setPages] = React.useState(3)
  const [duplex, setDuplex] = React.useState(false)
  const [color, setColor] = React.useState(false)
  const [service, setService] = React.useState("")
  const [quote, setQuote] = React.useState<PrintQuote | null>(null)
  const [error, setError] = React.useState("")

  async function calculate() {
    const res = await quotePrint({ pages, duplex, color, service })
    if (res.ok) {
      setQuote(res.data)
      setError("")
    } else {
      setQuote(null)
      setError(res.error)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <SettingsSection title="Brief">
        <SettingsCard>
          <SettingsRow label="Seiten">
            <Input
              type="number"
              min={1}
              max={2000}
              className="w-24 text-right tabular-nums"
              value={pages}
              onChange={(e) => setPages(Number(e.target.value))}
            />
          </SettingsRow>
          <SettingsRow label="Beidseitig">
            <Switch
              aria-label="Beidseitig"
              checked={duplex}
              onCheckedChange={setDuplex}
            />
          </SettingsRow>
          <SettingsRow label="Farbe">
            <Switch
              aria-label="Farbe"
              checked={color}
              onCheckedChange={setColor}
            />
          </SettingsRow>
          <SettingsRow label="Zusatzleistung">
            <OptionSelect
              className="w-48"
              value={service}
              onValueChange={setService}
            >
              <option value="">Keine</option>
              {services.map((s) => (
                <option key={s.code} value={s.code}>
                  {s.label} (+{formatCents(s.priceCents)})
                </option>
              ))}
            </OptionSelect>
          </SettingsRow>
          <div className="flex justify-end px-4 py-3">
            <Button onClick={calculate}>
              <CalculatorIcon aria-hidden /> Berechnen
            </Button>
          </div>
        </SettingsCard>
      </SettingsSection>
      <SettingsSection title="Ergebnis">
        {!quote && !error && (
          <p className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
            Angaben wählen und berechnen.
          </p>
        )}
        {error && (
          <p className="rounded-lg border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">
            {error}
          </p>
        )}
        {quote && (
          <>
            <div className="rounded-lg border bg-card p-4">
              <p className="text-sm text-muted-foreground">Buchung</p>
              <p className="text-lg font-semibold">
                {quote.invoiceName} · {formatCents(quote.totalCents)}
              </p>
              <p className="text-sm text-muted-foreground">
                {quote.invoiceText}
              </p>
              <p className="mt-2 text-xs text-muted-foreground">
                {quote.sheets} {quote.sheets === 1 ? "Blatt" : "Blätter"} ·{" "}
                {quote.weightG.toLocaleString("de-DE")} g ·{" "}
                {quote.heightMm.toLocaleString("de-DE")} mm Höhe
              </p>
            </div>
            <DataTable
              columns={["Kostenart", "Menge", "Einzelpreis", "Summe"]}
              numericColumns={[1, 2, 3]}
              empty="Keine Kosten."
              rows={[
                ...quote.lines.map((l) => [
                  l.label,
                  String(l.quantity),
                  formatCents(l.unitCents),
                  formatCents(l.totalCents),
                ]),
                [
                  <strong key="t">Gesamt (netto)</strong>,
                  "",
                  "",
                  <strong key="s">{formatCents(quote.totalCents)}</strong>,
                ],
              ]}
            />
          </>
        )}
      </SettingsSection>
    </div>
  )
}

/** Preisrechner als Seitenleiste, aus jedem Reiter des Druckservice erreichbar. */
export function PrintCalculatorSheet({
  services,
}: {
  services: PostageRate[]
}) {
  return (
    <Sheet>
      <IconTip label="Preisrechner">
        <SheetTrigger
          render={<Button type="button" variant="outline" size="icon" />}
        >
          <CalculatorIcon aria-hidden />
        </SheetTrigger>
      </IconTip>
      <SheetContent
        side="right"
        className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-md"
      >
        <SheetHeader className="border-b px-6 pt-5 pb-5">
          <SheetTitle>Preisrechner</SheetTitle>
          <SheetDescription>
            Prüft Preise, Umschlag und Porto mit den gespeicherten
            Einstellungen.
          </SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto px-6 py-5">
          <PrintCalculator services={services} />
        </div>
      </SheetContent>
    </Sheet>
  )
}
