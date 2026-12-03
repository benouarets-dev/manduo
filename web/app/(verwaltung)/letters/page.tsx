import { MailIcon } from "lucide-react"
import type { Metadata } from "next"

import { LetterCreateDialog } from "@/components/collab/letter-dialog"
import { LetterRowMenu } from "@/components/collab/letter-row-menu"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { deliveryDefaults, loadMailOverview } from "@/lib/document-delivery"
import { Pager } from "@/components/pager"
import type { BillingProfile } from "@/components/settings/billing-profile"
import { Badge } from "@/components/ui/badge"
import {
  api,
  type Branding,
  type BusinessLetterPage,
  type CustomerPage,
  type Me,
  type Members,
  type NumberRange,
  type TextTemplate,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { listSearch, pageQuery } from "@/lib/paging"
import { canManage, canTrack, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Geschäftsbriefe" }

export default async function Page({ searchParams }: PageProps<"/letters">) {
  const query = await searchParams
  const [
    me,
    letters,
    customers,
    members,
    branding,
    profile,
    templates,
    numberRanges,
  ] = await Promise.all([
    api<Me>("/v1/me"),
    api<BusinessLetterPage>(
      `/v1/letters?${pageQuery(query, "businessLetters")}`
    ),
    optionalFeature(api<CustomerPage>("/v1/customers?limit=200")),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<BillingProfile | null>("/v1/billing-profile")),
    optionalFeature(
      api<{ items: TextTemplate[] }>("/v1/text-templates?docType=letter_body")
    ),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
  ])
  const nextLetterRef =
    numberRanges?.items?.find((r) => r.kind === "letter")?.preview ?? null

  const customerOptions = (customers?.items ?? []).map((c) => ({
    id: c.id,
    name: c.displayName || c.name || "Kunde ohne Namen",
    primaryContact: c.primaryContact,
    number: c.number,
    street: c.street,
    postalCode: c.postalCode,
    city: c.city,
  }))
  const today = new Date().toISOString().slice(0, 10)
  // Absenden je Zeile: Kunden und Postfächer nur einmal laden.
  const mail = canTrack(me) ? await loadMailOverview() : null
  const customerById = new Map((customers?.items ?? []).map((c) => [c.id, c]))
  const deliveries = canTrack(me)
    ? await Promise.all(
        letters.items.map((letter) =>
          deliveryDefaults({
            kind: "letter",
            label: "Schreiben",
            number: letter.number,
            date: letter.letterDate,
            customerId: letter.customerId,
            me,
            customer: customerById.get(letter.customerId) ?? null,
            mail,
          })
        )
      )
    : []

  return (
    <>
      <PageHeader
        icon={MailIcon}
        title="Geschäftsbriefe"
        info="Persönliche Schreiben und Serienbriefe direkt auf dem DIN-5008-Briefbogen bearbeiten. Entwürfe bleiben bis zum Versand änderbar."
      >
        {canTrack(me) && (
          <LetterCreateDialog
            customers={customerOptions}
            members={members?.items ?? []}
            branding={branding}
            profile={profile ?? null}
            templates={templates?.items ?? []}
            defaultDate={today}
            defaultOurRef={me.externalRef}
            nextLetterRef={nextLetterRef}
          />
        )}
      </PageHeader>
      <ListView>
        <ListToolbar list="businessLetters" />
        <DataTable
          columns={["Referenz", "Betreff", "Empfänger", "Status", "Datum", ""]}
          empty={
            listSearch(query)
              ? "Keine passenden Geschäftsbriefe gefunden."
              : "Noch keine Geschäftsbriefe erstellt."
          }
          rows={letters.items.map((letter, index) => {
            const isDraft = letter.status === "draft"
            return [
              <code key="nr" className="font-mono text-xs">
                {letter.number}
              </code>,
              <div key="s" className="flex flex-col">
                <span className="font-medium">{letter.subject}</span>
                {letter.batchTitle && (
                  <span className="text-xs text-muted-foreground">
                    Serie: {letter.batchTitle}
                  </span>
                )}
              </div>,
              letter.customer,
              <span key="k" className="flex flex-wrap gap-1">
                <Badge variant={isDraft ? "outline" : "default"}>
                  {isDraft ? "Entwurf" : "Versendet"}
                </Badge>
                {letter.kind === "bulk" && (
                  <Badge variant="secondary">Serie</Badge>
                )}
                {letter.visibility === "customer" && (
                  <Badge variant="secondary">Portal</Badge>
                )}
              </span>,
              formatDate(letter.letterDate),
              <div key="a" className="flex justify-end">
                <LetterRowMenu
                  letter={letter}
                  edit={
                    canTrack(me)
                      ? {
                          customers: customerOptions,
                          members: members?.items ?? [],
                          branding,
                          profile: profile ?? null,
                          templates: templates?.items ?? [],
                          defaultDate: today,
                          defaultOurRef: me.externalRef,
                        }
                      : undefined
                  }
                  delivery={deliveries[index]}
                  canDelete={canManage(me)}
                />
              </div>,
            ]
          })}
        />
        <Pager total={letters.total} />
      </ListView>
    </>
  )
}
