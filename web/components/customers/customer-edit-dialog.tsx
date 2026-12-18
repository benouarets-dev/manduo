"use client"

import { useUnsavedGuard } from "@/components/unsaved-guard"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { XIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { saveCustomerCRM } from "@/components/customers/crm-actions"
import { Button } from "@/components/ui/button"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import type {
  CRMAddress,
  CRMChannel,
  CRMCustomField,
  CRMProfile,
  Customer,
} from "@/lib/api"

import { CustomerAddressTab } from "./customer-edit/customer-address-tab"
import {
  CustomerConditionsTab,
  CustomerPaymentTab,
} from "./customer-edit/customer-billing-tabs"
import { CustomerContactTab } from "./customer-edit/customer-contact-tab"
import {
  CustomerCustomFieldsTab,
  CustomerMoreTab,
} from "./customer-edit/customer-extra-tabs"
import { CustomerMasterData } from "./customer-edit/customer-master-data"

export function CustomerEditDialog({
  open,
  onOpenChange,
  customer,
  profile,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  customer: Customer
  profile: CRMProfile
}) {
  const unsaved = useUnsavedGuard()
  return (
    <DialogPrimitive.Root
      open={open}
      onOpenChange={unsaved.guard(onOpenChange)}
    >
      {unsaved.prompt}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup
          {...unsaved.track}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[90vh] w-[min(96vw,880px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none"
        >
          {open && (
            <CustomerEditForm
              key={`${customer.id}-${customer.version}-${profile.debtorNumber}`}
              customer={customer}
              profile={profile}
              onClose={() => onOpenChange(false)}
            />
          )}
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

function CustomerEditForm({
  customer,
  profile,
  onClose,
}: {
  customer: Customer
  profile: CRMProfile
  onClose: () => void
}) {
  const router = useRouter()
  const isPerson = customer.kind === "person"
  const [saving, setSaving] = React.useState(false)

  // Kopfbereich
  const [salutation, setSalutation] = React.useState(profile.salutation || "")
  const [academicTitle, setAcademicTitle] = React.useState(
    profile.academicTitle || ""
  )
  const [orgName, setOrgName] = React.useState(customer.name || "")
  const [firstName, setFirstName] = React.useState(customer.firstName || "")
  const [lastName, setLastName] = React.useState(customer.lastName || "")
  const [nameAddition, setNameAddition] = React.useState(
    profile.nameAddition || ""
  )
  const [number, setNumber] = React.useState(customer.number || "")
  const [customerType, setCustomerType] = React.useState<
    CRMProfile["customerType"]
  >(profile.customerType || "customer")
  const [position, setPosition] = React.useState(profile.position || "")
  const [debtorNumber, setDebtorNumber] = React.useState(
    profile.debtorNumber || ""
  )
  const [creditorNumber, setCreditorNumber] = React.useState(
    profile.creditorNumber || ""
  )
  const [eInvoiceDefault, setEInvoiceDefault] = React.useState(
    Boolean(profile.eInvoiceDefault)
  )

  // Tab 1: Adressen
  const [addresses, setAddresses] = React.useState<CRMAddress[]>(
    profile.addresses.length > 0
      ? profile.addresses
      : [
          {
            kind: "billing",
            street: customer.street || "",
            postalCode: customer.postalCode || "",
            city: customer.city || "",
            country: customer.country || "DE",
          },
        ]
  )

  // Tab 2: Kontaktdetails
  const [phones, setPhones] = React.useState<CRMChannel[]>(
    profile.phones.length > 0
      ? profile.phones
      : [{ value: customer.phone || "", label: "work" }]
  )
  const [emails, setEmails] = React.useState<CRMChannel[]>(
    profile.emails.length > 0
      ? profile.emails
      : [{ value: customer.email || "", label: "work" }]
  )
  const [websites, setWebsites] = React.useState<CRMChannel[]>(
    profile.websites.length > 0
      ? profile.websites
      : [{ value: "", label: "work" }]
  )

  // Tab 3: Zahlungsinformationen
  const [iban, setIban] = React.useState(profile.iban || "")
  const [bic, setBic] = React.useState(profile.bic || "")
  const [vatId, setVatId] = React.useState(customer.vatId || "")
  const [taxNumber, setTaxNumber] = React.useState(profile.taxNumber || "")
  const [leitwegId, setLeitwegId] = React.useState(customer.leitwegId || "")
  const [showVatId, setShowVatId] = React.useState(profile.showVatId ?? true)

  // Tab 4: Konditionen
  const [skontoDays, setSkontoDays] = React.useState(
    profile.skontoDays ? String(profile.skontoDays) : ""
  )
  const [skontoPercent, setSkontoPercent] = React.useState(
    profile.skontoPercent ? String(profile.skontoPercent).replace(".", ",") : ""
  )
  const [paymentTermDays, setPaymentTermDays] = React.useState(
    profile.paymentTermDays ? String(profile.paymentTermDays) : ""
  )
  const [discountValue, setDiscountValue] = React.useState(
    profile.discountValue ? String(profile.discountValue).replace(".", ",") : ""
  )
  const [discountUnit, setDiscountUnit] = React.useState<"percent" | "euro">(
    profile.discountUnit === "euro" ? "euro" : "percent"
  )

  // Tab 5: Eigene Felder
  const [customFields, setCustomFields] = React.useState<CRMCustomField[]>(
    profile.customFields.length > 0 ? profile.customFields : []
  )

  // Tab 6: Weiteres
  const [tagsText, setTagsText] = React.useState(
    (profile.tags || []).join(", ")
  )
  const [description, setDescription] = React.useState(
    profile.description || ""
  )

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    try {
      const parseNum = (s: string) => {
        const n = Number.parseFloat(s.replace(",", "."))
        return Number.isFinite(n) && n >= 0 ? n : 0
      }
      const parseIntVal = (s: string) => {
        const n = Number.parseInt(s, 10)
        return Number.isFinite(n) && n >= 0 ? n : 0
      }

      const cleanedEmails = emails
        .map((c) => ({ value: c.value.trim(), label: c.label || "work" }))
        .filter((c) => c.value !== "")
      const cleanedPhones = phones
        .map((c) => ({ value: c.value.trim(), label: c.label || "work" }))
        .filter((c) => c.value !== "")
      const cleanedWebsites = websites
        .map((c) => ({ value: c.value.trim(), label: c.label || "work" }))
        .filter((c) => c.value !== "")
      const cleanedAddresses = addresses
        .map((a) => ({
          kind: a.kind || "billing",
          street: a.street.trim(),
          postalCode: a.postalCode.trim(),
          city: a.city.trim(),
          country: (a.country.trim() || "DE").toUpperCase(),
        }))
        .filter((a) => a.street || a.postalCode || a.city)

      const primaryAddr = cleanedAddresses[0]

      const res = await saveCustomerCRM(customer.id, {
        number: number.trim(),
        ...(isPerson
          ? { firstName: firstName.trim(), lastName: lastName.trim() }
          : {
              name: orgName.trim(),
              vatId: vatId.trim(),
              leitwegId: leitwegId.trim(),
            }),
        email: cleanedEmails[0]?.value ?? "",
        phone: cleanedPhones[0]?.value ?? "",
        street: primaryAddr?.street ?? "",
        postalCode: primaryAddr?.postalCode ?? "",
        city: primaryAddr?.city ?? "",
        country: primaryAddr?.country ?? "DE",
        profile: {
          salutation,
          academicTitle: academicTitle.trim(),
          nameAddition: nameAddition.trim(),
          position: position.trim(),
          customerType,
          eInvoiceDefault,
          addresses: cleanedAddresses,
          phones: cleanedPhones,
          emails: cleanedEmails,
          websites: cleanedWebsites,
          iban: iban.trim(),
          bic: bic.trim(),
          taxNumber: taxNumber.trim(),
          showVatId,
          skontoDays: parseIntVal(skontoDays),
          skontoPercent: parseNum(skontoPercent),
          paymentTermDays: parseIntVal(paymentTermDays),
          discountValue: parseNum(discountValue),
          discountUnit,
          customFields: customFields
            .map((f) => ({ key: f.key.trim(), value: f.value.trim() }))
            .filter((f) => f.key || f.value),
          tags: tagsText
            .split(",")
            .map((t) => t.trim())
            .filter(Boolean),
          description: description.trim(),
          debtorNumber: debtorNumber.trim(),
          creditorNumber: creditorNumber.trim(),
        },
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Kundendaten gespeichert.")
      router.refresh()
      onClose()
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col">
      {/* Header */}
      <div className="flex items-center justify-between border-b px-6 py-4">
        <h2 className="text-base font-semibold">
          {isPerson ? "Person bearbeiten" : "Kunde bearbeiten"}
        </h2>
        <DialogPrimitive.Close
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Schließen"
            />
          }
        >
          <XIcon aria-hidden className="size-4" />
        </DialogPrimitive.Close>
      </div>

      {/* Scrollbarer Formularbereich */}
      <div className="flex-1 space-y-5 overflow-y-auto px-6 py-5">
        {/* Oberer Stammdatenblock (2 Spalten wie sevDesk) */}
        <CustomerMasterData
          isPerson={isPerson}
          managed={customer.managed}
          salutation={salutation}
          onSalutationChange={setSalutation}
          academicTitle={academicTitle}
          onAcademicTitleChange={setAcademicTitle}
          firstName={firstName}
          onFirstNameChange={setFirstName}
          lastName={lastName}
          onLastNameChange={setLastName}
          orgName={orgName}
          onOrgNameChange={setOrgName}
          nameAddition={nameAddition}
          onNameAdditionChange={setNameAddition}
          eInvoiceDefault={eInvoiceDefault}
          onEInvoiceDefaultChange={setEInvoiceDefault}
          number={number}
          onNumberChange={setNumber}
          customerType={customerType}
          onCustomerTypeChange={setCustomerType}
          position={position}
          onPositionChange={setPosition}
          debtorNumber={debtorNumber}
          onDebtorNumberChange={setDebtorNumber}
          creditorNumber={creditorNumber}
          onCreditorNumberChange={setCreditorNumber}
        />

        {/* 6 Detail-Tabs wie in den sevDesk-Screenshots */}
        <Tabs defaultValue="adresse" className="w-full pt-2">
          <TabsList className="mb-4">
            <TabsTrigger value="adresse">Adresse</TabsTrigger>
            <TabsTrigger value="contact-details">Kontaktdetails</TabsTrigger>
            <TabsTrigger value="zahlung">Zahlungsinformationen</TabsTrigger>
            <TabsTrigger value="conditions">Konditionen</TabsTrigger>
            <TabsTrigger value="fields">Eigene Felder</TabsTrigger>
            <TabsTrigger value="weiteres">Weiteres</TabsTrigger>
          </TabsList>

          {/* Tab 1: Adresse */}
          <CustomerAddressTab
            addresses={addresses}
            setAddresses={setAddresses}
          />

          {/* Tab 2: Kontaktdetails */}
          <CustomerContactTab
            phones={phones}
            setPhones={setPhones}
            emails={emails}
            setEmails={setEmails}
            websites={websites}
            setWebsites={setWebsites}
          />

          {/* Tab 3: Zahlungsinformationen */}
          <CustomerPaymentTab
            isPerson={isPerson}
            managed={customer.managed}
            iban={iban}
            onIbanChange={setIban}
            bic={bic}
            onBicChange={setBic}
            vatId={vatId}
            onVatIdChange={setVatId}
            taxNumber={taxNumber}
            onTaxNumberChange={setTaxNumber}
            leitwegId={leitwegId}
            onLeitwegIdChange={setLeitwegId}
            showVatId={showVatId}
            onShowVatIdChange={setShowVatId}
          />

          {/* Tab 4: Konditionen */}
          <CustomerConditionsTab
            skontoDays={skontoDays}
            onSkontoDaysChange={setSkontoDays}
            skontoPercent={skontoPercent}
            onSkontoPercentChange={setSkontoPercent}
            paymentTermDays={paymentTermDays}
            onPaymentTermDaysChange={setPaymentTermDays}
            discountValue={discountValue}
            onDiscountValueChange={setDiscountValue}
            discountUnit={discountUnit}
            onDiscountUnitChange={setDiscountUnit}
          />

          {/* Tab 5: Eigene Felder */}
          <CustomerCustomFieldsTab
            customFields={customFields}
            setCustomFields={setCustomFields}
          />

          {/* Tab 6: Weiteres */}
          <CustomerMoreTab
            tagsText={tagsText}
            onTagsTextChange={setTagsText}
            description={description}
            onDescriptionChange={setDescription}
          />
        </Tabs>
      </div>

      {/* Footer */}
      <div className="flex items-center justify-end gap-2 border-t px-6 py-4">
        <DialogPrimitive.Close
          render={<Button type="button" variant="outline" />}
        >
          Abbrechen
        </DialogPrimitive.Close>
        <Button type="submit" disabled={saving}>
          {saving ? "Speichere…" : "Speichern"}
        </Button>
      </div>
    </form>
  )
}
