"use client"

import { PlusIcon, Trash2Icon } from "lucide-react"
import type * as React from "react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { TabsContent } from "@/components/ui/tabs"
import type { CRMChannel } from "@/lib/api"

import {
  EMAIL_LABELS,
  PHONE_LABELS,
  WEBSITE_LABELS,
} from "./customer-edit-options"

type ChannelSetter = React.Dispatch<React.SetStateAction<CRMChannel[]>>

/** Tab 2: Kontaktdetails – Telefon, E-Mail-Adressen und Webseiten. */
export function CustomerContactTab({
  phones,
  setPhones,
  emails,
  setEmails,
  websites,
  setWebsites,
}: {
  phones: CRMChannel[]
  setPhones: ChannelSetter
  emails: CRMChannel[]
  setEmails: ChannelSetter
  websites: CRMChannel[]
  setWebsites: ChannelSetter
}) {
  return (
    <TabsContent value="contact-details" className="space-y-5">
      {/* Telefon */}
      <ChannelList
        className="space-y-2.5"
        label="Telefon"
        rows={phones}
        setRows={setPhones}
        inputType="tel"
        placeholder="+49 30 1234567"
        selectAriaLabel="Art der Telefonnummer"
        options={PHONE_LABELS}
        newLabel="mobile"
        addLabel="Telefon hinzufügen"
      />

      {/* E-Mail-Adresse */}
      <ChannelList
        className="space-y-2.5 pt-2"
        label="E-Mail-Adresse"
        rows={emails}
        setRows={setEmails}
        inputType="email"
        placeholder="name@firma.de"
        selectAriaLabel="Art der E-Mail-Adresse"
        options={EMAIL_LABELS}
        newLabel="billing"
        addLabel="E-Mail-Adresse hinzufügen"
      />

      {/* Webseite */}
      <ChannelList
        className="space-y-2.5 pt-2"
        label="Webseite"
        rows={websites}
        setRows={setWebsites}
        placeholder="https://beispiel.de"
        selectAriaLabel="Art der Webseite"
        options={WEBSITE_LABELS}
        newLabel="work"
        addLabel="Domain hinzufügen"
      />
    </TabsContent>
  )
}

/** Liste von Kontaktkanälen (Wert + Art) mit Hinzufügen und Entfernen. */
function ChannelList({
  className,
  label,
  rows,
  setRows,
  inputType,
  placeholder,
  selectAriaLabel,
  options,
  newLabel,
  addLabel,
}: {
  className: string
  label: string
  rows: CRMChannel[]
  setRows: ChannelSetter
  inputType?: "tel" | "email"
  placeholder: string
  selectAriaLabel: string
  options: readonly { value: string; label: string }[]
  newLabel: string
  addLabel: string
}) {
  return (
    <div className={className}>
      <Label>{label}</Label>
      {rows.map((row, idx) => (
        <div key={idx} className="grid grid-cols-[1fr_180px_auto] gap-2.5">
          <Input
            type={inputType}
            value={row.value}
            onChange={(e) =>
              setRows((prev) =>
                prev.map((p, i) =>
                  i === idx ? { ...p, value: e.target.value } : p
                )
              )
            }
            placeholder={placeholder}
          />
          <Select
            value={row.label}
            onValueChange={(v) =>
              v &&
              setRows((prev) =>
                prev.map((p, i) => (i === idx ? { ...p, label: v } : p))
              )
            }
          >
            <SelectTrigger aria-label={selectAriaLabel} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.map((l) => (
                <SelectItem key={l.value} value={l.value}>
                  {l.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            disabled={rows.length <= 1}
            onClick={() => setRows((prev) => prev.filter((_, i) => i !== idx))}
          >
            <Trash2Icon className="size-4 text-muted-foreground" />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        onClick={() =>
          setRows((prev) => [...prev, { value: "", label: newLabel }])
        }
      >
        <PlusIcon className="size-4" />
        {addLabel}
      </Button>
    </div>
  )
}
