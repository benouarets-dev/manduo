"use client"

import {
  AlertTriangleIcon,
  CalendarIcon,
  DownloadIcon,
  ShieldCheckIcon,
} from "lucide-react"
import * as React from "react"

import type { BillingProfile } from "./billing-profile"
import {
  saveEstimatedProfitTax,
  saveTaxSettings,
} from "./company-branding-actions"
import { ActionForm } from "@/components/action-form"
import { TextField } from "@/components/field"
import { InfoHint } from "@/components/info-hint"
import { SettingsSection } from "@/components/settings-list"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { formatDateTime } from "@/lib/dates"
import { centsToInput, formatCents } from "@/lib/money"

function RadioCard({
  selected,
  onClick,
  title,
  subtitle,
}: {
  selected: boolean
  onClick: () => void
  title: string
  subtitle: string
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`flex w-full items-start justify-between gap-3 rounded-xl border p-4 text-left transition-all ${
        selected
          ? "border-primary bg-primary/[0.04] ring-2 ring-primary/20"
          : "border-border bg-background hover:border-foreground/25 hover:bg-muted/20"
      }`}
    >
      <div className="min-w-0">
        <div className="text-sm font-semibold text-foreground">{title}</div>
        <div className="mt-0.5 text-xs text-muted-foreground">{subtitle}</div>
      </div>
      <span
        className={`mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border-2 transition-colors ${
          selected ? "border-primary" : "border-muted-foreground/40"
        }`}
      >
        {selected && <span className="size-2 rounded-full bg-primary" />}
      </span>
    </button>
  )
}

function ProgressBar({ current, limit }: { current: number; limit: number }) {
  const pct = limit > 0 ? Math.min(100, Math.round((current / limit) * 100)) : 0
  const exceeded = current > limit
  const warn = !exceeded && pct >= 80
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
      <div
        className={`h-full transition-all ${
          exceeded
            ? "bg-destructive"
            : warn
              ? "bg-muted-foreground"
              : "bg-primary"
        }`}
        style={{ width: `${pct}%` }}
      />
    </div>
  )
}

const MONTHS = [
  "01 – Januar",
  "02 – Februar",
  "03 – März",
  "04 – April",
  "05 – Mai",
  "06 – Juni",
  "07 – Juli",
  "08 – August",
  "09 – September",
  "10 – Oktober",
  "11 – November",
  "12 – Dezember",
] as const

function exportRangeFor(
  granularity: "year" | "quarter" | "month",
  year: number,
  quarter: number,
  month: number
): { from: string; to: string } {
  if (granularity === "year") {
    return { from: `${year}-01-01`, to: `${year}-12-31` }
  }
  if (granularity === "quarter") {
    const startMonth = (quarter - 1) * 3 + 1
    const endMonth = startMonth + 2
    const lastDay = new Date(year, endMonth, 0).getDate()
    return {
      from: `${year}-${String(startMonth).padStart(2, "0")}-01`,
      to: `${year}-${String(endMonth).padStart(2, "0")}-${String(lastDay).padStart(2, "0")}`,
    }
  }
  const lastDay = new Date(year, month, 0).getDate()
  return {
    from: `${year}-${String(month).padStart(2, "0")}-01`,
    to: `${year}-${String(month).padStart(2, "0")}-${String(lastDay).padStart(2, "0")}`,
  }
}

export function TaxSection({ profile }: { profile: BillingProfile | null }) {
  const currentYear = new Date().getFullYear()
  const [taxRegime, setTaxRegime] = React.useState<
    "standard" | "small_business"
  >(profile?.taxRegime === "small_business" ? "small_business" : "standard")
  const [profitMethod, setProfitMethod] = React.useState<"eur" | "guv">(
    profile?.profitMethod === "guv" ? "guv" : "eur"
  )
  const [defaultVatRate, setDefaultVatRate] = React.useState<string>(
    profile?.taxRegime === "small_business"
      ? "0"
      : String(profile?.defaultVatRate ?? 1900)
  )
  const [chartOfAccounts, setChartOfAccounts] = React.useState<
    "SKR04" | "SKR03"
  >(profile?.chartOfAccounts === "SKR03" ? "SKR03" : "SKR04")
  const [priceInputMode, setPriceInputMode] = React.useState<"net" | "gross">(
    profile?.priceInputMode === "net" ? "net" : "gross"
  )

  // Betriebsprüfung Z3 Export Zeitraum
  const [exportGranularity, setExportGranularity] = React.useState<
    "year" | "quarter" | "month"
  >("year")
  const [exportYear, setExportYear] = React.useState(currentYear)
  const [exportQuarter, setExportQuarter] = React.useState(1)
  const [exportMonth, setExportMonth] = React.useState(
    new Date().getMonth() + 1
  )

  const sb = profile?.smallBusinessStatus ?? null
  const z3Range = exportRangeFor(
    exportGranularity,
    exportYear,
    exportQuarter,
    exportMonth
  )
  const z3Href = `/settings/gobd-export?from=${z3Range.from}&to=${z3Range.to}`

  const years = [currentYear, currentYear - 1, currentYear - 2, currentYear - 3]

  return (
    <SettingsSection title="Buchhaltung & Steuer">
      <div className="flex w-full flex-col gap-5">
        <section
          aria-labelledby="profit-tax-title"
          className="space-y-3 rounded-xl border bg-card p-5"
        >
          <h3 id="profit-tax-title" className="text-sm font-semibold">
            Steuerschätzung für die Gewinnübersicht
          </h3>
          <ActionForm
            key={profile?.estimatedProfitTaxBps ?? 0}
            action={saveEstimatedProfitTax}
            submit="Steuersatz speichern"
            variant="outline"
            className="flex flex-wrap items-end gap-3"
          >
            <TextField
              name="estimatedProfitTaxRate"
              label="Voraussichtliche Steuern auf Gewinn (%)"
              hint="Der Satz wird auf den positiven Nettogewinn angewendet. Bei 0 % sind beide Gewinnwerte gleich."
              defaultValue={centsToInput(profile?.estimatedProfitTaxBps ?? 0)}
              placeholder="z. B. 30"
              inputMode="decimal"
              className="max-w-xs"
            />
          </ActionForm>
        </section>

        {profile?.smallBusinessAutoSwitchedAt && (
          <Alert variant="destructive">
            <AlertTriangleIcon className="size-4" />
            <AlertTitle>
              Automatische Umstellung auf Regelbesteuerung am{" "}
              {formatDateTime(profile.smallBusinessAutoSwitchedAt)}
            </AlertTitle>
            <AlertDescription>
              {profile.smallBusinessAutoSwitchReason ||
                "Eine gesetzliche Umsatzgrenze nach § 19 UStG wurde überschritten."}
            </AlertDescription>
          </Alert>
        )}

        <ActionForm
          key={`${profile?.taxRegime ?? ""}-${profile?.vatId ?? ""}-${profile?.taxNumber ?? ""}-${profile?.chartOfAccounts ?? ""}-${profile?.profitMethod ?? ""}-${profile?.priceInputMode ?? ""}`}
          action={saveTaxSettings}
          submit="Speichern"
          className="flex w-full flex-col gap-5"
        >
          {/* Bestehende Unternehmensdaten unverändert mitsenden */}
          <input type="hidden" name="name" value={profile?.name ?? ""} />
          <input type="hidden" name="street" value={profile?.street ?? ""} />
          <input
            type="hidden"
            name="postalCode"
            value={profile?.postalCode ?? ""}
          />
          <input type="hidden" name="city" value={profile?.city ?? ""} />
          <input type="hidden" name="contact" value={profile?.contact ?? ""} />
          <input type="hidden" name="email" value={profile?.email ?? ""} />
          <input type="hidden" name="phone" value={profile?.phone ?? ""} />
          <input type="hidden" name="iban" value={profile?.iban ?? ""} />

          {/* Radio-Card-Werte */}
          <input type="hidden" name="taxRegime" value={taxRegime} />
          <input type="hidden" name="profitMethod" value={profitMethod} />
          <input
            type="hidden"
            name="defaultVatRate"
            value={taxRegime === "small_business" ? "0" : defaultVatRate}
          />
          <input type="hidden" name="chartOfAccounts" value={chartOfAccounts} />
          <input type="hidden" name="priceInputMode" value={priceInputMode} />

          {/* Karte 1: Steuer- & Registerdaten, Umsatzsteuer, Gewinnermittlung */}
          <div className="flex flex-col gap-5 rounded-xl border bg-card p-6">
            <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
              <TextField
                name="vatId"
                label="Umsatzsteuer-ID"
                defaultValue={profile?.vatId ?? ""}
                placeholder="z. B. DE123456789"
                hint="Deine Umsatzsteuer-Identifikationsnummer vom Bundeszentralamt für Steuern (beginnt mit DE)."
              />
              <TextField
                name="taxNumber"
                label="Steuernummer"
                defaultValue={profile?.taxNumber ?? ""}
                placeholder="z. B. 220/204/10381"
                hint="Deine Steuernummer findest du oben links auf deinem letzten Steuerbescheid vom Finanzamt."
              />
            </div>

            <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
              <TextField
                name="registryCourt"
                label="Amtsgericht"
                defaultValue={profile?.registryCourt ?? ""}
                placeholder="z. B. Amtsgericht Berlin (Charlottenburg)"
                hint="Pflichtangabe für im Handelsregister eingetragene Unternehmen (GmbH, UG, OHG, KG, e. K.)."
              />
              <TextField
                name="commercialRegisterNumber"
                label="Handelsregister-Nr."
                defaultValue={profile?.commercialRegisterNumber ?? ""}
                placeholder="z. B. HRB 123456"
                hint="Deine Registernummer beim zuständigen Registergericht (z. B. HRA oder HRB)."
              />
            </div>

            {/* Umsatzsteuer Radio Cards */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-medium">
                <span>Umsatzsteuer</span>
                <InfoHint
                  title="Umsatzsteuerregelung"
                  content="Wähle Regelbesteuerung (Standard), wenn du Umsatzsteuer ausweist, oder Kleinunternehmer (§ 19 UStG), wenn du von der Umsatzsteuer befreit bist."
                />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <RadioCard
                  selected={taxRegime === "standard"}
                  onClick={() => {
                    setTaxRegime("standard")
                    if (defaultVatRate === "0") setDefaultVatRate("1900")
                  }}
                  title="Standard"
                  subtitle="19 %"
                />
                <RadioCard
                  selected={taxRegime === "small_business"}
                  onClick={() => {
                    setTaxRegime("small_business")
                    setDefaultVatRate("0")
                  }}
                  title="Kleinunternehmer"
                  subtitle="Keine Umsatzsteuer"
                />
              </div>
            </div>

            {/* Gewinnermittlung Radio Cards */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-medium">
                <span>Gewinnermittlung</span>
                <InfoHint
                  title="Art der Gewinnermittlung"
                  content="EÜR (Einnahmen-Überschuss-Rechnung) ist der Standard für Freiberufler und Einzelunternehmen. GuV (Bilanzierung) gilt für Kapitalgesellschaften wie GmbH oder UG."
                />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <RadioCard
                  selected={profitMethod === "eur"}
                  onClick={() => setProfitMethod("eur")}
                  title="EÜR"
                  subtitle="Standard"
                />
                <RadioCard
                  selected={profitMethod === "guv"}
                  onClick={() => setProfitMethod("guv")}
                  title="GuV"
                  subtitle="Kapitalgesellschaften & Spezialfälle"
                />
              </div>
            </div>

            {/* § 19 UStG Detailfelder & Fortschritt (nur bei Kleinunternehmer) */}
            {taxRegime === "small_business" && (
              <div className="space-y-4 border-t pt-4">
                {sb && (
                  <div className="rounded-xl bg-muted/40 p-4">
                    <div className="mb-3 flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 text-xs font-semibold">
                        <ShieldCheckIcon className="size-4 text-primary" />
                        <span>§ 19 UStG Umsatzüberwachung ({sb.year})</span>
                      </div>
                      <Badge variant="secondary">Kleinunternehmer aktiv</Badge>
                    </div>
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                      <div className="space-y-1.5">
                        <div className="flex justify-between text-xs">
                          <span className="text-muted-foreground">
                            Vorjahr ({sb.priorYear}) · Grenze{" "}
                            {formatCents(sb.priorYearLimitCents)}
                          </span>
                          <span className="font-medium tabular-nums">
                            {formatCents(sb.priorYearNetCents)}
                          </span>
                        </div>
                        <ProgressBar
                          current={sb.priorYearNetCents}
                          limit={sb.priorYearLimitCents}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <div className="flex justify-between text-xs">
                          <span className="text-muted-foreground">
                            Laufend ({sb.year}) · Grenze{" "}
                            {formatCents(sb.currentYearLimitCents)}
                          </span>
                          <span className="font-medium tabular-nums">
                            {formatCents(sb.currentYearNetCents)}
                          </span>
                        </div>
                        <ProgressBar
                          current={sb.currentYearNetCents}
                          limit={sb.currentYearLimitCents}
                        />
                      </div>
                    </div>
                  </div>
                )}

                <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-3">
                  <TextField
                    name="foundedYear"
                    label="Gründungsjahr"
                    defaultValue={
                      profile?.foundedYear ? String(profile.foundedYear) : ""
                    }
                    placeholder="z. B. 2026"
                    hint="Im Gründungsjahr gilt die 25.000-€-Grenze sofort."
                  />
                  <TextField
                    name="priorYearExternalTurnover"
                    label="Externe Vorjahresumsätze (€)"
                    defaultValue={
                      profile?.priorYearExternalTurnoverCents
                        ? centsToInput(profile.priorYearExternalTurnoverCents)
                        : ""
                    }
                    placeholder="0,00"
                  />
                  <TextField
                    name="currentYearExternalTurnover"
                    label="Externe Umsätze laufend (€)"
                    defaultValue={
                      profile?.currentYearExternalTurnoverCents
                        ? centsToInput(profile.currentYearExternalTurnoverCents)
                        : ""
                    }
                    placeholder="0,00"
                  />
                </div>
              </div>
            )}
          </div>

          {/* Karte 2: Standard USt, Kontenrahmen SKR04/SKR03, Preis-Eingabe, Protokoll & Z3-Export */}
          <div className="flex flex-col gap-5 rounded-xl border bg-card p-6">
            {/* Standard Umsatzsteuersatz */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-medium">
                <span>Standard Umsatzsteuersatz</span>
                <InfoHint
                  title="Standard Umsatzsteuersatz"
                  content="Wird bei neuen Angeboten, Rechnungen und Belegen vorausgewählt. Bei Kleinunternehmern gilt automatisch 0 %."
                />
              </div>
              <div className="w-56">
                <Select
                  disabled={taxRegime === "small_business"}
                  value={
                    taxRegime === "small_business" ? "__none__" : defaultVatRate
                  }
                  onValueChange={(v) => {
                    if (v && v !== "__none__") setDefaultVatRate(v)
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="---" />
                  </SelectTrigger>
                  <SelectContent>
                    {taxRegime === "small_business" && (
                      <SelectItem value="__none__">---</SelectItem>
                    )}
                    <SelectItem value="1900">19 % (Regelsteuersatz)</SelectItem>
                    <SelectItem value="700">7 % (Ermäßigt)</SelectItem>
                    <SelectItem value="0">0 %</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            {/* Kontenrahmen SKR04 / SKR03 */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-medium">
                <span>Kontenrahmen</span>
                <InfoHint
                  title="DATEV-Kontenrahmen (SKR04 / SKR03)"
                  content="Bestimmt die Buchhaltungs-Kontonummern in der Belegerfassung und im DATEV-Export. SKR04 ist am Jahresabschluss orientiert, SKR03 an den Unternehmensabläufen."
                />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <RadioCard
                  selected={chartOfAccounts === "SKR04"}
                  onClick={() => setChartOfAccounts("SKR04")}
                  title="SKR04"
                  subtitle="angelehnt an Jahresabschluss"
                />
                <RadioCard
                  selected={chartOfAccounts === "SKR03"}
                  onClick={() => setChartOfAccounts("SKR03")}
                  title="SKR03"
                  subtitle="angelehnt an Unternehmensabläufe"
                />
              </div>
            </div>

            {/* Eingabe von Preisen in... */}
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-medium">
                <span>Eingabe von Preisen in…</span>
                <InfoHint
                  title="Standard-Preiseingabe"
                  content="Legt fest, ob Beträge bei neuen Belegen standardmäßig als Netto (zzgl. USt) oder Brutto (inkl. USt) eingegeben werden."
                />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <RadioCard
                  selected={priceInputMode === "net"}
                  onClick={() => setPriceInputMode("net")}
                  title="Netto"
                  subtitle="zzgl. USt"
                />
                <RadioCard
                  selected={priceInputMode === "gross"}
                  onClick={() => setPriceInputMode("gross")}
                  title="Brutto"
                  subtitle="inkl. USt"
                />
              </div>
            </div>

            {/* Änderungsprotokoll */}
            <div className="space-y-2 border-t pt-5">
              <div className="flex items-center gap-1.5 text-sm font-semibold">
                <span>Änderungsprotokoll</span>
                <InfoHint
                  title="GoBD-Änderungsprotokoll"
                  content="Vollständiges, manipulationssicheres Audit-Protokoll aller Änderungen an deinen Buchhaltungs- und Steuereinstellungen."
                />
              </div>
              <div>
                <Button
                  variant="outline"
                  nativeButton={false}
                  render={<a href="/settings/audit-export" download />}
                >
                  <DownloadIcon className="size-4" />
                  Protokoll herunterladen
                </Button>
              </div>
            </div>

            {/* Datenexport bei Betriebsprüfung (Z3-Format) */}
            <div className="space-y-3 border-t pt-5">
              <div>
                <div className="flex items-center gap-1.5 text-sm font-semibold">
                  <span>Datenexport bei Betriebsprüfung</span>
                  <InfoHint
                    title="GoBD / GDPdU Z3-Export"
                    content="Offizieller Export im gesetzlich vorgeschriebenen Z3-Format inkl. index.xml, CSV-Tabellen und Belegarchiv für das Finanzamt."
                  />
                </div>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  Offizieller Export im gesetzlich vorgeschriebenen Z3-Format.
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                <div className="inline-flex h-9 items-center rounded-lg border bg-muted/40 p-0.5">
                  {(
                    [
                      ["year", "Jahr"],
                      ["quarter", "Quartal"],
                      ["month", "Monat"],
                    ] as const
                  ).map(([key, label]) => (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setExportGranularity(key)}
                      className={`h-full rounded-md px-3 text-sm font-medium transition-colors ${
                        exportGranularity === key
                          ? "bg-background text-foreground shadow-xs"
                          : "text-muted-foreground hover:text-foreground"
                      }`}
                    >
                      {label}
                    </button>
                  ))}
                </div>

                <div className="flex items-center gap-2">
                  <Select
                    value={String(exportYear)}
                    onValueChange={(v) =>
                      v && setExportYear(Number.parseInt(v, 10))
                    }
                  >
                    <SelectTrigger className="w-32">
                      <CalendarIcon className="size-4 text-muted-foreground" />
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {years.map((y) => (
                        <SelectItem key={y} value={String(y)}>
                          {y}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>

                  {exportGranularity === "quarter" && (
                    <Select
                      value={String(exportQuarter)}
                      onValueChange={(v) =>
                        v && setExportQuarter(Number.parseInt(v, 10))
                      }
                    >
                      <SelectTrigger className="w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="1">Q1 (Jan–Mär)</SelectItem>
                        <SelectItem value="2">Q2 (Apr–Jun)</SelectItem>
                        <SelectItem value="3">Q3 (Jul–Sep)</SelectItem>
                        <SelectItem value="4">Q4 (Okt–Dez)</SelectItem>
                      </SelectContent>
                    </Select>
                  )}

                  {exportGranularity === "month" && (
                    <Select
                      value={String(exportMonth)}
                      onValueChange={(v) =>
                        v && setExportMonth(Number.parseInt(v, 10))
                      }
                    >
                      <SelectTrigger className="w-40">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {MONTHS.map((label, idx) => (
                          <SelectItem key={label} value={String(idx + 1)}>
                            {label}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                </div>
              </div>

              <div>
                <Button
                  variant="outline"
                  nativeButton={false}
                  render={<a href={z3Href} download />}
                >
                  <DownloadIcon className="size-4" />
                  Export herunterladen
                </Button>
              </div>
            </div>
          </div>
        </ActionForm>
      </div>
    </SettingsSection>
  )
}
