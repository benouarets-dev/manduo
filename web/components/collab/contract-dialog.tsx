"use client"

import { ServerDocumentPreview } from "@/components/billing/server-document-preview"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  FilePenLineIcon,
  FilePlus2Icon,
  FileTextIcon,
  PlusIcon,
  ScrollTextIcon,
  SparklesIcon,
  Trash2Icon,
} from "lucide-react"
import * as React from "react"

import { DateInput } from "@/components/ui/date-input"
import { composeContract, updateComposedContract } from "./actions"
import { FolderPickerField } from "./document-explorer"
import { ActionForm } from "@/components/action-form"
import {
  DocumentStudioDialog,
  StudioToolbarToggle,
  type StudioInfoTopic,
} from "@/components/documents/document-studio-dialog"
import {
  applyRichCommandToElement,
  PAGE_BREAK_HTML,
  RichFormatToolbar,
} from "@/components/documents/rich-paper-editor"
import {
  SearchableCombobox,
  StudioField,
  studioInputClass,
  StudioSection,
  StudioSidebarTabs,
  SwitchRow,
} from "@/components/documents/studio-controls"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  BillingProfile,
  Branding,
  Document,
  DocumentFolder,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { OptionSelect } from "@/components/ui/option-select"
import { ContractPaper, type ContractPaperHandle } from "./contract-paper"
import {
  BUILTIN_PLACEHOLDERS,
  type ContractVariable,
  isBuiltinPlaceholder,
  resolvePlaceholders,
  VARIABLE_KEY_RE,
} from "./contract-placeholders"

export type ContractCustomerOption = {
  id: string
  name: string
  primaryContact?: string
  number?: string
  street?: string
  postalCode?: string
  city?: string
}

type ContractPreset = {
  id: string
  label: string
  title: string
  subtitle: string
  body: string
}

const CONTRACT_PRESETS: ContractPreset[] = [
  {
    id: "recurring",
    label: "Wiederkehrende Dienstleistungen",
    title: "Vertrag über wiederkehrende Dienstleistungen",
    subtitle: "",
    body: `<p>§1 Vertragsgegenstand</p>
<p>Der {{rolle_anbieter}} erbringt für den {{rolle_kunde}} fortlaufende Dienstleistungen im Bereich Website-Betreuung, technische Wartung und digitaler Infrastruktur.</p>
<p>Mögliche Leistungen sind insbesondere:</p>
<ul><li>Technische Betreuung der Website</li><li>Deployment neuer Versionen</li><li>Überwachung der Erreichbarkeit (Monitoring)</li><li>Unterstützung bei DNS-Konfiguration</li><li>SSL-Zertifikatsverwaltung</li><li>Sicherheits- und Softwareupdates</li><li>Technische Beratung</li></ul>
<p>§2 Vergütung</p>
<p>Die jährliche Vergütung beträgt, falls nicht in einem vorherigen Angebot anders vereinbart:</p>
<p style="text-align: center"><strong>800 EUR</strong> pro Jahr</p>
<p>Die Abrechnung erfolgt jährlich im Voraus. Rechnungen sind innerhalb von 14 Tagen ohne Abzug zahlbar.</p>
<p>§3 Vertragslaufzeit und Kündigung</p>
<p>Der Vertrag beginnt am {{vertragsbeginn}} und wird auf unbestimmte Zeit geschlossen. Er kann von beiden Parteien mit einer Frist von 14 Tagen vor Vertragsende gekündigt werden. Das Recht zur außerordentlichen Kündigung aus wichtigem Grund bleibt unberührt.</p>
<p>§4 Verfügbarkeit und Drittanbieter</p>
<p>Der {{rolle_anbieter}} übernimmt keine Gewähr für die Verfügbarkeit von Leistungen Dritter, insbesondere von:</p>
<ul><li>Hosting-Anbietern</li><li>Domain-Registraren</li><li>DNS-Dienstleistern</li><li>CDN-Anbietern</li></ul>
<p>§5 Datenschutz</p>
<p>Soweit für die Leistungserbringung erforderlich, verarbeitet der {{rolle_anbieter}} personenbezogene Daten ausschließlich im Rahmen der geltenden Datenschutzgesetze. Sofern gesetzlich erforderlich, schließen die Parteien einen gesonderten Auftragsverarbeitungsvertrag.</p>
<p>§6 Schlussbestimmungen</p>
<p>Änderungen und Ergänzungen dieses Vertrages bedürfen der Textform.</p>
<p>Sollten einzelne Bestimmungen dieses Vertrages unwirksam sein oder werden, bleibt die Wirksamkeit der übrigen Bestimmungen unberührt.</p>
<p>Es gilt das Recht der Bundesrepublik Deutschland.</p>`,
  },
  {
    id: "service",
    label: "Dienstleistungsvertrag",
    title: "Dienstleistungsvertrag",
    subtitle:
      "Vereinbarung über fortlaufende Beratungs- und IT-Dienstleistungen",
    body: `<p><strong>§ 1 Vertragsgegenstand</strong></p>
<p>Der {{rolle_anbieter}} erbringt für den {{rolle_kunde}} die nachfolgend beschriebenen Dienstleistungen nach aktuellem Stand der Technik.</p>
<p><strong>§ 2 Leistungsumfang &amp; Mitwirkung</strong></p>
<ul><li>Laufende Betreuung, Beratung und Umsetzung gemäß Einzelabsprache</li><li>Bereitstellung erforderlicher Zugänge und Ansprechpartner durch den Auftraggeber</li></ul>
<p><strong>§ 3 Vergütung &amp; Zahlungsbedingungen</strong></p>
<p>Die Vergütung erfolgt gemäß gültiger Preisliste bzw. Einzelangebot zuzüglich der gesetzlichen Umsatzsteuer. Rechnungen sind innerhalb von 14 Tagen nach Erhalt ohne Abzug fällig.</p>
<p><strong>§ 4 Laufzeit &amp; Kündigung</strong></p>
<p>Dieser Vertrag beginnt am vereinbarten Startdatum und läuft auf unbestimmte Zeit. Er kann von beiden Parteien mit einer Frist von einem Monat zum Monatsende in Textform gekündigt werden.</p>
<p><strong>§ 5 Vertraulichkeit &amp; Datenschutz</strong></p>
<p>Beide Vertragsparteien verpflichten sich, sämtliche im Rahmen der Zusammenarbeit bekannt gewordenen Geschäfts- und Betriebsgeheimnisse streng vertraulich zu behandeln und die geltenden Bestimmungen der DSGVO einzuhalten.</p>
<p><strong>§ 6 Schlussbestimmungen</strong></p>
<p>Änderungen und Ergänzungen dieses Vertrags bedürfen der Textform. Es gilt das Recht der Bundesrepublik Deutschland. Sollten einzelne Bestimmungen unwirksam sein, bleibt die Wirksamkeit der übrigen Bestimmungen unberührt.</p>`,
  },
  {
    id: "project",
    label: "Werk- / Projektvertrag",
    title: "Projekt- und Werkvertrag",
    subtitle: "Umsetzung eines definierten Projekts mit Abnahme",
    body: `<p><strong>§ 1 Projektgegenstand</strong></p>
<p>Der Auftragnehmer erstellt für {{kunde}} das im beigefügten Angebot bzw. Leistungsbeschreibung definierte Werk.</p>
<p><strong>§ 2 Zeitplan &amp; Abnahme</strong></p>
<p>Nach Fertigstellung stellt der Auftragnehmer das Ergebnis zur Prüfung bereit. Der Auftraggeber erklärt die Abnahme innerhalb von 10 Werktagen oder meldet etwaige wesentliche Mängel schriftlich.</p>
<p><strong>§ 3 Vergütung &amp; Abschläge</strong></p>
<p>Die vereinbarte Projektvergütung wird anteilig bei Projektstart (50 %) sowie nach erfolgreicher Abnahme (50 %) in Rechnung gestellt.</p>
<p><strong>§ 4 Nutzungsrechte</strong></p>
<p>Mit vollständiger Bezahlung der vereinbarten Vergütung erhält der Auftraggeber die zeitlich und räumlich unbeschränkten einfachen Nutzungsrechte an den individuell erstellten Arbeitsergebnissen.</p>
<p><strong>§ 5 Schlussbestimmungen</strong></p>
<p>Es gilt deutsches Recht. Nebenabreden bedürfen der Textform.</p>`,
  },
  {
    id: "nda",
    label: "Geheimhaltungsvereinbarung (NDA)",
    title: "Geheimhaltungsvereinbarung (NDA)",
    subtitle: "Vereinbarung zum Schutz vertraulicher Informationen",
    body: `<p><strong>§ 1 Zweck der Vereinbarung</strong></p>
<p>Die Parteien ({{anbieter}} und {{kunde}}) beabsichtigen eine geschäftliche Zusammenarbeit und tauschen hierzu vertrauliche Informationen aus.</p>
<p><strong>§ 2 Vertrauliche Informationen</strong></p>
<p>Als vertraulich gelten sämtliche technischen, wirtschaftlichen, geschäftlichen oder personenbezogenen Informationen, Dokumente, Zugangsdaten und Konzepte, die einer Partei im Rahmen der Zusammenarbeit zugänglich gemacht werden.</p>
<p><strong>§ 3 Geheimhaltungspflicht</strong></p>
<ul><li>Vertrauliche Informationen dürfen ausschließlich für den vereinbarten Zweck genutzt werden.</li><li>Eine Weitergabe an Dritte ist ohne vorherige Zustimmung in Textform untersagt.</li><li>Die Informationen sind durch angemessene technische und organisatorische Maßnahmen zu schützen.</li></ul>
<p><strong>§ 4 Laufzeit</strong></p>
<p>Die Verpflichtung zur Geheimhaltung gilt ab Unterzeichnung und besteht für drei Jahre nach Beendigung der Zusammenarbeit fort.</p>`,
  },
  {
    id: "avv",
    label: "Auftragsverarbeitung (AVV / Art. 28 DSGVO)",
    title: "Vertrag zur Auftragsverarbeitung (AVV)",
    subtitle: "Gemäß Art. 28 Datenschutz-Grundverordnung (DSGVO)",
    body: `<p><strong>§ 1 Gegenstand &amp; Dauer</strong></p>
<p>Dieser Vertrag konkretisiert die datenschutzrechtlichen Rechte und Pflichten zwischen {{kunde}} (Verantwortlicher) und {{anbieter}} (Auftragsverarbeiter) im Zusammenhang mit dem Hauptvertrag ({{vertragsnummer}}).</p>
<p><strong>§ 2 Art und Zweck der Verarbeitung</strong></p>
<p>Verarbeitet werden Kommunikations-, Kontakt- und Projektdaten ausschließlich im Rahmen dokumentierter Weisungen des Verantwortlichen.</p>
<p><strong>§ 3 Technische und organisatorische Maßnahmen (TOM)</strong></p>
<p>Der Auftragsverarbeiter gewährleistet ein dem Risiko angemessenes Schutzniveau gemäß Art. 32 DSGVO (insbesondere Verschlüsselung, Zugriffsbeschränkungen, regelmäßige Sicherungen).</p>
<p><strong>§ 4 Unterauftragsverarbeiter &amp; Löschung</strong></p>
<p>Nach Beendigung der Leistungen werden alle im Auftrag verarbeiteten personenbezogenen Daten nach Wahl des Verantwortlichen zurückgegeben oder datenschutzkonform gelöscht, sofern keine gesetzliche Aufbewahrungspflicht besteht.</p>`,
  },
  {
    id: "sla",
    label: "Wartungs- & SLA-Vertrag",
    title: "Wartungs- und Service-Level-Vertrag",
    subtitle: "Laufende Wartung, Updates und garantierte Reaktionszeiten",
    body: `<p><strong>§ 1 Vertragsgegenstand</strong></p>
<p>{{anbieter}} übernimmt die technische Wartung, Sicherheitsupdates sowie den Support der vereinbarten Systeme für {{kunde}}.</p>
<p><strong>§ 2 Servicezeiten &amp; Reaktionszeiten</strong></p>
<ul><li>Reguläre Servicezeiten: Montag bis Freitag, 09:00 – 17:00 Uhr (außer gesetzliche Feiertage).</li><li>Kritische Störungen (Totalausfall): Reaktionszeit innerhalb von 4 Stunden.</li><li>Normale Anfragen: Reaktionszeit innerhalb eines Werktags.</li></ul>
<p><strong>§ 3 Monatliche Pauschale &amp; Laufzeit</strong></p>
<p>Die Abrechnung erfolgt monatlich im Voraus. Der Vertrag verlängert sich automatisch um jeweils einen weiteren Monat, sofern er nicht 14 Tage vor Ablauf gekündigt wird.</p>`,
  },
]

const contractInfoTopics: StudioInfoTopic[] = [
  {
    title: "Direkt im DIN-A4-Format (Arial) schreiben",
    body: "Der Vertrag wird exakt im gezeigten DIN-A4-Layout in Arial mit deinem Firmenlogo und Briefbogen-Footer als PDF gespeichert.",
  },
  {
    title: "Versionierung & spätere Bearbeitung",
    body: "Jede gespeicherte Änderung eines in Manduo geschriebenen Vertrags erzeugt automatisch eine neue Version (v2, v3, …), während ältere Fassungen revisionssicher erhalten bleiben.",
  },
  {
    title: "Elektronische Signatur",
    body: "Wenn ein Kunde verknüpft ist und „Zum Signieren vorbereiten“ aktiv ist, platziert Manduo die Unterschriftsfelder automatisch passend zum Unterschriftenblock.",
  },
]

function todayISO(): string {
  const now = new Date()
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, "0")
  const d = String(now.getDate()).padStart(2, "0")
  return `${y}-${m}-${d}`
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

              <StudioField
                label="Untertitel (optional)"
                htmlFor="contract-subtitle"
              >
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
                <StudioField
                  label="Beginn (optional)"
                  htmlFor="contract-effective"
                >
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
                        sublabel: [c.number, c.city]
                          .filter(Boolean)
                          .join(" · "),
                      })),
                    ]}
                    value={customerId}
                    onChange={handleSelectCustomer}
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
                  <textarea
                    id="contract-parties-intro"
                    rows={2}
                    value={partiesIntro}
                    onChange={(e) => setPartiesIntro(e.target.value)}
                    placeholder="z. B. [Name & Anschrift des Auftraggebers]"
                    className="w-full rounded-lg border bg-background px-3 py-2 text-sm outline-none focus:border-ring focus:ring-2 focus:ring-ring/20"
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
        )}

        {sidebarTab === "templates" && (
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
                Etwa {"{{preis}}"}: Werte „vor dem Versand“ legst du fest (im
                Muster als Vorgabe), Felder „beim Signieren“ füllt der Kunde
                selbst aus.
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
                        onChange={(e) =>
                          updateVariable(i, { label: e.target.value })
                        }
                        className={studioInputClass}
                      />
                    </StudioField>
                  </div>
                  {variableErrors[i] && (
                    <p className="text-xs text-destructive">
                      {variableErrors[i]}
                    </p>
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
                      <option value="signer">
                        Beim Signieren (vom Kunden)
                      </option>
                    </OptionSelect>
                  </StudioField>
                  {v.fillBy === "sender" && (
                    <StudioField label={isTemplate ? "Vorgabe" : "Wert"}>
                      <input
                        type="text"
                        value={v.value}
                        maxLength={500}
                        onChange={(e) =>
                          updateVariable(i, { value: e.target.value })
                        }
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
                        setVariables((prev) =>
                          prev.filter((_, idx) => idx !== i)
                        )
                      }
                    >
                      <Trash2Icon className="size-3" />
                      Entfernen
                    </Button>
                  </div>
                </div>
              ))}
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={addVariable}
              >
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
        )}

        {sidebarTab === "signature" && (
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
                  Dokumentseite einen Vertrag für einen Kunden und sende ihn
                  direkt zum Signieren.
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
                  Ohne zugeordneten Kunden wird der Vertrag als interner
                  Mustervertrag gespeichert.
                </p>
              )}
            </StudioSection>
          </>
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
