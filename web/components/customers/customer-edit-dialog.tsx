"use client"

import { FieldScope } from "@/components/ui/field-scope"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { PlusIcon, Trash2Icon, XIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { saveCustomerCRM } from "@/components/customers/crm-actions"
import { InfoHint } from "@/components/info-hint"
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
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import type {
  CRMAddress,
  CRMChannel,
  CRMCustomField,
  CRMProfile,
  Customer,
} from "@/lib/api"

const ADDRESS_KINDS: { value: CRMAddress["kind"]; label: string }[] = [
  { value: "work", label: "Arbeit" },
  { value: "private", label: "Privat" },
  { value: "billing", label: "Rechnungsanschrift" },
  { value: "shipping", label: "Lieferanschrift" },
  { value: "pickup", label: "Abholanschrift" },
]

const EMAIL_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "billing", label: "Rechnungsadresse" },
  { value: "private", label: "Privat" },
  { value: "autobox", label: "Autobox" },
  { value: "fax", label: "Fax" },
  { value: "mobile", label: "Mobil" },
  { value: "newsletter", label: "Newsletter" },
] as const

const PHONE_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "mobile", label: "Mobil" },
  { value: "private", label: "Privat" },
  { value: "fax", label: "Fax" },
] as const

const WEBSITE_LABELS = [
  { value: "work", label: "Arbeit" },
  { value: "shop", label: "Shop" },
  { value: "private", label: "Privat" },
  { value: "other", label: "Sonstiges" },
] as const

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
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup className="fixed top-1/2 left-1/2 z-50 flex max-h-[90vh] w-[min(96vw,880px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none">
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
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Schließen"
          onClick={onClose}
        >
          <XIcon className="size-4" />
        </Button>
      </div>

      {/* Scrollbarer Formularbereich */}
      <div className="flex-1 space-y-5 overflow-y-auto px-6 py-5">
        {/* Oberer Stammdatenblock (2 Spalten wie sevDesk) */}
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
                        setSalutation(!v || v === "__none__" ? "" : v)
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
                      onChange={(e) => setAcademicTitle(e.target.value)}
                      placeholder="z. B. Dr."
                    />
                  </FieldScope>
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <FieldScope className="space-y-1.5">
                    <Label>Vorname *</Label>
                    <Input
                      required
                      disabled={customer.managed}
                      value={firstName}
                      onChange={(e) => setFirstName(e.target.value)}
                    />
                  </FieldScope>
                  <FieldScope className="space-y-1.5">
                    <Label>Nachname *</Label>
                    <Input
                      required
                      disabled={customer.managed}
                      value={lastName}
                      onChange={(e) => setLastName(e.target.value)}
                    />
                  </FieldScope>
                </div>
              </>
            ) : (
              <FieldScope className="space-y-1.5">
                <Label>Firmenname *</Label>
                <Input
                  required
                  disabled={customer.managed}
                  value={orgName}
                  onChange={(e) => setOrgName(e.target.value)}
                />
              </FieldScope>
            )}

            <FieldScope className="space-y-1.5">
              <Label>Namenszusatz</Label>
              <Input
                value={nameAddition}
                onChange={(e) => setNameAddition(e.target.value)}
                placeholder="z. B. Abteilung Einkauf oder c/o"
              />
            </FieldScope>

            <div className="flex items-center gap-2.5 pt-1">
              <Switch
                id="e-invoice-default"
                checked={eInvoiceDefault}
                onCheckedChange={setEInvoiceDefault}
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
                  disabled={customer.managed}
                  value={number}
                  onChange={(e) => setNumber(e.target.value)}
                  placeholder="z. B. 1001"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Typ</Label>
                <Select
                  value={customerType}
                  onValueChange={(v) =>
                    v && setCustomerType(v as CRMProfile["customerType"])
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
                  onChange={(e) => setPosition(e.target.value)}
                  placeholder="z. B. Geschäftsführung, IT-Leitung"
                />
              </FieldScope>
            )}

            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Debitoren-Nr.</Label>
                <Input
                  value={debtorNumber}
                  onChange={(e) => setDebtorNumber(e.target.value)}
                  placeholder="z. B. 10001"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Kreditoren-Nr.</Label>
                <Input
                  value={creditorNumber}
                  onChange={(e) => setCreditorNumber(e.target.value)}
                  placeholder="z. B. 70001"
                />
              </FieldScope>
            </div>
          </div>
        </div>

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
          <TabsContent value="adresse" className="space-y-3">
            {addresses.map((addr, idx) => (
              <div
                key={idx}
                className="space-y-2.5 rounded-xl border bg-muted/20 p-3.5"
              >
                <div className="flex items-center gap-2">
                  <Input
                    value={addr.street}
                    onChange={(e) =>
                      setAddresses((prev) =>
                        prev.map((a, i) =>
                          i === idx ? { ...a, street: e.target.value } : a
                        )
                      )
                    }
                    placeholder="Straße & Hausnummer"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    disabled={addresses.length <= 1}
                    aria-label="Adresse entfernen"
                    onClick={() =>
                      setAddresses((prev) => prev.filter((_, i) => i !== idx))
                    }
                  >
                    <Trash2Icon className="size-4 text-muted-foreground" />
                  </Button>
                </div>
                <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-[120px_1fr_90px_190px]">
                  <Input
                    value={addr.postalCode}
                    onChange={(e) =>
                      setAddresses((prev) =>
                        prev.map((a, i) =>
                          i === idx ? { ...a, postalCode: e.target.value } : a
                        )
                      )
                    }
                    placeholder="PLZ"
                  />
                  <Input
                    value={addr.city}
                    onChange={(e) =>
                      setAddresses((prev) =>
                        prev.map((a, i) =>
                          i === idx ? { ...a, city: e.target.value } : a
                        )
                      )
                    }
                    placeholder="Stadt"
                  />
                  <Input
                    maxLength={2}
                    value={addr.country}
                    onChange={(e) =>
                      setAddresses((prev) =>
                        prev.map((a, i) =>
                          i === idx
                            ? { ...a, country: e.target.value.toUpperCase() }
                            : a
                        )
                      )
                    }
                    placeholder="DE"
                  />
                  <Select
                    value={addr.kind}
                    onValueChange={(v) => {
                      if (!v) return
                      setAddresses((prev) =>
                        prev.map((a, i) =>
                          i === idx
                            ? { ...a, kind: v as CRMAddress["kind"] }
                            : a
                        )
                      )
                    }}
                  >
                    <SelectTrigger
                      aria-label="Art der Anschrift"
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {ADDRESS_KINDS.map((k) => (
                        <SelectItem key={k.value} value={k.value}>
                          {k.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>
            ))}

            <Button
              type="button"
              variant="outline"
              onClick={() =>
                setAddresses((prev) => [
                  ...prev,
                  {
                    kind: "shipping",
                    street: "",
                    postalCode: "",
                    city: "",
                    country: "DE",
                  },
                ])
              }
            >
              <PlusIcon className="size-4" />
              Adresse hinzufügen
            </Button>
          </TabsContent>

          {/* Tab 2: Kontaktdetails */}
          <TabsContent value="contact-details" className="space-y-5">
            {/* Telefon */}
            <div className="space-y-2.5">
              <Label>Telefon</Label>
              {phones.map((row, idx) => (
                <div
                  key={idx}
                  className="grid grid-cols-[1fr_180px_auto] gap-2.5"
                >
                  <Input
                    type="tel"
                    value={row.value}
                    onChange={(e) =>
                      setPhones((prev) =>
                        prev.map((p, i) =>
                          i === idx ? { ...p, value: e.target.value } : p
                        )
                      )
                    }
                    placeholder="+49 30 1234567"
                  />
                  <Select
                    value={row.label}
                    onValueChange={(v) =>
                      v &&
                      setPhones((prev) =>
                        prev.map((p, i) => (i === idx ? { ...p, label: v } : p))
                      )
                    }
                  >
                    <SelectTrigger
                      aria-label="Art der Telefonnummer"
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {PHONE_LABELS.map((l) => (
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
                    disabled={phones.length <= 1}
                    onClick={() =>
                      setPhones((prev) => prev.filter((_, i) => i !== idx))
                    }
                  >
                    <Trash2Icon className="size-4 text-muted-foreground" />
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  setPhones((prev) => [...prev, { value: "", label: "mobile" }])
                }
              >
                <PlusIcon className="size-4" />
                Telefon hinzufügen
              </Button>
            </div>

            {/* E-Mail-Adresse */}
            <div className="space-y-2.5 pt-2">
              <Label>E-Mail-Adresse</Label>
              {emails.map((row, idx) => (
                <div
                  key={idx}
                  className="grid grid-cols-[1fr_180px_auto] gap-2.5"
                >
                  <Input
                    type="email"
                    value={row.value}
                    onChange={(e) =>
                      setEmails((prev) =>
                        prev.map((em, i) =>
                          i === idx ? { ...em, value: e.target.value } : em
                        )
                      )
                    }
                    placeholder="name@firma.de"
                  />
                  <Select
                    value={row.label}
                    onValueChange={(v) =>
                      v &&
                      setEmails((prev) =>
                        prev.map((em, i) =>
                          i === idx ? { ...em, label: v } : em
                        )
                      )
                    }
                  >
                    <SelectTrigger
                      aria-label="Art der E-Mail-Adresse"
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {EMAIL_LABELS.map((l) => (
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
                    disabled={emails.length <= 1}
                    onClick={() =>
                      setEmails((prev) => prev.filter((_, i) => i !== idx))
                    }
                  >
                    <Trash2Icon className="size-4 text-muted-foreground" />
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  setEmails((prev) => [
                    ...prev,
                    { value: "", label: "billing" },
                  ])
                }
              >
                <PlusIcon className="size-4" />
                E-Mail-Adresse hinzufügen
              </Button>
            </div>

            {/* Webseite */}
            <div className="space-y-2.5 pt-2">
              <Label>Webseite</Label>
              {websites.map((row, idx) => (
                <div
                  key={idx}
                  className="grid grid-cols-[1fr_180px_auto] gap-2.5"
                >
                  <Input
                    value={row.value}
                    onChange={(e) =>
                      setWebsites((prev) =>
                        prev.map((w, i) =>
                          i === idx ? { ...w, value: e.target.value } : w
                        )
                      )
                    }
                    placeholder="https://beispiel.de"
                  />
                  <Select
                    value={row.label}
                    onValueChange={(v) =>
                      v &&
                      setWebsites((prev) =>
                        prev.map((w, i) => (i === idx ? { ...w, label: v } : w))
                      )
                    }
                  >
                    <SelectTrigger
                      aria-label="Art der Webseite"
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {WEBSITE_LABELS.map((l) => (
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
                    disabled={websites.length <= 1}
                    onClick={() =>
                      setWebsites((prev) => prev.filter((_, i) => i !== idx))
                    }
                  >
                    <Trash2Icon className="size-4 text-muted-foreground" />
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  setWebsites((prev) => [...prev, { value: "", label: "work" }])
                }
              >
                <PlusIcon className="size-4" />
                Domain hinzufügen
              </Button>
            </div>
          </TabsContent>

          {/* Tab 3: Zahlungsinformationen */}
          <TabsContent value="zahlung" className="space-y-4">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <FieldScope className="space-y-1.5">
                <Label>IBAN</Label>
                <Input
                  value={iban}
                  onChange={(e) => setIban(e.target.value)}
                  placeholder="DE89 3704 0044 0532 0130 00"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>BIC</Label>
                <Input
                  value={bic}
                  onChange={(e) => setBic(e.target.value)}
                  placeholder="COBADEFFXXX"
                />
              </FieldScope>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {!isPerson && (
                <FieldScope className="space-y-1.5">
                  <Label>Umsatzsteuer-ID</Label>
                  <Input
                    disabled={customer.managed}
                    value={vatId}
                    onChange={(e) => setVatId(e.target.value)}
                    placeholder="DE123456789"
                  />
                </FieldScope>
              )}
              <FieldScope className="space-y-1.5">
                <Label>Steuernummer</Label>
                <Input
                  value={taxNumber}
                  onChange={(e) => setTaxNumber(e.target.value)}
                  placeholder="220/204/10381"
                />
              </FieldScope>
            </div>

            {!isPerson && (
              <FieldScope className="space-y-1.5">
                <Label>Leitweg-ID (optional, öffentliche Auftraggeber)</Label>
                <Input
                  disabled={customer.managed}
                  value={leitwegId}
                  onChange={(e) => setLeitwegId(e.target.value)}
                  placeholder="04011000-1234512345-06"
                />
              </FieldScope>
            )}

            <div className="flex items-center gap-2.5 pt-1">
              <Switch
                id="show-vat-id"
                checked={showVatId}
                onCheckedChange={setShowVatId}
              />
              <Label htmlFor="show-vat-id" className="cursor-pointer">
                Umsatzsteuer-ID anzeigen
              </Label>
              <InfoHint
                title="USt-IdNr. auf Dokumenten"
                content="Zeigt die hinterlegte USt-IdNr. des Kunden automatisch auf Angeboten, Aufträgen und Rechnungen an."
              />
            </div>
          </TabsContent>

          {/* Tab 4: Konditionen */}
          <TabsContent value="conditions" className="space-y-4">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
              <FieldScope className="space-y-1.5">
                <Label>Skonto Tage</Label>
                <Input
                  type="number"
                  min={0}
                  value={skontoDays}
                  onChange={(e) => setSkontoDays(e.target.value)}
                  placeholder="z. B. 7"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Skonto Prozent</Label>
                <Input
                  value={skontoPercent}
                  onChange={(e) => setSkontoPercent(e.target.value)}
                  placeholder="z. B. 2,0"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Zahlungsziel Tage</Label>
                <Input
                  type="number"
                  min={0}
                  value={paymentTermDays}
                  onChange={(e) => setPaymentTermDays(e.target.value)}
                  placeholder="z. B. 14"
                />
              </FieldScope>
              <div className="space-y-1.5">
                <Label>Kundenrabatt</Label>
                <div className="grid grid-cols-[1fr_76px] gap-1.5">
                  <Input
                    value={discountValue}
                    onChange={(e) => setDiscountValue(e.target.value)}
                    placeholder="0"
                  />
                  <Select
                    value={discountUnit}
                    onValueChange={(v) =>
                      v && setDiscountUnit(v as "percent" | "euro")
                    }
                  >
                    <SelectTrigger
                      aria-label="Einheit des Rabatts"
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="percent">%</SelectItem>
                      <SelectItem value="euro">€</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>
            </div>
          </TabsContent>

          {/* Tab 5: Eigene Felder */}
          <TabsContent value="fields" className="space-y-3">
            {customFields.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                Noch keine eigenen Felder angelegt (z. B. Branche, Vertrags-ID,
                Ansprechpartner-Code).
              </p>
            ) : (
              customFields.map((field, idx) => (
                <div
                  key={idx}
                  className="grid grid-cols-[1fr_1fr_auto] gap-2.5"
                >
                  <Input
                    value={field.key}
                    onChange={(e) =>
                      setCustomFields((prev) =>
                        prev.map((f, i) =>
                          i === idx ? { ...f, key: e.target.value } : f
                        )
                      )
                    }
                    placeholder="Feldname (z. B. Branche)"
                  />
                  <Input
                    value={field.value}
                    onChange={(e) =>
                      setCustomFields((prev) =>
                        prev.map((f, i) =>
                          i === idx ? { ...f, value: e.target.value } : f
                        )
                      )
                    }
                    placeholder="Wert"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    onClick={() =>
                      setCustomFields((prev) =>
                        prev.filter((_, i) => i !== idx)
                      )
                    }
                  >
                    <Trash2Icon className="size-4 text-muted-foreground" />
                  </Button>
                </div>
              ))
            )}
            <Button
              type="button"
              variant="outline"
              onClick={() =>
                setCustomFields((prev) => [...prev, { key: "", value: "" }])
              }
            >
              <PlusIcon className="size-4" />
              Eigenes Feld hinzufügen
            </Button>
          </TabsContent>

          {/* Tab 6: Weiteres */}
          <TabsContent value="weiteres" className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Tags (kommagetrennt)</Label>
              <Input
                value={tagsText}
                onChange={(e) => setTagsText(e.target.value)}
                placeholder="z. B. VIP, Wartung, Stammkunde"
              />
            </FieldScope>
            <FieldScope className="space-y-1.5">
              <Label>Beschreibung</Label>
              <Textarea
                rows={4}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Interne Informationen oder Besonderheiten zu diesem Kunden…"
              />
            </FieldScope>
          </TabsContent>
        </Tabs>
      </div>

      {/* Footer */}
      <div className="flex items-center justify-end gap-2 border-t px-6 py-4">
        <Button type="button" variant="outline" onClick={onClose}>
          Abbrechen
        </Button>
        <Button type="submit" disabled={saving}>
          {saving ? "Speichere…" : "Speichern"}
        </Button>
      </div>
    </form>
  )
}
