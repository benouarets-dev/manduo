"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  LockIcon,
  PencilIcon,
  PlusIcon,
  StarIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  createCostCenter,
  createPaymentAccount,
  createPaymentMethod,
  deleteCostCenter,
  deletePaymentAccount,
  deletePaymentMethod,
  setDefaultPaymentAccount,
  setDefaultPaymentMethod,
  updateAccountingParty,
  updateCostCenter,
  updatePaymentAccount,
} from "@/components/settings/accounting-actions"
import { DataTable } from "@/components/data-table"
import { ToolbarFrame } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { SearchField } from "@/components/search-field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import type {
  AccountingParty,
  CostCenter,
  Customer,
  PaymentAccount,
  PaymentMethod,
} from "@/lib/api"
import { formatCents, parseDecimal } from "@/lib/money"

const ACCOUNT_TYPE_LABEL: Record<PaymentAccount["accountType"], string> = {
  bank: "Bankkonto",
  online: "Online-Konto",
  mollie: "Mollie",
  stripe: "Stripe",
  clearing: "Verrechnung",
  cash: "Kasse",
}

export function AccountingSettingsSection({
  paymentAccounts,
  paymentMethods,
  costCenters,
  parties,
  customers = [],
}: {
  paymentAccounts: PaymentAccount[]
  paymentMethods: PaymentMethod[]
  costCenters: CostCenter[]
  parties: AccountingParty[]
  customers?: Customer[]
}) {
  const router = useRouter()
  const [activeTab, setActiveTab] = React.useState("payment-accounts")
  const [saving, setSaving] = React.useState(false)

  // --- Zahlungskonten Dialog ---
  const [accOpen, setAccOpen] = React.useState(false)
  const [editingAcc, setEditingAcc] = React.useState<PaymentAccount | null>(
    null
  )
  const [accName, setAccName] = React.useState("")
  const [accType, setAccType] =
    React.useState<PaymentAccount["accountType"]>("bank")
  const [accIban, setAccIban] = React.useState("")
  const [accBic, setAccBic] = React.useState("")
  const [accBankName, setAccBankName] = React.useState("")
  const [accOpening, setAccOpening] = React.useState("0,00")

  // --- Zahlungsmethoden Dialog ---
  const [methodOpen, setMethodOpen] = React.useState(false)
  const [methodName, setMethodName] = React.useState("")

  // --- Kostenstellen Dialog ---
  const [ccOpen, setCcOpen] = React.useState(false)
  const [editingCc, setEditingCc] = React.useState<CostCenter | null>(null)
  const [ccName, setCcName] = React.useState("")
  const [ccNumber, setCcNumber] = React.useState("")

  // --- Debitoren & Kreditoren Filter + Manuell anlegen/bearbeiten ---
  const [partySearch, setPartySearch] = React.useState("")
  const [debtorFilter, setDebtorFilter] = React.useState("")
  const [creditorFilter, setCreditorFilter] = React.useState("")
  const [partyDialogOpen, setPartyDialogOpen] = React.useState(false)
  const [selectedPartyId, setSelectedPartyId] = React.useState("")
  const [selectedPartyName, setSelectedPartyName] = React.useState("")
  const [partyDebtor, setPartyDebtor] = React.useState("")
  const [partyCreditor, setPartyCreditor] = React.useState("")
  const [partyVendor, setPartyVendor] = React.useState(false)

  const filteredParties = React.useMemo(() => {
    const q = partySearch.trim().toLowerCase()
    const d = debtorFilter.trim().toLowerCase()
    const c = creditorFilter.trim().toLowerCase()
    return parties.filter((p) => {
      if (
        q &&
        !p.name.toLowerCase().includes(q) &&
        !p.number.toLowerCase().includes(q)
      ) {
        return false
      }
      if (d && !p.debtorNumber.toLowerCase().includes(d)) return false
      if (c && !p.creditorNumber.toLowerCase().includes(c)) return false
      return true
    })
  }, [parties, partySearch, debtorFilter, creditorFilter])

  function openAccountDialog(acc?: PaymentAccount) {
    setEditingAcc(acc ?? null)
    setAccName(acc?.name ?? "")
    setAccType(acc?.accountType ?? "bank")
    setAccIban(acc?.iban ?? "")
    setAccBic(acc?.bic ?? "")
    setAccBankName(acc?.bankName ?? "")
    setAccOpening(
      acc
        ? (acc.openingBalanceCents / 100).toFixed(2).replace(".", ",")
        : "0,00"
    )
    setAccOpen(true)
  }

  async function handleSaveAccount(e: React.FormEvent) {
    e.preventDefault()
    const openingCents = parseDecimal(accOpening || "0", 2) ?? 0
    setSaving(true)
    try {
      const payload = {
        name: accName.trim(),
        accountType: accType,
        iban: accIban.trim(),
        bic: accBic.trim(),
        bankName: accBankName.trim(),
        openingBalanceCents: openingCents,
        isDefault: editingAcc?.isDefault ?? false,
      }
      const res = editingAcc
        ? await updatePaymentAccount(editingAcc.id, payload)
        : await createPaymentAccount(payload)
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        editingAcc ? "Zahlungskonto aktualisiert." : "Zahlungskonto erstellt."
      )
      setAccOpen(false)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function handleSaveMethod(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await createPaymentMethod({ name: methodName.trim() })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Zahlungsmethode erstellt.")
      setMethodName("")
      setMethodOpen(false)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  function nextCostCenterNumber(): string {
    let maxNum = 99
    for (const item of costCenters) {
      const m = /(\d+)$/.exec((item.number ?? "").trim())
      if (m) {
        const parsed = Number(m[1])
        if (Number.isFinite(parsed) && parsed > maxNum) maxNum = parsed
      }
    }
    return `KST-${maxNum + 1}`
  }

  function openCostCenterDialog(cc?: CostCenter) {
    setEditingCc(cc ?? null)
    setCcName(cc?.name ?? "")
    setCcNumber(cc ? cc.number : nextCostCenterNumber())
    setCcOpen(true)
  }

  async function handleSaveCostCenter(e: React.FormEvent) {
    e.preventDefault()
    setSaving(true)
    try {
      const payload = { name: ccName.trim(), number: ccNumber.trim() }
      const res = editingCc
        ? await updateCostCenter(editingCc.id, payload)
        : await createCostCenter(payload)
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        editingCc ? "Kostenstelle aktualisiert." : "Kostenstelle erstellt."
      )
      setCcOpen(false)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  function openNewPartyDialog() {
    setSelectedPartyId(customers[0]?.id ?? "")
    setSelectedPartyName("")
    setPartyDebtor("")
    setPartyCreditor("")
    setPartyVendor(false)
    setPartyDialogOpen(true)
  }

  function openEditPartyDialog(p: AccountingParty) {
    setSelectedPartyId(p.id)
    setSelectedPartyName(p.name)
    setPartyDebtor(p.debtorNumber)
    setPartyCreditor(p.creditorNumber)
    setPartyVendor(p.isVendor)
    setPartyDialogOpen(true)
  }

  async function handleSaveParty(e: React.FormEvent) {
    e.preventDefault()
    if (!selectedPartyId) {
      toast.error("Bitte wähle einen Kunden oder Lieferanten aus.")
      return
    }
    if (!partyDebtor.trim() && !partyCreditor.trim()) {
      toast.error("Bitte eine Debitoren- oder Kreditorennummer angeben.")
      return
    }
    setSaving(true)
    try {
      const res = await updateAccountingParty(selectedPartyId, {
        debtorNumber: partyDebtor.trim(),
        creditorNumber: partyCreditor.trim(),
        isVendor: partyVendor,
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("Debitoren-/Kreditorennummer gespeichert.")
      setPartyDialogOpen(false)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function handleClearParty(p: AccountingParty) {
    const res = await updateAccountingParty(p.id, {
      debtorNumber: "",
      creditorNumber: "",
      isVendor: p.isVendor,
    })
    if (!res.ok) {
      toast.error(res.error)
    } else {
      toast.success("Zuordnung entfernt.")
      router.refresh()
    }
  }

  return (
    <Tabs
      value={activeTab}
      onValueChange={(v) => v && setActiveTab(v)}
      className="w-full"
    >
      {/* Tabs links + passender Action-Button rechts auf derselben Zeile */}
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <TabsList variant="chips" className="flex flex-wrap">
          <TabsTrigger value="payment-accounts">Zahlungskonten</TabsTrigger>
          <TabsTrigger value="payment-methods">Zahlungsmethoden</TabsTrigger>
          <TabsTrigger value="cost-centers">Kostenstellen</TabsTrigger>
          <TabsTrigger value="debtors">
            Debitoren- &amp; Kreditorennummern
          </TabsTrigger>
        </TabsList>

        <div>
          {activeTab === "payment-accounts" && (
            <Button onClick={() => openAccountDialog()}>
              <PlusIcon className="size-4" />
              Zahlungskonto hinzufügen
            </Button>
          )}
          {activeTab === "payment-methods" && (
            <Button onClick={() => setMethodOpen(true)}>
              <PlusIcon className="size-4" />
              Zahlungsmethode erstellen
            </Button>
          )}
          {activeTab === "cost-centers" && (
            <Button onClick={() => openCostCenterDialog()}>
              <PlusIcon className="size-4" />
              Kostenstelle erstellen
            </Button>
          )}
          {activeTab === "debtors" && (
            <Button
              disabled={customers.length === 0}
              onClick={openNewPartyDialog}
            >
              <PlusIcon className="size-4" />
              Nummer anlegen
            </Button>
          )}
        </div>
      </div>

      {/* 1. Zahlungskonten */}
      <TabsContent value="payment-accounts">
        <DataTable
          columns={["Name", "Typ", "Standard", "Saldo", ""]}
          numericColumns={[3]}
          empty="Noch keine Zahlungskonten angelegt."
          rowKeys={paymentAccounts.map((acc) => acc.id)}
          rows={paymentAccounts.map((acc) => [
            <div key="name">
              <div className="font-medium">{acc.name}</div>
              {(acc.iban || acc.bankName) && (
                <div className="text-xs text-muted-foreground">
                  {[acc.bankName, acc.iban].filter(Boolean).join(" · ")}
                </div>
              )}
            </div>,
            <span key="type" className="text-muted-foreground">
              {ACCOUNT_TYPE_LABEL[acc.accountType] ?? acc.accountType}
            </span>,
            acc.isDefault ? (
              <span
                key="default"
                className="inline-flex items-center gap-1 text-xs font-medium text-foreground dark:text-muted-foreground"
              >
                Standard
                <StarIcon className="size-3.5 fill-current" />
              </span>
            ) : (
              <button
                key="default"
                type="button"
                onClick={async () => {
                  const r = await setDefaultPaymentAccount(acc.id)
                  if (r.ok) {
                    toast.success(`${acc.name} als Standardkonto gesetzt.`)
                    router.refresh()
                  } else {
                    toast.error(r.error)
                  }
                }}
                className="text-xs text-foreground hover:underline dark:text-muted-foreground"
              >
                Als Standardkonto festlegen
              </button>
            ),
            <span key="balance" className="font-medium">
              {formatCents(acc.balanceCents)}
            </span>,
            <React.Fragment key="actions">
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Bearbeiten"
                onClick={() => openAccountDialog(acc)}
              >
                <PencilIcon className="size-3.5" />
              </Button>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Löschen"
                onClick={async () => {
                  const r = await deletePaymentAccount(acc.id)
                  if (r.ok) {
                    toast.success("Zahlungskonto gelöscht.")
                    router.refresh()
                  } else {
                    toast.error(r.error)
                  }
                }}
              >
                <Trash2Icon className="size-3.5 text-muted-foreground" />
              </Button>
            </React.Fragment>,
          ])}
        />
      </TabsContent>

      {/* 2. Zahlungsmethoden */}
      <TabsContent value="payment-methods">
        <DataTable
          columns={["Name", "Standard", ""]}
          empty="Noch keine Zahlungsmethoden angelegt."
          rowKeys={paymentMethods.map((m) => m.id)}
          rows={paymentMethods.map((m) => [
            <span key="name" className="font-medium">
              {m.name}
            </span>,
            <button
              key="default"
              type="button"
              onClick={async () => {
                const r = await setDefaultPaymentMethod(m.id)
                if (r.ok) {
                  toast.success(`${m.name} als Standard gesetzt.`)
                  router.refresh()
                } else {
                  toast.error(r.error)
                }
              }}
              title="Als Standard festlegen"
              aria-label="Als Standard festlegen"
              className="inline-flex items-center text-muted-foreground hover:text-foreground"
            >
              <StarIcon
                className={`size-4 ${
                  m.isDefault
                    ? "fill-muted-foreground text-muted-foreground"
                    : "text-muted-foreground"
                }`}
              />
            </button>,
            m.isSystem ? (
              <span
                key="actions"
                title="Systemstandard"
                role="img"
                aria-label="Systemstandard, nicht änderbar"
                className="inline-flex size-7 items-center justify-center text-muted-foreground"
              >
                <LockIcon aria-hidden className="size-3.5" />
              </span>
            ) : (
              <Button
                key="actions"
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Löschen"
                onClick={async () => {
                  const r = await deletePaymentMethod(m.id)
                  if (r.ok) {
                    toast.success("Zahlungsmethode gelöscht.")
                    router.refresh()
                  } else {
                    toast.error(r.error)
                  }
                }}
              >
                <Trash2Icon className="size-3.5 text-muted-foreground" />
              </Button>
            ),
          ])}
        />
      </TabsContent>

      {/* 3. Kostenstellen */}
      <TabsContent value="cost-centers">
        <DataTable
          columns={["Name", "Nummer", ""]}
          empty="Noch keine Kostenstellen angelegt."
          rowKeys={costCenters.map((cc) => cc.id)}
          rows={costCenters.map((cc) => [
            <span key="name" className="font-medium">
              {cc.name}
            </span>,
            <span
              key="number"
              className="font-mono text-xs text-muted-foreground"
            >
              {cc.number || "–"}
            </span>,
            <React.Fragment key="actions">
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Bearbeiten"
                onClick={() => openCostCenterDialog(cc)}
              >
                <PencilIcon className="size-3.5" />
              </Button>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Löschen"
                onClick={async () => {
                  const r = await deleteCostCenter(cc.id)
                  if (r.ok) {
                    toast.success("Kostenstelle gelöscht.")
                    router.refresh()
                  } else {
                    toast.error(r.error)
                  }
                }}
              >
                <Trash2Icon className="size-3.5 text-muted-foreground" />
              </Button>
            </React.Fragment>,
          ])}
        />
      </TabsContent>

      {/* 4. Debitoren- & Kreditorennummern (nur manuell angelegte) */}
      <TabsContent value="debtors">
        <ListView label="Debitoren- und Kreditorennummern">
          <ToolbarFrame onSubmit={(e) => e.preventDefault()}>
            <SearchField
              value={partySearch}
              onChange={(e) => setPartySearch(e.target.value)}
              placeholder="Nach Kunde oder Lieferant suchen …"
            />
            <div className="flex flex-wrap items-center gap-1">
              <Input
                value={debtorFilter}
                onChange={(e) => setDebtorFilter(e.target.value)}
                placeholder="Debitorennummer"
                aria-label="Debitorennummer"
                className="w-auto min-w-36 flex-1 md:w-40 md:flex-none"
              />
              <Input
                value={creditorFilter}
                onChange={(e) => setCreditorFilter(e.target.value)}
                placeholder="Kreditorennummer"
                aria-label="Kreditorennummer"
                className="w-auto min-w-36 flex-1 md:w-40 md:flex-none"
              />
              {(partySearch || debtorFilter || creditorFilter) && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Suche und Filter zurücksetzen"
                  onClick={() => {
                    setPartySearch("")
                    setDebtorFilter("")
                    setCreditorFilter("")
                  }}
                >
                  <XIcon />
                </Button>
              )}
            </div>
          </ToolbarFrame>
          <DataTable
            columns={[
              "Typ",
              "Knd.-Nr.",
              "Name",
              "Debitorennummer",
              "Kreditorennummer",
              "",
            ]}
            empty={
              partySearch || debtorFilter || creditorFilter
                ? "Keine passenden Nummern gefunden."
                : "Noch keine Debitoren- oder Kreditorennummern manuell angelegt."
            }
            rowKeys={filteredParties.map((p) => p.id)}
            rows={filteredParties.map((p) => [
              <Badge key="type" variant="outline">
                {p.isVendor ? "Lieferant" : "Kunde"}
              </Badge>,
              <span
                key="number"
                className="font-mono text-xs text-muted-foreground"
              >
                {p.number || "–"}
              </span>,
              <span key="name" className="font-medium">
                {p.name}
              </span>,
              <span key="debtor" className="font-mono text-xs">
                {p.debtorNumber || "–"}
              </span>,
              <span key="creditor" className="font-mono text-xs">
                {p.creditorNumber || "–"}
              </span>,
              <React.Fragment key="actions">
                <Button
                  type="button"
                  size="icon-xs"
                  variant="ghost"
                  aria-label="Nummern bearbeiten"
                  onClick={() => openEditPartyDialog(p)}
                >
                  <PencilIcon className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  size="icon-xs"
                  variant="ghost"
                  aria-label="Zuordnung entfernen"
                  onClick={() => handleClearParty(p)}
                >
                  <Trash2Icon className="size-3.5 text-muted-foreground" />
                </Button>
              </React.Fragment>,
            ])}
          />
        </ListView>
      </TabsContent>

      {/* Dialog: Zahlungskonto */}
      <Dialog open={accOpen} onOpenChange={setAccOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {editingAcc
                ? "Zahlungskonto bearbeiten"
                : "Zahlungskonto hinzufügen"}
            </DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSaveAccount} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Name</Label>
              <Input
                required
                value={accName}
                onChange={(e) => setAccName(e.target.value)}
                placeholder="z. B. Geschäftskonto, Mollie, Stripe, Steuern"
              />
            </FieldScope>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Typ</Label>
                <Select
                  value={accType}
                  onValueChange={(v) =>
                    v && setAccType(v as PaymentAccount["accountType"])
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="bank">Bankkonto</SelectItem>
                    <SelectItem value="online">Online-Konto</SelectItem>
                    <SelectItem value="mollie">Mollie</SelectItem>
                    <SelectItem value="stripe">Stripe</SelectItem>
                    <SelectItem value="clearing">Verrechnung</SelectItem>
                    <SelectItem value="cash">Kasse</SelectItem>
                  </SelectContent>
                </Select>
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Anfangsbestand (EUR)</Label>
                <Input
                  className="text-right tabular-nums"
                  value={accOpening}
                  onChange={(e) => setAccOpening(e.target.value)}
                />
              </FieldScope>
            </div>
            <FieldScope className="space-y-1.5">
              <Label>Bankname / Anbieter (optional)</Label>
              <Input
                value={accBankName}
                onChange={(e) => setAccBankName(e.target.value)}
                placeholder="z. B. FINOM, Sparkasse, Mollie"
              />
            </FieldScope>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>IBAN (optional)</Label>
                <Input
                  value={accIban}
                  onChange={(e) => setAccIban(e.target.value)}
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>BIC (optional)</Label>
                <Input
                  value={accBic}
                  onChange={(e) => setAccBic(e.target.value)}
                />
              </FieldScope>
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setAccOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Zahlungsmethode */}
      <Dialog open={methodOpen} onOpenChange={setMethodOpen}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>Zahlungsmethode erstellen</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSaveMethod} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Name</Label>
              <Input
                required
                value={methodName}
                onChange={(e) => setMethodName(e.target.value)}
                placeholder="z. B. Kreditkarte, Klarna"
              />
            </FieldScope>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setMethodOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Erstellen"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Kostenstelle */}
      <Dialog open={ccOpen} onOpenChange={setCcOpen}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>
              {editingCc ? "Kostenstelle bearbeiten" : "Kostenstelle erstellen"}
            </DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSaveCostCenter} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Name</Label>
              <Input
                required
                value={ccName}
                onChange={(e) => setCcName(e.target.value)}
                placeholder="z. B. Vertrieb, IT-Infrastruktur"
              />
            </FieldScope>
            <FieldScope className="space-y-1.5">
              <Label>Nummer</Label>
              <Input
                value={ccNumber}
                onChange={(e) => setCcNumber(e.target.value)}
                placeholder="z. B. KST-100"
              />
            </FieldScope>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setCcOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Debitoren-/Kreditorennummer manuell anlegen oder bearbeiten */}
      <Dialog open={partyDialogOpen} onOpenChange={setPartyDialogOpen}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>
              {selectedPartyName
                ? selectedPartyName
                : "Debitoren-/Kreditorennummer anlegen"}
            </DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSaveParty} className="space-y-4">
            {!selectedPartyName && (
              <FieldScope className="space-y-1.5">
                <Label>Kunde / Lieferant</Label>
                <Select
                  value={selectedPartyId}
                  onValueChange={(v) => v && setSelectedPartyId(v)}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="Bitte auswählen" />
                  </SelectTrigger>
                  <SelectContent>
                    {customers.map((c) => (
                      <SelectItem key={c.id} value={c.id}>
                        {c.displayName}
                        {c.number ? ` (${c.number})` : ""}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </FieldScope>
            )}
            <FieldScope className="space-y-1.5">
              <Label>Debitorennummer (DATEV 10000–69999)</Label>
              <Input
                value={partyDebtor}
                onChange={(e) => setPartyDebtor(e.target.value)}
                placeholder="z. B. 10001"
              />
            </FieldScope>
            <FieldScope className="space-y-1.5">
              <Label>Kreditorennummer (DATEV 70000–99999)</Label>
              <Input
                value={partyCreditor}
                onChange={(e) => setPartyCreditor(e.target.value)}
                placeholder="z. B. 70001"
              />
            </FieldScope>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={partyVendor}
                onCheckedChange={(checked) => setPartyVendor(checked === true)}
              />
              <span>Auch als Lieferant führen</span>
            </label>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setPartyDialogOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere…" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </Tabs>
  )
}
