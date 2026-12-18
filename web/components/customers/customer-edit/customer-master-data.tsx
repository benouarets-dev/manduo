"use client"

import { InfoHint } from "@/components/info-hint"
import { FieldScope } from "@/components/ui/field-scope"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import type { CRMProfile } from "@/lib/api"

/** Oberer Stammdatenblock (2 Spalten wie sevDesk): Name/Person links, Nummern und Typ rechts. */
export function CustomerMasterData({
  isPerson,
  managed,
  salutation,
  onSalutationChange,
  academicTitle,
  onAcademicTitleChange,
  firstName,
  onFirstNameChange,
  lastName,
  onLastNameChange,
  orgName,
  onOrgNameChange,
  nameAddition,
  onNameAdditionChange,
  eInvoiceDefault,
  onEInvoiceDefaultChange,
  number,
  onNumberChange,
  customerType,
  onCustomerTypeChange,
  position,
  onPositionChange,
  debtorNumber,
  onDebtorNumberChange,
  creditorNumber,
  onCreditorNumberChange,
}: {
  isPerson: boolean
  managed: boolean | undefined
  salutation: string
  onSalutationChange: (value: string) => void
  academicTitle: string
  onAcademicTitleChange: (value: string) => void
  firstName: string
  onFirstNameChange: (value: string) => void
  lastName: string
  onLastNameChange: (value: string) => void
  orgName: string
  onOrgNameChange: (value: string) => void
  nameAddition: string
  onNameAdditionChange: (value: string) => void
  eInvoiceDefault: boolean
  onEInvoiceDefaultChange: (value: boolean) => void
  number: string
  onNumberChange: (value: string) => void
  customerType: CRMProfile["customerType"]
  onCustomerTypeChange: (value: CRMProfile["customerType"]) => void
  position: string
  onPositionChange: (value: string) => void
  debtorNumber: string
  onDebtorNumberChange: (value: string) => void
  creditorNumber: string
  onCreditorNumberChange: (value: string) => void
}) {
  return (
    <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
      {/* Links: Name / Person */}
      <div className="space-y-3.5">
        {isPerson ? (
          <>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Anrede</Label>
                <Select
                  value={salutation || "__none__"}
                  onValueChange={(v) =>
                    onSalutationChange(!v || v === "__none__" ? "" : v)
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="Bitte wählen" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">Keine Angabe</SelectItem>
                    <SelectItem value="Herr">Herr</SelectItem>
                    <SelectItem value="Frau">Frau</SelectItem>
                    <SelectItem value="Divers">Divers</SelectItem>
                  </SelectContent>
                </Select>
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Titel</Label>
                <Input
                  value={academicTitle}
                  onChange={(e) => onAcademicTitleChange(e.target.value)}
                  placeholder="z. B. Dr."
                />
              </FieldScope>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Vorname *</Label>
                <Input
                  required
                  disabled={managed}
                  value={firstName}
                  onChange={(e) => onFirstNameChange(e.target.value)}
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Nachname *</Label>
                <Input
                  required
                  disabled={managed}
                  value={lastName}
                  onChange={(e) => onLastNameChange(e.target.value)}
                />
              </FieldScope>
            </div>
          </>
        ) : (
          <FieldScope className="space-y-1.5">
            <Label>Firmenname *</Label>
            <Input
              required
              disabled={managed}
              value={orgName}
              onChange={(e) => onOrgNameChange(e.target.value)}
            />
          </FieldScope>
        )}

        <FieldScope className="space-y-1.5">
          <Label>Namenszusatz</Label>
          <Input
            value={nameAddition}
            onChange={(e) => onNameAdditionChange(e.target.value)}
            placeholder="z. B. Abteilung Einkauf oder c/o"
          />
        </FieldScope>

        <div className="flex items-center gap-2.5 pt-1">
          <Switch
            id="e-invoice-default"
            checked={eInvoiceDefault}
            onCheckedChange={onEInvoiceDefaultChange}
          />
          <Label
            htmlFor="e-invoice-default"
            className="cursor-pointer font-medium"
          >
            E-Rechnung Standard
          </Label>
          <InfoHint
            title="E-Rechnung Standard"
            content="Kennzeichnet diesen Kunden für den bevorzugten Versand als XRechnung oder ZUGFeRD-PDF."
          />
        </div>
      </div>

      {/* Rechts: Kunden-Nr., Typ, Position, Debitoren/Kreditoren */}
      <div className="space-y-3.5">
        <div className="grid grid-cols-2 gap-3">
          <FieldScope className="space-y-1.5">
            <Label>Kunden-Nr.</Label>
            <Input
              disabled={managed}
              value={number}
              onChange={(e) => onNumberChange(e.target.value)}
              placeholder="z. B. 1001"
            />
          </FieldScope>
          <FieldScope className="space-y-1.5">
            <Label>Typ</Label>
            <Select
              value={customerType}
              onValueChange={(v) =>
                v && onCustomerTypeChange(v as CRMProfile["customerType"])
              }
            >
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="customer">Kunde</SelectItem>
                <SelectItem value="supplier">Lieferant</SelectItem>
                <SelectItem value="both">Kunde &amp; Lieferant</SelectItem>
                <SelectItem value="lead">Interessent</SelectItem>
              </SelectContent>
            </Select>
          </FieldScope>
        </div>

        {isPerson && (
          <FieldScope className="space-y-1.5">
            <Label>Position</Label>
            <Input
              value={position}
              onChange={(e) => onPositionChange(e.target.value)}
              placeholder="z. B. Geschäftsführung, IT-Leitung"
            />
          </FieldScope>
        )}

        <div className="grid grid-cols-2 gap-3">
          <FieldScope className="space-y-1.5">
            <Label>Debitoren-Nr.</Label>
            <Input
              value={debtorNumber}
              onChange={(e) => onDebtorNumberChange(e.target.value)}
              placeholder="z. B. 10001"
            />
          </FieldScope>
          <FieldScope className="space-y-1.5">
            <Label>Kreditoren-Nr.</Label>
            <Input
              value={creditorNumber}
              onChange={(e) => onCreditorNumberChange(e.target.value)}
              placeholder="z. B. 70001"
            />
          </FieldScope>
        </div>
      </div>
    </div>
  )
}
