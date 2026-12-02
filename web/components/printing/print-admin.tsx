"use client"

import { CalculatorIcon, PlusIcon, Trash2Icon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { DataTable } from "@/components/data-table"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { OptionSelect } from "@/components/ui/option-select"
import { Switch } from "@/components/ui/switch"
import type {
  Article,
  PostageRate,
  PrintEnvelope,
  PrintQuote,
  PrintSettings,
} from "@/lib/api"
import { formatCents, parseDecimal } from "@/lib/money"

import { quotePrint, savePostageRates, savePrintSettings } from "./actions"

const euros = (cents: number) =>
  (cents / 100).toLocaleString("de-DE", { minimumFractionDigits: 2 })
const centsOf = (text: string) => parseDecimal(text || "0", 2)

function Field({
  label,
  hint,
  children,
}: {
  label: string
  hint?: string
  children: React.ReactNode
}) {
  return (
    <div className="space-y-1.5">
      <Label>{label}</Label>
      {children}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}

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

/** Preise über Artikel, Papier und Umschläge. */
export function PrintPricingSettings({
  settings,
  articles,
}: {
  settings: PrintSettings
  articles: Article[]
}) {
  const [state, setState] = React.useState(settings)
  const [saving, setSaving] = React.useState(false)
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
    setSaving(true)
    const res = await savePrintSettings({
      paperGsm: state.paperGsm,
      sheetThicknessUm: state.sheetThicknessUm,
      inkBwArticleId: state.inkBwArticleId ?? null,
      inkColorArticleId: state.inkColorArticleId ?? null,
      paperArticleId: state.paperArticleId ?? null,
      invoiceArticles: state.invoiceArticles,
      envelopes: state.envelopes,
    })
    setSaving(false)
    if (res.ok) {
      setState(res.data)
      toast.success("Einstellungen gespeichert.")
    } else toast.error(res.error)
  }

  return (
    <div className="space-y-8">
      <section className="space-y-4">
        <div>
          <h2 className="text-base font-semibold">Preise je Kostenart</h2>
          <p className="text-sm text-muted-foreground">
            Der Preis kommt aus dem verknüpften Artikel. Tinte zählt je
            bedruckte Seite, Papier je Blatt.
          </p>
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label="Druck s/w (je Seite)">
            <ArticleSelect
              articles={articles}
              value={state.inkBwArticleId}
              onChange={(id) => set({ inkBwArticleId: id })}
            />
          </Field>
          <Field label="Druck Farbe (je Seite)">
            <ArticleSelect
              articles={articles}
              value={state.inkColorArticleId}
              onChange={(id) => set({ inkColorArticleId: id })}
            />
          </Field>
          <Field label="Papier (je Blatt)">
            <ArticleSelect
              articles={articles}
              value={state.paperArticleId}
              onChange={(id) => set({ paperArticleId: id })}
            />
          </Field>
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Field label="Papiergewicht (g/m²)">
            <Input
              type="number"
              min={40}
              max={300}
              value={state.paperGsm}
              onChange={(e) => set({ paperGsm: Number(e.target.value) })}
            />
          </Field>
          <Field label="Blattstärke (µm)" hint="80 g/m² ≈ 100 µm">
            <Input
              type="number"
              min={40}
              max={500}
              value={state.sheetThicknessUm}
              onChange={(e) =>
                set({ sheetThicknessUm: Number(e.target.value) })
              }
            />
          </Field>
        </div>
      </section>

      <section className="space-y-4">
        <div>
          <h2 className="text-base font-semibold">
            Buchungstext je Paketgröße
          </h2>
          <p className="text-sm text-muted-foreground">
            Optional. Der Artikelname erscheint im Kontoauszug, sonst
            „Druckservice (S)“ usw.
          </p>
        </div>
        <div className="grid gap-4 sm:grid-cols-4">
          {(
            [
              ["S", "S – Standardbrief"],
              ["K", "K – Kompaktbrief"],
              ["G", "G – Großbrief"],
              ["M", "M – Maxibrief"],
            ] as const
          ).map(([size, label]) => (
            <Field key={size} label={label}>
              <ArticleSelect
                articles={articles}
                value={state.invoiceArticles?.[size]}
                onChange={(id) => setSize(size, id)}
              />
            </Field>
          ))}
        </div>
      </section>

      <section className="space-y-4">
        <div className="flex items-end justify-between gap-4">
          <div>
            <h2 className="flex items-center gap-2 text-base font-semibold">
              Umschläge
              {state.defaultEnvelopes && (
                <Badge variant="outline">Vorgabe</Badge>
              )}
            </h2>
            <p className="text-sm text-muted-foreground">
              Manduo wählt je Auftrag den günstigsten Umschlag samt Porto, in
              den die Blätter passen. Ohne Artikel wird ein Umschlag nicht
              verwendet.
            </p>
          </div>
          <Button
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
            <PlusIcon /> Umschlag
          </Button>
        </div>
        <div className="space-y-3">
          {state.envelopes.map((e, i) => (
            <div
              key={i}
              className="grid gap-3 rounded-lg border p-3 sm:grid-cols-[2fr_1fr_1fr_1fr_1fr_1fr_2fr_auto] sm:items-end"
            >
              <Field label="Name">
                <Input
                  value={e.name}
                  onChange={(ev) => setEnvelope(i, { name: ev.target.value })}
                />
              </Field>
              <Field label="Länge (mm)">
                <Input
                  type="number"
                  value={e.lengthMm}
                  onChange={(ev) =>
                    setEnvelope(i, { lengthMm: Number(ev.target.value) })
                  }
                />
              </Field>
              <Field label="Breite (mm)">
                <Input
                  type="number"
                  value={e.widthMm}
                  onChange={(ev) =>
                    setEnvelope(i, { widthMm: Number(ev.target.value) })
                  }
                />
              </Field>
              <Field label="Gewicht (g)">
                <Input
                  inputMode="decimal"
                  defaultValue={(e.weightMg / 1000).toLocaleString("de-DE")}
                  onBlur={(ev) => {
                    const mg = parseDecimal(ev.target.value || "0", 3)
                    if (mg !== null) setEnvelope(i, { weightMg: mg })
                  }}
                />
              </Field>
              <Field label="Faltlagen">
                <Input
                  type="number"
                  min={1}
                  max={4}
                  value={e.foldLayers}
                  onChange={(ev) =>
                    setEnvelope(i, { foldLayers: Number(ev.target.value) })
                  }
                />
              </Field>
              <Field label="Max. Blätter">
                <Input
                  type="number"
                  min={1}
                  placeholder="–"
                  value={e.maxSheets ?? ""}
                  onChange={(ev) =>
                    setEnvelope(i, {
                      maxSheets: ev.target.value
                        ? Number(ev.target.value)
                        : null,
                    })
                  }
                />
              </Field>
              <Field label="Artikel (Preis)">
                <ArticleSelect
                  articles={articles}
                  value={e.articleId}
                  onChange={(id) => setEnvelope(i, { articleId: id })}
                />
              </Field>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Umschlag entfernen"
                disabled={state.envelopes.length === 1}
                onClick={() =>
                  set({
                    envelopes: state.envelopes.filter((_, idx) => idx !== i),
                  })
                }
              >
                <Trash2Icon />
              </Button>
            </div>
          ))}
        </div>
      </section>

      <div className="flex justify-end">
        <Button onClick={save} disabled={saving}>
          {saving ? "Speichert …" : "Einstellungen speichern"}
        </Button>
      </div>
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
  const [saving, setSaving] = React.useState(false)
  const setItem = (i: number, patch: Partial<PostageRate>) =>
    setItems((prev) =>
      prev.map((r, idx) => (idx === i ? { ...r, ...patch } : r))
    )

  async function save() {
    setSaving(true)
    const res = await savePostageRates(items)
    setSaving(false)
    if (res.ok) {
      setItems(res.data.items)
      toast.success("Portotabelle gespeichert.")
    } else toast.error(res.error)
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <p className="max-w-2xl text-sm text-muted-foreground">
          Je Kürzel gilt der jüngste Satz, dessen „gültig ab“ erreicht ist. So
          trägst du Preisänderungen der Post vorab ein.
          {isDefault &&
            " Angezeigt werden die Vorgaben der Deutschen Post (Stand 2026); gespeichert wird erst beim Sichern."}
        </p>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => setItems((prev) => [...prev, emptyRate()])}
          >
            <PlusIcon /> Satz
          </Button>
          <Button size="sm" onClick={save} disabled={saving}>
            {saving ? "Speichert …" : "Portotabelle speichern"}
          </Button>
        </div>
      </div>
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
            size="sm"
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
            className="h-8 w-40 font-mono text-xs"
            value={r.code}
            onChange={(e) => setItem(i, { code: e.target.value })}
          />,
          <Input
            key="label"
            className="h-8 w-44"
            value={r.label}
            onChange={(e) => setItem(i, { label: e.target.value })}
          />,
          r.kind === "letter" ? (
            <OptionSelect
              key="size"
              size="sm"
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
              className="h-8 w-20"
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
                className="h-8 w-16"
                value={r.maxLengthMm ?? ""}
                onChange={(e) =>
                  setItem(i, { maxLengthMm: Number(e.target.value) })
                }
              />
              ×
              <Input
                type="number"
                className="h-8 w-16"
                value={r.maxWidthMm ?? ""}
                onChange={(e) =>
                  setItem(i, { maxWidthMm: Number(e.target.value) })
                }
              />
              ×
              <Input
                type="number"
                step="0.5"
                className="h-8 w-16"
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
            className="h-8 w-20 text-right tabular-nums"
            defaultValue={euros(r.priceCents)}
            onBlur={(e) => {
              const cents = centsOf(e.target.value)
              if (cents !== null) setItem(i, { priceCents: cents })
            }}
          />,
          <Input
            key="from"
            type="date"
            className="h-8 w-36"
            value={r.validFrom}
            onChange={(e) => setItem(i, { validFrom: e.target.value })}
          />,
          <Button
            key="del"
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
    </div>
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
    <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
      <div className="space-y-4 rounded-lg border p-4">
        <Field label="Seiten">
          <Input
            type="number"
            min={1}
            max={2000}
            value={pages}
            onChange={(e) => setPages(Number(e.target.value))}
          />
        </Field>
        <div className="flex items-center justify-between">
          <Label htmlFor="calc-duplex">Beidseitig</Label>
          <Switch
            id="calc-duplex"
            checked={duplex}
            onCheckedChange={setDuplex}
          />
        </div>
        <div className="flex items-center justify-between">
          <Label htmlFor="calc-color">Farbe</Label>
          <Switch id="calc-color" checked={color} onCheckedChange={setColor} />
        </div>
        <Field label="Zusatzleistung">
          <OptionSelect
            className="w-full"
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
        </Field>
        <Button className="w-full" onClick={calculate}>
          <CalculatorIcon /> Berechnen
        </Button>
      </div>
      <div className="space-y-4">
        {error && (
          <p className="rounded-lg border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">
            {error}
          </p>
        )}
        {quote && (
          <>
            <div className="rounded-lg border p-4">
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
      </div>
    </div>
  )
}
