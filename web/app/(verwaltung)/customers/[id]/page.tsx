import Link from "next/link"
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  Building2Icon,
  UserIcon,
} from "lucide-react"
import type { Metadata } from "next"

import { setArchived } from "../actions"
import { ActionForm } from "@/components/action-form"
import { deleteItem } from "@/components/collab/actions"
import { SidebarCard } from "@/components/collab/ticket-sidebar"
import { ContactsSection } from "@/components/contacts/contacts-section"
import type { CustomerAddress } from "@/components/customers/address-actions"
import { CustomerAddressesSection } from "@/components/customers/addresses-section"
import { CustomerGDPRSection } from "@/components/customers/customer-gdpr-section"
import { CustomerPaymentMethod } from "@/components/customers/customer-payment-method"
import { CustomerDocuments } from "@/components/customers/customer-records"
import { CustomerWorkspace } from "@/components/customers/customer-workspace"
import { TransferBadge } from "@/components/customers/transfer-badge"
import { PageHeader } from "@/components/page-header"
import { RateSection } from "@/components/projects/rate-section"
import { CustomerStalwartSection } from "@/components/stalwart/customer-stalwart-section"
import {
  api,
  load,
  type ArticlePage,
  type ContactPage,
  type CustomerAnalytics,
  type CustomerCRMDetails,
  type Schemas,
  type CustomerStalwartOverview,
  type CustomerFilePage,
  type Me,
  type PaymentMethod,
  type Rate,
  type RetentionAssessment,
  type StalwartPackage,
} from "@/lib/api"
import {
  canBill,
  canManage,
  canTrack,
  canWriteSales,
  optional,
  optionalFeature,
} from "@/lib/roles"
import { pageQuery } from "@/lib/paging"
import { ObjectProperties } from "@/components/objects/object-properties"

const documentsParam = "documents"

export const metadata: Metadata = { title: "Kunde" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/customers/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/customers/${encodeURIComponent(id)}`
  const rawYear = typeof query.year === "string" ? query.year.trim() : ""
  const yearSuffix = /^\d{4}$/.test(rawYear) ? `?year=${rawYear}` : ""

  const documentQuery = pageQuery(
    query,
    "customerDocumentRecords",
    documentsParam
  )

  const [
    crm,
    analytics,
    contacts,
    addresses,
    articles,
    me,
    rate,
    retention,
    stalwartOv,
    stalwartPackages,
    documents,
    paymentMethods,
    linkedRecords,
  ] = await load(
    Promise.all([
      api<CustomerCRMDetails>(`${path}/crm`),
      api<CustomerAnalytics>(`${path}/analytics${yearSuffix}`),
      api<ContactPage>(`${path}/contacts?${pageQuery(query, "contacts")}`),
      optionalFeature(api<{ items: CustomerAddress[] }>(`${path}/addresses`)),
      optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
      api<Me>("/v1/me"),
      optional(api<Rate>(`${path}/rate`)),
      optionalFeature(api<RetentionAssessment>(`${path}/gdpr-retention`)),
      optionalFeature(api<CustomerStalwartOverview>(`${path}/stalwart`)),
      optionalFeature(
        api<{ items: StalwartPackage[] }>("/v1/stalwart/packages")
      ),
      api<CustomerFilePage>(`${path}/files?include=records&${documentQuery}`),
      optionalFeature(api<{ items: PaymentMethod[] }>("/v1/payment-methods")),
      optionalFeature(
        api<Schemas["CRMRelatedRecord"][]>(`${path}/crm-records`)
      ),
    ])
  )

  const customer = crm.customer
  const organization = customer.kind === "organization"
  const archived = customer.archivedAt !== null
  const kind = organization ? "Organisation (B2B)" : "Privatkunde"

  const validTabs = [
    "history",
    "analyses",
    "documents",
    "customer-prices",
    ...(stalwartOv ? ["subscriptions"] : []),
    "settings",
  ]
  const legacyTabs: Record<string, string> = {
    billing: "documents",
    quotes: "documents",
    orders: "documents",
    invoices: "documents",
    gutschriften: "documents",
    expenses: "documents",
    letters: "documents",
    email: "subscriptions",
    contacts: "settings",
    employees: "settings",
  }
  const rawTab = typeof query.tab === "string" ? query.tab : ""
  const requestedTab = Object.hasOwn(legacyTabs, rawTab)
    ? legacyTabs[rawTab]
    : rawTab
  const hasContactQuery = Boolean(
    query.q ||
    query.role ||
    query.approver ||
    query.status ||
    query.search ||
    query.role ||
    query.approval ||
    query.access ||
    query.page
  )
  const initialTab = validTabs.includes(requestedTab)
    ? requestedTab
    : hasContactQuery
      ? "settings"
      : "history"
  const canEditSettings = !archived && (canWriteSales(me) || canBill(me))

  return (
    <>
      <PageHeader
        icon={organization ? Building2Icon : UserIcon}
        title={customer.displayName}
        info={
          archived
            ? `${kind} · Archiviert`
            : `${kind}${customer.number ? ` · Nr. ${customer.number}` : ""}`
        }
      >
        <TransferBadge customer={customer} />
        {archived && canManage(me) && (
          <ActionForm
            key="delete"
            action={deleteItem.bind(
              null,
              "customers",
              customer.id,
              "/customers"
            )}
            submit="Löschen"
            variant="destructive"
            confirm="Der Kunde wird mit Kontakten und Brand-Kit endgültig gelöscht. Das geht nur ohne Belege, Projekte, Tickets und aufzubewahrende Dokumente."
          />
        )}
        {archived ? (
          <ActionForm
            key="restore"
            action={setArchived.bind(null, customer.id, false)}
            submit={
              <>
                <ArchiveRestoreIcon /> Wiederherstellen
              </>
            }
            variant="outline"
          />
        ) : (
          <ActionForm
            key="archive"
            action={setArchived.bind(null, customer.id, true)}
            submit={
              <>
                <ArchiveIcon /> Archivieren
              </>
            }
            variant="outline"
            confirm="Der Kunde kann nicht mehr geändert werden und verliert den Zugang zum Portal. Du kannst ihn jederzeit wiederherstellen."
          />
        )}
      </PageHeader>

      <CustomerWorkspace
        customer={customer}
        profile={crm.profile}
        prices={crm.prices}
        analytics={analytics}
        articles={articles?.items ?? []}
        initialTab={initialTab}
        readOnly={archived}
        canWriteSales={canWriteSales(me)}
        canWriteNotes={!archived && canTrack(me)}
        contacts={contacts}
        propertiesSlot={
          <SidebarCard title="Weitere Felder">
            <div className="px-2.5 pb-2">
              <ObjectProperties
                object="customers"
                id={id}
                canManage={canManage(me)}
                compact
              />
            </div>
          </SidebarCard>
        }
        linkedRecordsSlot={
          linkedRecords &&
          linkedRecords.length > 0 && (
            <SidebarCard
              title="Verknüpfte Datensätze"
              count={linkedRecords.length}
            >
              <ul className="flex flex-col px-2 pb-2">
                {linkedRecords.map((record) => (
                  <li key={`${record.tableKey}-${record.id}`}>
                    <Link
                      href={`/crm/${record.tableKey}?q=${record.id}`}
                      className="flex min-w-0 items-baseline gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent"
                    >
                      <span className="truncate font-medium">
                        {record.name}
                      </span>
                      <span className="ml-auto shrink-0 text-xs text-muted-foreground">
                        {record.tableName}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </SidebarCard>
          )
        }
        documentsSlot={<CustomerDocuments page={documents} />}
        paymentMethodSlot={
          (paymentMethods || canBill(me)) && (
            <CustomerPaymentMethod
              customerId={customer.id}
              methodId={customer.paymentMethodId}
              methods={paymentMethods?.items ?? []}
              readOnly={!paymentMethods || !canEditSettings}
              subscriptionSEPAAllowed={customer.subscriptionSepaAllowed}
              canSetSubscriptionPayment={!archived && canBill(me)}
            />
          )
        }
        contactsSlot={
          <ContactsSection
            title={organization ? "Mitarbeiter" : "Portalzugang"}
            description={
              organization
                ? "Ansprechpartner dieser Organisation und ihr Zugang zum Portal."
                : "Zugang des Privatkunden zum Portal."
            }
            contacts={contacts}
            customer={customer.id}
            person={!organization}
            readOnly={!canEditSettings}
          />
        }
        addressesSlot={
          <CustomerAddressesSection
            customerId={customer.id}
            addresses={addresses?.items ?? []}
            readOnly={archived || customer.managed}
            managed={customer.managed}
          />
        }
        rateSlot={
          rate ? (
            <RateSection
              scope="customer"
              id={customer.id}
              rate={rate}
              hint={`Sonderstundensatz für ${customer.displayName}. Gilt für alle Projekte ohne eigene Vereinbarung.`}
              readOnly={archived || !canWriteSales(me)}
            />
          ) : undefined
        }
        gdprSlot={
          canManage(me) && retention ? (
            <CustomerGDPRSection
              customerId={customer.id}
              assessment={retention}
            />
          ) : undefined
        }
        subscriptionCount={stalwartOv?.subscriptions.length ?? 0}
        stalwartSlot={
          stalwartOv ? (
            <CustomerStalwartSection
              customerId={customer.id}
              overview={stalwartOv}
              packages={stalwartPackages?.items ?? []}
              canManage={!archived && canWriteSales(me)}
            />
          ) : undefined
        }
      />
    </>
  )
}
