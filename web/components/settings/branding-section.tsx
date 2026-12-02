"use client"

import { Trash2Icon, UploadIcon } from "lucide-react"
import * as React from "react"

import type { BillingProfile } from "./billing-profile"
import {
  deleteBrandingLogo,
  saveBrandingSettings,
  uploadBrandingLogo,
} from "./company-branding-actions"
import { ActionForm } from "@/components/action-form"
import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import { TextField } from "@/components/field"
import { FileField } from "@/components/file-field"
import { InfoHint } from "@/components/info-hint"
import { SettingsSection } from "@/components/settings-list"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import type { Branding } from "@/lib/api"

const colorPresets = [
  "#0052CC",
  "#1D4ED8",
  "#0F766E",
  "#15803D",
  "#B45309",
  "#BE123C",
  "#4338CA",
  "#111827",
]

function ColorPickerField({
  name,
  label,
  value,
  onChange,
  hint,
}: {
  name: string
  label: string
  value: string
  onChange: (hex: string) => void
  hint?: string
}) {
  const safePicker = /^#[0-9A-Fa-f]{6}$/.test(value) ? value : "#0052CC"
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-1">
        <Label htmlFor={`color-${name}`}>{label}</Label>
        {hint && <InfoHint title={label} content={hint} />}
      </div>
      <div className="flex items-center gap-2">
        <input
          id={`color-${name}`}
          type="color"
          value={safePicker}
          onChange={(e) => onChange(e.target.value.toUpperCase())}
          className="h-9 w-11 cursor-pointer rounded-md border bg-background p-0.5"
          aria-label={`${label} auswählen`}
        />
        <Input
          name={name}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder="#0052CC"
          className="font-mono"
        />
      </div>
      <div className="flex flex-wrap gap-1.5">
        {colorPresets.map((hex) => (
          <button
            key={hex}
            type="button"
            onClick={() => onChange(hex)}
            className="size-5 rounded-full border border-black/15 transition-transform hover:scale-110"
            style={{ backgroundColor: hex }}
            title={hex}
            aria-label={`Farbe ${hex} wählen`}
          />
        ))}
      </div>
    </div>
  )
}

export function BrandingSection({
  branding,
  profile,
  ourRef,
}: {
  branding: Branding
  profile: BillingProfile | null
  ourRef?: string | null
}) {
  const [accent, setAccent] = React.useState(branding.accent || "#0052CC")
  const [secondary, setSecondary] = React.useState(
    branding.secondary || "#111827"
  )
  const [senderLine, setSenderLine] = React.useState(branding.senderLine || "")
  const [showFoldMarks, setShowFoldMarks] = React.useState(
    branding.showFoldMarks ?? true
  )

  const logoSrc = branding.hasUploadedLogo
    ? `/settings/branding/logo?v=${encodeURIComponent(branding.logoMime || "1")}`
    : branding.logoUrl || null

  const liveBranding: Branding = {
    ...branding,
    accent,
    secondary,
    senderLine,
    showFoldMarks,
  }

  return (
    <div className="flex w-full flex-col gap-6">
      <div className="grid w-full grid-cols-1 gap-6 xl:grid-cols-[1fr_1.05fr]">
        <div className="flex flex-col gap-6">
          <SettingsSection
            title="Logo hochladen"
            description="Direkter Upload für Briefbögen, Angebote, Rechnungen, Geschäftsbriefe und Kundenportal (PNG oder JPEG für PDF-Einbettung empfohlen, max. 2 MB)."
          >
            <div className="flex flex-col gap-4 rounded-xl border bg-card p-6">
              {logoSrc && (
                <div className="flex items-center justify-between gap-4 rounded-md border bg-muted/30 p-3">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={logoSrc}
                    alt="Mandanten-Logo"
                    className="max-h-12 max-w-44 object-contain"
                  />
                  {branding.hasUploadedLogo && (
                    <ActionForm
                      action={deleteBrandingLogo}
                      submit="Logo entfernen"
                      icon={<Trash2Icon />}
                      variant="destructive"
                      size="sm"
                      confirm="Hochgeladenes Logo wirklich entfernen?"
                    />
                  )}
                </div>
              )}
              <ActionForm
                action={uploadBrandingLogo}
                submit={
                  <>
                    <UploadIcon /> Logo hochladen
                  </>
                }
                className="flex flex-col gap-3"
              >
                <FileField
                  accept="image/png,image/jpeg,image/webp,image/svg+xml"
                  required
                />
              </ActionForm>
            </div>
          </SettingsSection>

          <SettingsSection
            title="Farben & Briefbogen (DIN 5008)"
            description="Akzentfarbe (u. a. für die 4-spaltige Fußzeile und das Portal), Textfarbe und Briefbogen-Optionen."
          >
            <ActionForm
              key={`${branding.accent}-${branding.secondary}-${branding.logoUrl}-${branding.senderLine}-${String(branding.showFoldMarks)}`}
              action={saveBrandingSettings}
              submit="Branding speichern"
              className="flex w-full flex-col gap-5 rounded-xl border bg-card p-6"
            >
              <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
                <ColorPickerField
                  name="accent"
                  label="Marken- & Akzentfarbe"
                  value={accent}
                  onChange={setAccent}
                  hint="Wird u. a. für die 4-spaltige Fußzeile in PDFs und das Portal verwendet."
                />
                <ColorPickerField
                  name="secondary"
                  label="Text- & Sekundärfarbe"
                  value={secondary}
                  onChange={setSecondary}
                  hint="Grundfarbe für Überschriften, Tabellen und Brieftexte."
                />
              </div>

              <TextField
                name="senderLine"
                label="Absenderzeile im Fensterumschlag (optional)"
                value={senderLine}
                onChange={(e) => setSenderLine(e.target.value)}
                placeholder="Leer lassen für automatische Absenderzeile aus den Unternehmensdaten"
              />

              <TextField
                name="logoUrl"
                label="Externe Logo-URL (optional, falls kein direkter Upload genutzt wird)"
                type="url"
                defaultValue={branding.logoUrl}
                placeholder="https://cdn.beispiel.de/logo.png"
              />

              <label className="flex items-center gap-2 text-sm">
                <Checkbox
                  name="showFoldMarks"
                  checked={showFoldMarks}
                  onCheckedChange={(checked) =>
                    setShowFoldMarks(Boolean(checked))
                  }
                />
                <span>
                  DIN-5008-Falz- und Lochmarken am linken Dokumentrand anzeigen
                </span>
              </label>
            </ActionForm>
          </SettingsSection>
        </div>

        {/* Live DIN-5008 Briefbogen-Vorschau (1:1 identisch mit Rechnungen, Angeboten & Briefen) */}
        <SettingsSection
          title="Live-Vorschau Briefbogen (DIN 5008)"
          description="So erscheinen Angebote, Rechnungen, Mahnungen, Lieferscheine und Geschäftsbriefe."
        >
          <A4SheetPreview
            branding={liveBranding}
            profile={profile}
            senderLine={senderLine.trim() || undefined}
            recipient={
              <>
                <p className="font-medium">Musterkunde GmbH</p>
                <p>Musterstraße 12</p>
                <p>10115 Berlin</p>
                <p>Deutschland</p>
              </>
            }
            metaRows={[
              { label: "Rechnungs-Nr.", value: "RE-2026-1015" },
              { label: "Rechnungsdatum", value: "26.11.2026" },
              { label: "Ihre Kundennummer", value: "KD-1004" },
              ...(profile?.contact || branding.ownerName
                ? [
                    {
                      label: "Ihr Ansprechpartner",
                      value: profile?.contact || branding.ownerName,
                    },
                  ]
                : []),
              ...(ourRef ? [{ label: "Unser Zeichen", value: ourRef }] : []),
            ]}
          >
            <h3 className="text-[19px] font-bold tracking-tight">
              Rechnung Nr. RE-2026-1015
            </h3>
            <p className="mt-4">
              Sehr geehrte Damen und Herren,
              <br />
              <br />
              vielen Dank für Ihren Auftrag und das damit verbundene Vertrauen!
              Hiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:
            </p>
            <div className="mt-6">
              <div className="grid grid-cols-[1fr_72px_92px_92px] gap-2 border-b border-slate-700 pb-1.5 text-[11.5px] font-medium">
                <span>Beschreibung</span>
                <span className="text-right">Menge</span>
                <span className="text-right">Einzelpreis</span>
                <span className="text-right">Gesamtpreis</span>
              </div>
              <div className="grid grid-cols-[1fr_72px_92px_92px] gap-2 border-b border-slate-700 py-3 text-[11.5px]">
                <span>1. Beratung &amp; Umsetzung</span>
                <span className="text-right">pauschal</span>
                <span className="text-right tabular-nums">1.000,00 EUR</span>
                <span className="text-right tabular-nums">1.000,00 EUR</span>
              </div>
              <div className="mt-3 flex justify-between text-[12px]">
                <span>Gesamtbetrag netto</span>
                <span className="tabular-nums">1.000,00 EUR</span>
              </div>
              <div className="mt-1 flex justify-between text-[12px]">
                <span>Gesamtbetrag brutto</span>
                <span className="font-bold tabular-nums">1.000,00 EUR</span>
              </div>
            </div>
          </A4SheetPreview>
        </SettingsSection>
      </div>
    </div>
  )
}
