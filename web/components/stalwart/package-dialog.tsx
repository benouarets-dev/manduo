"use client"

import { useState } from "react"

import { CreateDialog } from "@/components/create-dialog"
import { CheckboxField, TextField } from "@/components/field"
import { saveCreditPackForm } from "@/components/printing/actions"
import { saveStalwartPackage } from "@/components/stalwart/actions"
import { MailSelectField } from "@/components/stalwart/mail-select-field"
import { mailboxBillingCycles } from "@/components/stalwart/mailbox-cells"
import type { Article, PrintCreditPack, StalwartPackage } from "@/lib/api"
import { formatCents } from "@/lib/money"

export const packageKindLabels: Record<StalwartPackage["kind"], string> = {
  mailbox: "Postfach-Paket",
  storage_addon: "Speicher-Erweiterung",
  domain_addon: "Domain-Paket",
}

/** Dienste und ihre Pakettypen; der Dienst bestimmt, welche Typen zur Wahl stehen. */
export const PRINT_SERVICE = "Druckservice"
export const PRINT_CREDIT_KIND = "print_credit"
const serviceKinds: Record<string, [string, string][]> = {
  "E-Mail": Object.entries(packageKindLabels),
  [PRINT_SERVICE]: [[PRINT_CREDIT_KIND, "Druckguthaben"]],
}

const euros = (cents: number) =>
  (cents / 100).toLocaleString("de-DE", { minimumFractionDigits: 2 })

export function PackageDialog({
  articles,
  packageInfo,
  creditPack,
  tariffs = packageInfo ? [packageInfo] : [],
  onClose,
}: {
  articles: Article[]
  packageInfo?: StalwartPackage
  /** Bestehendes Druckguthaben zum Bearbeiten. */
  creditPack?: PrintCreditPack
  tariffs?: StalwartPackage[]
  onClose?: () => void
}) {
  const editing = Boolean(packageInfo || creditPack)
  const title = editing ? "Paket bearbeiten" : "Paket anlegen"
  const [open, setOpen] = useState(editing)
  const initialService = creditPack
    ? PRINT_SERVICE
    : (packageInfo?.service ?? "E-Mail")
  const [service, setService] = useState(initialService)
  const print = service === PRINT_SERVICE
  const [kind, setKind] = useState<string>(
    creditPack ? PRINT_CREDIT_KIND : (packageInfo?.kind ?? "mailbox")
  )
  // Ältere Pakete mit frei eingetragenem Dienst behalten ihren Dienst als Auswahl.
  const serviceOptions: [string, string][] = Object.keys(serviceKinds).map(
    (name) => [name, name]
  )
  if (!serviceKinds[initialService]) {
    serviceOptions.push([initialService, initialService])
  }
  const kindOptions = serviceKinds[service] ?? serviceKinds["E-Mail"]
  function chooseService(next: string) {
    setService(next)
    const kinds = serviceKinds[next] ?? serviceKinds["E-Mail"]
    if (!kinds.some(([value]) => value === kind)) setKind(kinds[0][0])
  }
  const articleOptions: [string, string][] = [["", "Kein Artikel verknüpft"]]
  for (const article of articles) {
    articleOptions.push([
      article.id,
      [
        `${article.number} – ${article.name}`,
        formatCents(article.priceCents),
        article.unit,
      ]
        .filter(Boolean)
        .join(" · "),
    ])
  }
  for (const tariff of tariffs) {
    if (
      tariff.articleId &&
      !articleOptions.some(([id]) => id === tariff.articleId)
    ) {
      articleOptions.push([
        tariff.articleId,
        [
          tariff.articleNumber,
          tariff.articleName || "Verknüpfter Artikel",
          tariff.articleUnit,
        ]
          .filter(Boolean)
          .join(" · "),
      ])
    }
  }

  const printSections = [
    {
      value: "credit",
      label: "Guthaben und Artikel",
      content: (
        <>
          <MailSelectField
            name="articleId"
            label="Artikel (Preis und Steuersatz)"
            defaultValue={creditPack?.articleId ?? ""}
            options={[["", "Artikel wählen …"], ...articleOptions.slice(1)]}
          />
          <TextField
            name="credit"
            label="Guthaben (€)"
            hint="Meist gleich dem Artikelpreis; mehr Guthaben als Preis ist ein Bonus."
            inputMode="decimal"
            required
            placeholder="20,00"
            defaultValue={creditPack ? euros(creditPack.creditCents) : ""}
          />
          <CheckboxField
            name="active"
            label="Im Marktplatz anbieten"
            defaultChecked={creditPack?.active ?? true}
          />
        </>
      ),
    },
  ]

  const sections = [
    {
      value: "package",
      label: "Paket-Daten",
      content: (
        <>
          <MailSelectField
            name="service"
            label="Dienst"
            options={serviceOptions}
            value={service}
            onValueChange={editing ? undefined : chooseService}
          />
          <MailSelectField
            key={service}
            name="kind"
            label="Pakettyp"
            options={kindOptions}
            value={kind}
            onValueChange={setKind}
          />
          <TextField
            name="name"
            label="Paketname"
            required
            maxLength={print ? 100 : 160}
            placeholder={print ? "Druckguthaben 20 €" : undefined}
            defaultValue={creditPack?.name ?? packageInfo?.name}
          />
          {!print && (
            <TextField
              name="description"
              label="Beschreibung"
              defaultValue={packageInfo?.description}
            />
          )}
        </>
      ),
    },
    {
      value: "quota",
      label: "Kontingent",
      content: (
        <>
          {kind !== "storage_addon" && (
            <TextField
              name="mailboxCount"
              label="Anzahl Postfächer"
              type="number"
              min={0}
              max={2147483647}
              defaultValue={String(packageInfo?.mailboxCount ?? 1)}
            />
          )}
          <TextField
            name="quotaGb"
            label="Speicher (GB)"
            inputMode="decimal"
            defaultValue={String(packageInfo ? packageInfo.quotaMb / 1024 : 10)}
          />
          <input
            type="hidden"
            name="billingCycle"
            value={packageInfo?.billingCycle ?? "monthly"}
          />
        </>
      ),
    },
    {
      value: "tariffs",
      label: "Tarife und Artikel",
      content: (
        <>
          {(
            [
              ["monthly", "monthlyArticleId"],
              ["yearly", "yearlyArticleId"],
              ["one_time", "oneTimeArticleId"],
            ] as const
          ).map(([cycle, field]) => (
            <MailSelectField
              key={cycle}
              name={field}
              label={`Artikel · ${mailboxBillingCycles[cycle]}`}
              defaultValue={
                tariffs.find((tariff) => tariff.billingCycle === cycle)
                  ?.articleId ?? ""
              }
              options={articleOptions}
            />
          ))}
        </>
      ),
    },
  ]

  return (
    <CreateDialog
      trigger={title}
      title={title}
      description="Lege das Kontingent fest und wähle für jeden Tarif den passenden Artikel."
      action={
        print
          ? saveCreditPackForm.bind(null, creditPack?.id ?? null)
          : saveStalwartPackage.bind(null, packageInfo?.id ?? null)
      }
      submit={editing ? "Änderungen speichern" : "Anlegen"}
      saveAnywhere={editing}
      hideTrigger={editing}
      sections={print ? [sections[0], ...printSections] : sections}
      open={open}
      onOpenChange={(open) => {
        setOpen(open)
        if (!open) {
          if (editing) onClose?.()
          else {
            setService("E-Mail")
            setKind("mailbox")
          }
        }
      }}
    />
  )
}
