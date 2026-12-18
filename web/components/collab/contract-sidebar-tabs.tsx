"use client"

import { PlusIcon, SparklesIcon, Trash2Icon } from "lucide-react"
import * as React from "react"

import { Textarea } from "@/components/ui/textarea"
import { DateInput } from "@/components/ui/date-input"
import { FolderPickerField } from "./document-explorer"
import {
  SearchableCombobox,
  StudioField,
  studioInputClass,
  StudioSection,
  SwitchRow,
} from "@/components/documents/studio-controls"
import { Button } from "@/components/ui/button"
import type { DocumentFolder } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"
import type { ContractCustomerOption } from "./contract-dialog"
import { CONTRACT_PRESETS, type ContractPreset } from "./contract-presets"
import {
  BUILTIN_PLACEHOLDERS,
  type ContractVariable,
} from "./contract-placeholders"

/** Reiter „Allgemein“: Vertragsdaten sowie Zuordnung und Ablage. */
export function ContractGeneralTab({
  customers,
  folders,
  isTemplate,
  setIsTemplate,
  customerId,
  onSelectCustomer,
  title,
  setTitle,
  subtitle,
  setSubtitle,
  contractNumber,
  setContractNumber,
  contractDate,
  setContractDate,
  effectiveDate,
  setEffectiveDate,
  validUntil,
  setValidUntil,
  place,
  setPlace,
  partiesIntro,
  setPartiesIntro,
  folder,
  setFolder,
  retention,
  setRetention,
}: {
  customers: ContractCustomerOption[]
  folders: DocumentFolder[]
  isTemplate: boolean
  setIsTemplate: (value: boolean) => void
  customerId: string
  onSelectCustomer: (id: string) => void
  title: string
  setTitle: (value: string) => void
  subtitle: string
  setSubtitle: (value: string) => void
  contractNumber: string
  setContractNumber: (value: string) => void
  contractDate: string
  setContractDate: (value: string) => void
  effectiveDate: string
  setEffectiveDate: (value: string) => void
  validUntil: string
  setValidUntil: (value: string) => void
  place: string
  setPlace: (value: string) => void
  partiesIntro: string
  setPartiesIntro: (value: string) => void
  folder: string
  setFolder: (value: string) => void
  retention: number
  setRetention: (value: number) => void
}) {
  return (
    <>
      <StudioSection title="Vertragsdaten">
        <StudioField label="Vertragstitel" htmlFor="contract-title">
          <input
            id="contract-title"
            type="text"
            required
            maxLength={200}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="z. B. Dienstleistungsvertrag"
            className={studioInputClass}
          />
        </StudioField>

        <StudioField label="Untertitel (optional)" htmlFor="contract-subtitle">
          <input
            id="contract-subtitle"
            type="text"
            maxLength={240}
            value={subtitle}
            onChange={(e) => setSubtitle(e.target.value)}
            placeholder="z. B. Rahmenvertrag IT-Services"
            className={studioInputClass}
          />
        </StudioField>

        <div className="grid grid-cols-2 gap-3">
          {!isTemplate && (
            <StudioField label="Vertrags-Nr." htmlFor="contract-number">
              <input
                id="contract-number"
                type="text"
                maxLength={80}
                value={contractNumber}
                onChange={(e) => setContractNumber(e.target.value)}
                placeholder="VT-2026-0001"
                className={`${studioInputClass} font-mono`}
              />
            </StudioField>
          )}
          <StudioField label="Vertragsdatum" htmlFor="contract-date">
            <DateInput
              id="contract-date"
              value={contractDate}
              onValueChange={setContractDate}
              className={studioInputClass}
            />
          </StudioField>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <StudioField label="Beginn (optional)" htmlFor="contract-effective">
            <DateInput
              id="contract-effective"
              value={effectiveDate}
              onValueChange={setEffectiveDate}
              className={studioInputClass}
            />
          </StudioField>
          <StudioField
            label="Befristet bis (optional)"
            htmlFor="contract-valid"
          >
            <DateInput
              id="contract-valid"
              value={validUntil}
              onValueChange={setValidUntil}
              className={studioInputClass}
            />
          </StudioField>
        </div>

        <StudioField label="Ort" htmlFor="contract-place">
          <input
            id="contract-place"
            type="text"
            value={place}
            onChange={(e) => setPlace(e.target.value)}
            placeholder="z. B. Berlin"
            className={studioInputClass}
          />
        </StudioField>
      </StudioSection>

      <StudioSection title="Zuordnung & Ablage">
        <SwitchRow
          label="Mustervertrag"
          description="Vorlage ohne Kunden und Vertragsnummer. Daraus erzeugst du später Verträge für einzelne Kunden und sendest sie direkt zum Signieren."
          checked={isTemplate}
          onCheckedChange={setIsTemplate}
        />
        {!isTemplate && (
          <StudioField label="Kunde (optional)">
            <SearchableCombobox
              ariaLabel="Kunde auswählen"
              options={[
                { value: "", label: "Kein Kunde (interner Vertrag)" },
                ...customers.map((c) => ({
                  value: c.id,
                  label: c.name,
                  sublabel: [c.number, c.city].filter(Boolean).join(" · "),
                })),
              ]}
              value={customerId}
              onChange={onSelectCustomer}
              placeholder="Kunde auswählen …"
              searchPlaceholder="Kunde suchen …"
            />
          </StudioField>
        )}

        {(isTemplate || !customerId) && (
          <StudioField
            label="Vertragspartner-Hinweis (optional)"
            htmlFor="contract-parties-intro"
          >
            <Textarea
              id="contract-parties-intro"
              rows={2}
              value={partiesIntro}
              onChange={(e) => setPartiesIntro(e.target.value)}
              placeholder="z. B. [Name & Anschrift des Auftraggebers]"
            />
          </StudioField>
        )}

        <FolderPickerField
          folders={folders}
          defaultValue={folder}
          label="Speicherordner"
          onValueChange={setFolder}
        />

        <StudioField label="Aufbewahrungsfrist">
          <OptionSelect
            value={String(retention)}
            onValueChange={(value) => setRetention(Number(value))}
            className="w-full"
          >
            <option value="0">Keine Sperrfrist</option>
            <option value="6">6 Jahre (§ 257 HGB)</option>
            <option value="8">8 Jahre (Buchungsbelege)</option>
            <option value="10">10 Jahre (Verträge / GoBD)</option>
          </OptionSelect>
        </StudioField>
      </StudioSection>
    </>
  )
}

/** Reiter „Vorlagen“: Vertragsvorlagen, eigene und eingebaute Platzhalter. */
export function ContractTemplatesTab({
  isTemplate,
  variables,
  setVariables,
  variableErrors,
  updateVariable,
  addVariable,
  applyPreset,
  insertPlaceholder,
}: {
  isTemplate: boolean
  variables: ContractVariable[]
  setVariables: React.Dispatch<React.SetStateAction<ContractVariable[]>>
  variableErrors: string[]
  updateVariable: (index: number, patch: Partial<ContractVariable>) => void
  addVariable: () => void
  applyPreset: (preset: ContractPreset) => void
  insertPlaceholder: (key: string) => void
}) {
  return (
    <>
      <StudioSection title="Vertragsvorlagen">
        <div className="flex flex-col gap-2">
          {CONTRACT_PRESETS.map((preset) => (
            <button
              key={preset.id}
              type="button"
              onClick={() => applyPreset(preset)}
              className="flex flex-col items-start gap-0.5 rounded-lg border bg-card p-3 text-left transition-colors hover:border-primary/50 hover:bg-muted/40"
            >
              <span className="flex items-center gap-1.5 text-sm font-medium text-foreground">
                <SparklesIcon className="size-3.5 text-primary" />
                {preset.label}
              </span>
              <span className="text-xs text-muted-foreground">
                {preset.subtitle}
              </span>
            </button>
          ))}
        </div>
      </StudioSection>

      <StudioSection title="Eigene Platzhalter">
        <p className="text-xs text-muted-foreground">
          Etwa {"{{preis}}"}: Werte „vor dem Versand“ legst du fest (im Muster
          als Vorgabe), Felder „beim Signieren“ füllt der Kunde selbst aus.
        </p>
        {variables.map((v, i) => (
          <div key={i} className="space-y-2 rounded-lg border p-3">
            <div className="grid grid-cols-2 gap-2">
              <StudioField label="Name im Text">
                <input
                  type="text"
                  value={v.key}
                  onChange={(e) =>
                    updateVariable(i, {
                      key: e.target.value
                        .toLowerCase()
                        .replace(/[^a-z0-9_]/g, "_"),
                    })
                  }
                  className={`${studioInputClass} font-mono`}
                  aria-invalid={Boolean(variableErrors[i])}
                />
              </StudioField>
              <StudioField label="Bezeichnung">
                <input
                  type="text"
                  value={v.label}
                  maxLength={80}
                  onChange={(e) => updateVariable(i, { label: e.target.value })}
                  className={studioInputClass}
                />
              </StudioField>
            </div>
            {variableErrors[i] && (
              <p className="text-xs text-destructive">{variableErrors[i]}</p>
            )}
            <StudioField label="Ausgefüllt">
              <OptionSelect
                value={v.fillBy}
                onValueChange={(value) =>
                  updateVariable(i, {
                    fillBy: value === "signer" ? "signer" : "sender",
                  })
                }
                className="w-full"
              >
                <option value="sender">Vor dem Versand (von dir)</option>
                <option value="signer">Beim Signieren (vom Kunden)</option>
              </OptionSelect>
            </StudioField>
            {v.fillBy === "sender" && (
              <StudioField label={isTemplate ? "Vorgabe" : "Wert"}>
                <input
                  type="text"
                  value={v.value}
                  maxLength={500}
                  onChange={(e) => updateVariable(i, { value: e.target.value })}
                  placeholder={isTemplate ? "optional" : ""}
                  className={studioInputClass}
                />
              </StudioField>
            )}
            <div className="flex justify-between gap-2">
              <Button
                type="button"
                size="xs"
                variant="outline"
                disabled={Boolean(variableErrors[i])}
                onClick={() => insertPlaceholder(v.key)}
              >
                {`{{${v.key}}}`} einfügen
              </Button>
              <Button
                type="button"
                size="xs"
                variant="ghost"
                onClick={() =>
                  setVariables((prev) => prev.filter((_, idx) => idx !== i))
                }
              >
                <Trash2Icon className="size-3" />
                Entfernen
              </Button>
            </div>
          </div>
        ))}
        <Button type="button" size="sm" variant="outline" onClick={addVariable}>
          <PlusIcon className="size-3.5" />
          Platzhalter hinzufügen
        </Button>
      </StudioSection>

      <StudioSection title="Platzhalter einfügen">
        <div className="flex flex-wrap gap-1.5">
          {BUILTIN_PLACEHOLDERS.map((p) => (
            <Button
              key={p.key}
              type="button"
              size="xs"
              variant="outline"
              title={`{{${p.key}}}`}
              onClick={() => insertPlaceholder(p.key)}
            >
              {p.label}
            </Button>
          ))}
        </div>
      </StudioSection>
    </>
  )
}

/** Reiter „Signatur“: Unterschriftenblock, Signatur und Sichtbarkeit. */
export function ContractSignatureTab({
  isTemplate,
  customerId,
  showSignatureBlock,
  setShowSignatureBlock,
  providerRoleLabel,
  setProviderRoleLabel,
  providerSignerName,
  setProviderSignerName,
  customerRoleLabel,
  setCustomerRoleLabel,
  customerSignerName,
  setCustomerSignerName,
  signable,
  setSignable,
  visibility,
  setVisibility,
}: {
  isTemplate: boolean
  customerId: string
  showSignatureBlock: boolean
  setShowSignatureBlock: (value: boolean) => void
  providerRoleLabel: string
  setProviderRoleLabel: (value: string) => void
  providerSignerName: string
  setProviderSignerName: (value: string) => void
  customerRoleLabel: string
  setCustomerRoleLabel: (value: string) => void
  customerSignerName: string
  setCustomerSignerName: (value: string) => void
  signable: boolean
  setSignable: (value: boolean) => void
  visibility: "internal" | "customer"
  setVisibility: (value: "internal" | "customer") => void
}) {
  return (
    <>
      <StudioSection title="Unterschriftenblock">
        <SwitchRow
          label="Unterschriftenblock am Ende anzeigen"
          description="Zweispaltige Unterschriftszeilen für beide Vertragsparteien."
          checked={showSignatureBlock}
          onCheckedChange={setShowSignatureBlock}
        />

        {showSignatureBlock && (
          <div className="space-y-3 pt-1">
            <div className="grid grid-cols-2 gap-3">
              <StudioField label="Rolle Partei 1">
                <input
                  type="text"
                  value={providerRoleLabel}
                  onChange={(e) => setProviderRoleLabel(e.target.value)}
                  className={studioInputClass}
                />
              </StudioField>
              <StudioField label="Unterzeichner Partei 1">
                <input
                  type="text"
                  value={providerSignerName}
                  onChange={(e) => setProviderSignerName(e.target.value)}
                  placeholder="Ihr Name"
                  className={studioInputClass}
                />
              </StudioField>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <StudioField label="Rolle Partei 2">
                <input
                  type="text"
                  value={customerRoleLabel}
                  onChange={(e) => setCustomerRoleLabel(e.target.value)}
                  className={studioInputClass}
                />
              </StudioField>
              <StudioField label="Unterzeichner Partei 2">
                <input
                  type="text"
                  value={customerSignerName}
                  onChange={(e) => setCustomerSignerName(e.target.value)}
                  placeholder="Name Vertragspartner"
                  className={studioInputClass}
                />
              </StudioField>
            </div>
          </div>
        )}
      </StudioSection>

      <StudioSection title="Signatur & Sichtbarkeit">
        {isTemplate ? (
          <p className="text-xs text-muted-foreground">
            Ein Mustervertrag wird nicht signiert. Erzeuge daraus auf der
            Dokumentseite einen Vertrag für einen Kunden und sende ihn direkt
            zum Signieren.
          </p>
        ) : customerId ? (
          <>
            <SwitchRow
              label="Zum Signieren vorbereiten"
              description="Platziert die Signaturfelder direkt für die elektronische Unterschrift."
              checked={signable}
              onCheckedChange={setSignable}
            />
            {!signable && (
              <SwitchRow
                label="Im Kundenportal sichtbar"
                description="Kunde kann den Vertrag direkt im Portal einsehen."
                checked={visibility === "customer"}
                onCheckedChange={(checked) =>
                  setVisibility(checked ? "customer" : "internal")
                }
              />
            )}
          </>
        ) : (
          <p className="text-xs text-muted-foreground">
            Ohne zugeordneten Kunden wird der Vertrag als interner Mustervertrag
            gespeichert.
          </p>
        )}
      </StudioSection>
    </>
  )
}
