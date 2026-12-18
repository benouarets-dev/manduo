"use client"

import * as React from "react"

import type { BillingProfile } from "./billing-profile"
import { saveCompanySettings } from "./company-branding-actions"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import type { Branding } from "@/lib/api"

const legalForms = [
  {
    value: "einzelunternehmen",
    label: "Einzelunternehmen",
    ownerLabel: "Inhaber/-in",
    register: false,
  },
  {
    value: "freiberufler",
    label: "Freiberufler / Selbstständig",
    ownerLabel: "Inhaber/-in",
    register: false,
  },
  {
    value: "gbr",
    label: "GbR (Gesellschaft bürgerlichen Rechts)",
    ownerLabel: "Gesellschafter",
    register: false,
  },
  {
    value: "ug",
    label: "UG (haftungsbeschränkt)",
    ownerLabel: "Geschäftsführung",
    register: true,
  },
  {
    value: "gmbh",
    label: "GmbH",
    ownerLabel: "Geschäftsführung",
    register: true,
  },
  {
    value: "gmbh_co_kg",
    label: "GmbH & Co. KG",
    ownerLabel: "Geschäftsführung",
    register: true,
  },
  {
    value: "ag",
    label: "AG (Aktiengesellschaft)",
    ownerLabel: "Vorstand",
    register: true,
  },
  { value: "ohg", label: "OHG", ownerLabel: "Gesellschafter", register: true },
  {
    value: "kg",
    label: "KG",
    ownerLabel: "Persönlich haftender Gesellschafter",
    register: true,
  },
  {
    value: "partg",
    label: "PartG / PartG mbB",
    ownerLabel: "Partner",
    register: true,
  },
  {
    value: "verein",
    label: "Eingetragener Verein (e. V.)",
    ownerLabel: "Vorstand",
    register: true,
  },
] as const

export function CompanySection({
  profile,
  branding,
}: {
  profile: BillingProfile | null
  branding: Branding
}) {
  const [legalForm, setLegalForm] = React.useState(
    branding.legalForm || "einzelunternehmen"
  )
  const formMeta =
    legalForms.find((f) => f.value === legalForm) ?? legalForms[0]

  return (
    <SettingsSection
      title="Unternehmensdaten & Bankverbindung"
      description="Allgemeine Stammdaten, Rechtsform, Ansprechpartner und Bankverbindung für Angebote, Rechnungen, Lieferscheine, Mahnungen und Geschäftsbriefe (DIN 5008)."
    >
      <ActionForm
        key={`${profile?.name ?? ""}-${branding.legalForm}-${branding.ownerName}-${branding.bankName}-${branding.bic}-${branding.website}`}
        action={saveCompanySettings}
        submit="Unternehmensdaten speichern"
        className="flex w-full flex-col gap-5 rounded-xl border bg-card p-6"
      >
        {/* Bestehende Steuereinstellungen beim Speichern der Unternehmensdaten erhalten */}
        <input type="hidden" name="vatId" value={profile?.vatId ?? ""} />
        <input
          type="hidden"
          name="taxNumber"
          value={profile?.taxNumber ?? ""}
        />
        <input
          type="hidden"
          name="taxRegime"
          value={profile?.taxRegime ?? "standard"}
        />
        <input
          type="hidden"
          name="defaultVatRate"
          value={String(profile?.defaultVatRate ?? 1900)}
        />
        <input
          type="hidden"
          name="foundedYear"
          value={profile?.foundedYear ? String(profile.foundedYear) : ""}
        />
        <input
          type="hidden"
          name="priorYearExternalTurnoverCents"
          value={String(profile?.priorYearExternalTurnoverCents ?? 0)}
        />
        <input
          type="hidden"
          name="currentYearExternalTurnoverCents"
          value={String(profile?.currentYearExternalTurnoverCents ?? 0)}
        />

        <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
          <TextField
            name="name"
            label="Unternehmensname / Firmenbezeichnung"
            autoComplete="organization"
            defaultValue={profile?.name ?? ""}
            placeholder="z. B. Benouarets DigITal"
            required
          />
          <SelectField
            name="legalForm"
            label="Rechtsform"
            value={legalForm}
            onValueChange={(value) => setLegalForm(value)}
            hint="Bestimmt automatisch die Pflichtangabe in der Dokumenten-Fußzeile (z. B. Inhaber/-in vs. Geschäftsführung)."
          >
            {legalForms.map((f) => (
              <option key={f.value} value={f.value}>
                {f.label}
              </option>
            ))}
          </SelectField>
        </div>

        <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
          <TextField
            name="ownerName"
            label={formMeta.ownerLabel}
            defaultValue={branding.ownerName || profile?.contact || ""}
            placeholder="z. B. Björn Benouarets"
            required
          />
          <TextField
            name="contact"
            label="Standard-Ansprechpartner auf Dokumenten"
            defaultValue={profile?.contact || branding.ownerName || ""}
            placeholder="z. B. Björn Benouarets"
            required
          />
        </div>

        {formMeta.register && (
          <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
            <TextField
              name="commercialRegister"
              label="Handelsregister-Nr."
              defaultValue={branding.commercialRegister}
              placeholder="z. B. HRB 12345"
            />
            <TextField
              name="registerCourt"
              label="Registergericht"
              defaultValue={branding.registerCourt}
              placeholder="z. B. Amtsgericht Ansbach"
            />
          </div>
        )}

        <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-[2fr_1fr_1.5fr]">
          <TextField
            name="street"
            autoComplete="street-address"
            label="Straße und Hausnummer"
            defaultValue={profile?.street ?? ""}
            placeholder="Ansbacher Straße 26c"
            required
          />
          <TextField
            name="postalCode"
            autoComplete="postal-code"
            label="PLZ"
            defaultValue={profile?.postalCode ?? ""}
            placeholder="91710"
            required
          />
          <TextField
            name="city"
            autoComplete="address-level2"
            label="Ort"
            defaultValue={profile?.city ?? ""}
            placeholder="Gunzenhausen"
            required
          />
        </div>

        <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-3">
          <TextField
            name="phone"
            autoComplete="tel"
            label="Telefon"
            type="tel"
            defaultValue={profile?.phone ?? ""}
            placeholder="+49 1529 2604752"
            required
          />
          <TextField
            name="email"
            autoComplete="email"
            label="E-Mail"
            type="email"
            defaultValue={profile?.email ?? ""}
            placeholder="info@benouarets.digital"
            required
          />
          <TextField
            name="website"
            autoComplete="url"
            label="Website"
            type="text"
            defaultValue={branding.website}
            placeholder="https://benouarets.digital"
          />
        </div>

        <div className="pt-2">
          <h3 className="mb-3 text-sm font-semibold">Bankverbindung</h3>
          <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-3">
            <TextField
              name="bankName"
              label="Bankname"
              defaultValue={branding.bankName}
              placeholder="z. B. FINOM PAYMENTS"
            />
            <TextField
              name="iban"
              label="IBAN"
              defaultValue={profile?.iban ?? ""}
              placeholder="DE31 1001 8000 0408 8543 94"
              required
            />
            <TextField
              name="bic"
              label="BIC"
              defaultValue={branding.bic}
              placeholder="z. B. FNOMDEB2"
            />
          </div>
        </div>
      </ActionForm>
    </SettingsSection>
  )
}
