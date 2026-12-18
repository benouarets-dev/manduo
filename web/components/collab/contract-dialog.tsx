"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  FilePenLineIcon,
  FilePlus2Icon,
  FileTextIcon,
  ScrollTextIcon,
} from "lucide-react"
import * as React from "react"

import { composeContract, updateComposedContract } from "./actions"
import { ActionForm } from "@/components/action-form"
import {
  DocumentStudioDialog,
  StudioToolbarToggle,
} from "@/components/documents/document-studio-dialog"
import {
  applyRichCommandToElement,
  PAGE_BREAK_HTML,
  RichFormatToolbar,
} from "@/components/documents/rich-paper-editor"
import { StudioSidebarTabs } from "@/components/documents/studio-controls"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  BillingProfile,
  Branding,
  Document,
  DocumentFolder,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { ContractPaper, type ContractPaperHandle } from "./contract-paper"
import {
  type ContractVariable,
  isBuiltinPlaceholder,
  resolvePlaceholders,
  VARIABLE_KEY_RE,
} from "./contract-placeholders"
import {
  CONTRACT_PRESETS,
  type ContractPreset,
  contractInfoTopics,
  todayISO,
} from "./contract-presets"
import {
  ContractGeneralTab,
  ContractSignatureTab,
  ContractTemplatesTab,
} from "./contract-sidebar-tabs"

export type ContractCustomerOption = {
  id: string
  name: string
  primaryContact?: string
  number?: string
  street?: string
  postalCode?: string
  city?: string
}

export function ContractStudioDialog({
  customers,
  folders,
  branding,
  profile,
  defaultFolder = "",
  suggestedContractNumber,
  document: existingDoc,
  triggerLabel,
  triggerVariant = "default",
  open: controlledOpen,
  onOpenChange,
  hideTrigger = false,
}: {
  customers: ContractCustomerOption[]
  folders: DocumentFolder[]
  branding: Branding | null
  profile: BillingProfile | null
  defaultFolder?: string
  suggestedContractNumber?: string
  /** Vorhandener Manduo-Vertrag zum Bearbeiten (speichert neue Version). */
  document?: Document
  triggerLabel?: string
  triggerVariant?: "default" | "outline"
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const isEdit = Boolean(existingDoc)
  const src = existingDoc?.sourceData
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(false)
  const open = controlledOpen ?? uncontrolledOpen
  const setOpen = onOpenChange ?? setUncontrolledOpen
  const [sidebarTab, setSidebarTab] = React.useState<string>("general")

  const [customerId, setCustomerId] = React.useState(
    existingDoc?.customerId ?? ""
  )
  const [folder, setFolder] = React.useState(
    existingDoc?.folder ?? (defaultFolder || "Verträge")
  )
  const [title, setTitle] = React.useState(
    src?.title ?? existingDoc?.name ?? ""
  )
  const [subtitle, setSubtitle] = React.useState(src?.subtitle ?? "")
  const [contractNumber, setContractNumber] = React.useState(
    src?.contractNumber ?? suggestedContractNumber ?? ""
  )
  const [contractDate, setContractDate] = React.useState(
    src?.contractDate ?? todayISO()
  )
  const [effectiveDate, setEffectiveDate] = React.useState(
    src?.effectiveDate ?? ""
  )
  const [validUntil, setValidUntil] = React.useState(src?.validUntil ?? "")
  const [place, setPlace] = React.useState(src?.place ?? profile?.city ?? "")
  const [partiesIntro, setPartiesIntro] = React.useState(
    src?.partiesIntro ?? ""
  )
  const [body, setBody] = React.useState(
    () => src?.body ?? CONTRACT_PRESETS[0].body
  )
  const [isTemplate, setIsTemplate] = React.useState(src?.isTemplate ?? false)
  const [variables, setVariables] = React.useState<ContractVariable[]>(() =>
    (src?.variables ?? []).map((v) => ({
      ...v,
      fillBy: v.fillBy === "signer" ? "signer" : "sender",
    }))
  )
  const [totalPages, setTotalPages] = React.useState(1)
  const [showSignatureBlock, setShowSignatureBlock] = React.useState(
    src?.showSignatureBlock ?? true
  )
  const [providerRoleLabel, setProviderRoleLabel] = React.useState(
    src?.providerRoleLabel || "Anbieter"
  )
  const [providerSignerName, setProviderSignerName] = React.useState(
    src?.providerSignerName || profile?.contact || branding?.ownerName || ""
  )
  const [customerRoleLabel, setCustomerRoleLabel] = React.useState(
    src?.customerRoleLabel || "Kunde"
  )
  const [customerSignerName, setCustomerSignerName] = React.useState(
    src?.customerSignerName ?? ""
  )
  const [signable, setSignable] = React.useState(existingDoc?.signable ?? true)
  const [visibility, setVisibility] = React.useState<"internal" | "customer">(
    existingDoc?.visibility === "customer" ? "customer" : "internal"
  )
  const [retention, setRetention] = React.useState<number>(
    existingDoc?.retention ?? 0
  )
  const [showLogo, setShowLogo] = React.useState(true)
  const [showFoldMarks, setShowFoldMarks] = React.useState(
    src?.showFoldMarks ?? false
  )
  const [stationeryFooter, setStationeryFooter] = React.useState(
    src?.footerStyle === "stationery"
  )

  const paperRef = React.useRef<ContractPaperHandle>(null)
  const formId = React.useId()

  const selectedCustomer = React.useMemo(
    () => customers.find((c) => c.id === customerId) ?? null,
    [customers, customerId]
  )

  const handleSelectCustomer = (nextId: string) => {
    setCustomerId(nextId)
    const found = customers.find((c) => c.id === nextId)
    if (found) {
      setCustomerSignerName(found.primaryContact || found.name)
    } else {
      setCustomerSignerName("")
    }
  }

  const handleExecCommand = (command: string, value?: string) => {
    const el = paperRef.current?.editor()
    if (!el) return
    const nextHtml = applyRichCommandToElement(el, command, value)
    if (nextHtml !== null) setBody(nextHtml)
  }

  const applyPreset = (preset: ContractPreset) => {
    setTitle(preset.title)
    setSubtitle(preset.subtitle)
    setBody(preset.body)
  }

  const insertPlaceholder = (key: string) => {
    paperRef.current?.insertPlaceholder(key)
  }

  const updateVariable = (index: number, patch: Partial<ContractVariable>) => {
    setVariables((prev) =>
      prev.map((v, i) => (i === index ? { ...v, ...patch } : v))
    )
  }

  const addVariable = () => {
    setVariables((prev) => {
      let n = prev.length + 1
      while (prev.some((v) => v.key === `feld_${n}`)) n++
      return [
        ...prev,
        { key: `feld_${n}`, label: `Feld ${n}`, value: "", fillBy: "sender" },
      ]
    })
  }

  const companyName = profile?.name || "Ihr Unternehmen"
  const accent = branding?.accent || "#0052CC"
  const effectiveCustomer = isTemplate ? null : selectedCustomer

  const placeholderValues = React.useMemo(
    () =>
      resolvePlaceholders({
        isTemplate,
        customer: effectiveCustomer
          ? {
              name: effectiveCustomer.name,
              number: effectiveCustomer.number,
              primaryContact: effectiveCustomer.primaryContact,
              street: effectiveCustomer.street,
              postalCode: effectiveCustomer.postalCode,
              city: effectiveCustomer.city,
            }
          : null,
        provider: {
          name: companyName,
          street: profile?.street,
          postalCode: profile?.postalCode,
          city: profile?.city,
          email: profile?.email,
          phone: profile?.phone,
          website: branding?.website,
          contact: profile?.contact,
        },
        providerSignerName,
        providerRoleLabel: providerRoleLabel.trim() || "Anbieter",
        customerRoleLabel: customerRoleLabel.trim() || "Kunde",
        contractNumber: isTemplate ? "" : contractNumber.trim(),
        contractDate,
        effectiveDate,
        validUntil,
        place: place.trim(),
        variables,
      }),
    [
      isTemplate,
      effectiveCustomer,
      companyName,
      profile,
      branding?.website,
      providerSignerName,
      providerRoleLabel,
      customerRoleLabel,
      contractNumber,
      contractDate,
      effectiveDate,
      validUntil,
      place,
      variables,
    ]
  )

  const providerLine = [
    companyName,
    profile?.street,
    [profile?.postalCode, profile?.city].filter(Boolean).join(" "),
  ]
    .filter(Boolean)
    .join(", ")
  const customerLine = effectiveCustomer
    ? [
        effectiveCustomer.name,
        effectiveCustomer.street,
        [effectiveCustomer.postalCode, effectiveCustomer.city]
          .filter(Boolean)
          .join(" "),
      ]
        .filter(Boolean)
        .join(", ")
    : ""
  const compactFooter = [
    !isTemplate && contractNumber.trim()
      ? `Vertrag ${contractNumber.trim()}`
      : "",
    contractDate ? formatDate(contractDate) : "",
  ].filter(Boolean)
  const signatureDateLine = contractDate
    ? place.trim()
      ? `${place.trim()}, ${formatDate(contractDate)}`
      : formatDate(contractDate)
    : ""
  const variableErrors = variables.map((v, i) =>
    !VARIABLE_KEY_RE.test(v.key)
      ? "Nur Kleinbuchstaben, Ziffern und _ (z. B. preis)."
      : isBuiltinPlaceholder(v.key)
        ? "Ist bereits ein eingebauter Platzhalter."
        : variables.findIndex((o) => o.key === v.key) !== i
          ? "Doppelt vergeben."
          : ""
  )

  const trigger = (
    <DialogPrimitive.Trigger
      render={
        <Button type="button" variant={triggerVariant}>
          {isEdit ? <FilePenLineIcon /> : <ScrollTextIcon />}
          {triggerLabel ??
            (isEdit ? "Vertrag bearbeiten" : "Vertrag schreiben")}
        </Button>
      }
    />
  )

  const topBar = (
    <div className="flex flex-wrap items-center gap-2">
      <RichFormatToolbar accentHex={accent} onCommand={handleExecCommand} />
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7 px-2 text-xs"
        onClick={() =>
          paperRef.current?.insertHTML(`${PAGE_BREAK_HTML}<p><br></p>`)
        }
      >
        <FilePlus2Icon className="size-3.5" />
        Seitenumbruch
      </Button>
    </div>
  )

  const sidebar = (
    <ActionForm
      id={formId}
      action={
        existingDoc
          ? updateComposedContract.bind(null, existingDoc.id)
          : composeContract
      }
      onSuccess={() => setOpen(false)}
      submit={isEdit ? "Neue Version speichern" : "Vertrag als PDF speichern"}
      className="flex min-h-0 flex-1 flex-col"
      footer={<></>}
    >
      <input
        type="hidden"
        name="customerId"
        value={isTemplate ? "" : customerId}
      />
      <input
        type="hidden"
        name="isTemplate"
        value={isTemplate ? "true" : "false"}
      />
      <input
        type="hidden"
        name="variablesJson"
        value={JSON.stringify(variables)}
      />
      <input type="hidden" name="name" value={title} />
      <input type="hidden" name="folder" value={folder} />
      <input type="hidden" name="visibility" value={visibility} />
      <input type="hidden" name="retention" value={String(retention)} />
      <input
        type="hidden"
        name="signable"
        value={!isTemplate && customerId && signable ? "true" : "false"}
      />
      <input type="hidden" name="title" value={title} />
      <input type="hidden" name="subtitle" value={subtitle} />
      <input type="hidden" name="contractNumber" value={contractNumber} />
      <input type="hidden" name="contractDate" value={contractDate} />
      <input type="hidden" name="effectiveDate" value={effectiveDate} />
      <input type="hidden" name="validUntil" value={validUntil} />
      <input type="hidden" name="place" value={place} />
      <input type="hidden" name="partiesIntro" value={partiesIntro} />
      <input type="hidden" name="body" value={body} />
      <input
        type="hidden"
        name="showSignatureBlock"
        value={showSignatureBlock ? "true" : "false"}
      />
      <input type="hidden" name="providerRoleLabel" value={providerRoleLabel} />
      <input
        type="hidden"
        name="providerSignerName"
        value={providerSignerName}
      />
      <input type="hidden" name="customerRoleLabel" value={customerRoleLabel} />
      <input
        type="hidden"
        name="customerSignerName"
        value={customerSignerName}
      />
      <input
        type="hidden"
        name="showFoldMarks"
        value={showFoldMarks ? "true" : "false"}
      />
      <input
        type="hidden"
        name="footerStyle"
        value={stationeryFooter ? "stationery" : "compact"}
      />

      <StudioSidebarTabs
        value={sidebarTab}
        onChange={setSidebarTab}
        tabs={[
          { id: "general", label: "Allgemein" },
          { id: "templates", label: "Vorlagen" },
          { id: "signature", label: "Signatur" },
        ]}
      />

      <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
        {sidebarTab === "general" && (
          <ContractGeneralTab
            customers={customers}
            folders={folders}
            isTemplate={isTemplate}
            setIsTemplate={setIsTemplate}
            customerId={customerId}
            onSelectCustomer={handleSelectCustomer}
            title={title}
            setTitle={setTitle}
            subtitle={subtitle}
            setSubtitle={setSubtitle}
            contractNumber={contractNumber}
            setContractNumber={setContractNumber}
            contractDate={contractDate}
            setContractDate={setContractDate}
            effectiveDate={effectiveDate}
            setEffectiveDate={setEffectiveDate}
            validUntil={validUntil}
            setValidUntil={setValidUntil}
            place={place}
            setPlace={setPlace}
            partiesIntro={partiesIntro}
            setPartiesIntro={setPartiesIntro}
            folder={folder}
            setFolder={setFolder}
            retention={retention}
            setRetention={setRetention}
          />
        )}

        {sidebarTab === "templates" && (
          <ContractTemplatesTab
            isTemplate={isTemplate}
            variables={variables}
            setVariables={setVariables}
            variableErrors={variableErrors}
            updateVariable={updateVariable}
            addVariable={addVariable}
            applyPreset={applyPreset}
            insertPlaceholder={insertPlaceholder}
          />
        )}

        {sidebarTab === "signature" && (
          <ContractSignatureTab
            isTemplate={isTemplate}
            customerId={customerId}
            showSignatureBlock={showSignatureBlock}
            setShowSignatureBlock={setShowSignatureBlock}
            providerRoleLabel={providerRoleLabel}
            setProviderRoleLabel={setProviderRoleLabel}
            providerSignerName={providerSignerName}
            setProviderSignerName={setProviderSignerName}
            customerRoleLabel={customerRoleLabel}
            setCustomerRoleLabel={setCustomerRoleLabel}
            customerSignerName={customerSignerName}
            setCustomerSignerName={setCustomerSignerName}
            signable={signable}
            setSignable={setSignable}
            visibility={visibility}
            setVisibility={setVisibility}
          />
        )}
      </div>
    </ActionForm>
  )

  const documentNode = (
    <ContractPaper
      ref={paperRef}
      body={body}
      onBodyChange={setBody}
      title={title}
      onTitleChange={setTitle}
      subtitle={subtitle}
      onSubtitleChange={setSubtitle}
      providerLine={providerLine}
      customerLine={customerLine}
      partiesIntro={partiesIntro}
      onPartiesIntroChange={setPartiesIntro}
      providerRoleLabel={providerRoleLabel.trim() || "Anbieter"}
      customerRoleLabel={customerRoleLabel.trim() || "Kunde"}
      placeholders={placeholderValues}
      showSignatureBlock={showSignatureBlock}
      signatureDateLine={signatureDateLine}
      providerSigner={
        providerSignerName ||
        profile?.contact ||
        branding?.ownerName ||
        companyName
      }
      customerSigner={
        customerSignerName ||
        effectiveCustomer?.primaryContact ||
        effectiveCustomer?.name ||
        ""
      }
      footer={
        stationeryFooter
          ? { kind: "stationery" }
          : { kind: "compact", lines: compactFooter }
      }
      branding={branding}
      profile={profile}
      showLogo={showLogo}
      showFoldMarks={showFoldMarks}
      onPagesChange={setTotalPages}
    />
  )

  return (
    <DocumentStudioDialog
      open={open}
      onOpenChange={setOpen}
      trigger={hideTrigger ? null : trigger}
      icon={FileTextIcon}
      title={
        isEdit
          ? `Vertrag bearbeiten (v${existingDoc?.version})`
          : "Neuer Vertrag"
      }
      badge={<Badge variant="outline">Arial · DIN A4</Badge>}
      infoTitle="Verträge direkt in Manduo schreiben"
      infoDescription="Erstelle, versioniere und signiere Verträge im einheitlichen Firmen-Layout."
      infoTopics={contractInfoTopics}
      topBar={topBar}
      footer={
        <>
          <div className="flex flex-wrap items-center gap-2">
            <StudioToolbarToggle
              label="Logo"
              active={showLogo}
              onToggle={setShowLogo}
            />
            <StudioToolbarToggle
              label="Falzmarken"
              active={showFoldMarks}
              onToggle={setShowFoldMarks}
            />
            <StudioToolbarToggle
              label="Briefbogen-Fußzeile"
              active={stationeryFooter}
              onToggle={setStationeryFooter}
            />
            <span className="ml-1 text-xs text-muted-foreground tabular-nums">
              {totalPages} {totalPages === 1 ? "Seite" : "Seiten"}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setOpen(false)}
            >
              Abbrechen
            </Button>
            <Button type="submit" form={formId} size="sm">
              {isEdit
                ? "Als neue Version speichern"
                : "Vertrag als PDF speichern"}
            </Button>
          </div>
        </>
      }
      sidebar={sidebar}
      document={documentNode}
      exactPreview={
        <ServerDocumentPreview
          formId={formId}
          target={
            existingDoc
              ? { kind: "contract", id: existingDoc.id }
              : { kind: "contract" }
          }
          title="Vertrag"
        />
      }
    />
  )
}
