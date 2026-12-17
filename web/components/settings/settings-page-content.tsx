import { AuditLogSection } from "@/components/settings/audit-log-section"
import { redirect } from "next/navigation"

import { RateSection } from "@/components/projects/rate-section"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import type {
  APIKeyList,
  AuditVerification,
  WebhookList,
} from "@/components/settings/actions"
import { APIKeysSection } from "@/components/settings/api-keys-section"
import { MCPConnections } from "@/components/settings/mcp-connections"
import { AccountingSettingsSection } from "@/components/settings/accounting-settings-section"
import { AppearanceSelect } from "@/components/settings/appearance-select"
import type { BillingProfile } from "@/components/settings/billing-profile"
import { BookingFeedCard } from "@/components/booking/feed-card"
import { BookingSettingsSection } from "@/components/settings/booking-settings-section"
import { BrandingSection } from "@/components/settings/branding-section"
import { CardLegalSection } from "@/components/settings/card-legal-section"
import { CompanySection } from "@/components/settings/company-section"
import { EnterpriseSection } from "@/components/settings/enterprise-section"
import { GDPRSection } from "@/components/settings/gdpr-section"
import { MailLegalSection } from "@/components/settings/mail-legal-section"
import {
  TenantTransferDownload,
  TenantTransferImport,
} from "@/components/settings/tenant-transfer"
import { PortalLegalSection } from "@/components/settings/portal-legal-section"
import { NumberRangesSection } from "@/components/settings/number-ranges-section"
import {
  SettingsWorkspace,
  type SettingsNavGroup,
  type SettingsNavKey,
} from "@/components/settings/settings-workspace"
import { SignatureSettingsSection } from "@/components/settings/signature-settings-section"
import { StaffMembersSection } from "@/components/settings/staff-members-section"
import { SubscriptionSection } from "@/components/settings/subscription-section"
import { AppsSection } from "@/components/settings/apps-section"
import { DataModelSection } from "@/components/settings/data-model-section"
import type { DataObject, TenantApp } from "@/components/objects/actions"
import { TaxSection } from "@/components/settings/tax-section"
import { TextTemplatesSection } from "@/components/settings/text-templates-section"
import { WebhooksSection } from "@/components/settings/webhooks-section"
import { Button } from "@/components/ui/button"
import {
  api,
  type AccountingParty,
  type BookingAvailabilityWindow,
  type BookingDateOverride,
  type BookingFeedStatus,
  type Branding,
  type CostCenter,
  type CustomerPage,
  type CustomRole,
  type DocuSealConfig,
  type EnterpriseSSOConfig,
  type GDPRRequest,
  type Me,
  type Members,
  type NumberRange,
  type PaymentAccount,
  type PaymentMethod,
  type Rate,
  type SaaSSubscription,
  type SignatureSettings,
  type SSOGroupMapping,
  type SupportAccessOverview,
  type TextTemplate,
} from "@/lib/api"
import {
  canManage,
  canWriteSales,
  optional,
  optionalFeature,
  staffRoles,
} from "@/lib/roles"

const TITLES: Record<SettingsNavKey, string> = {
  general: "Allgemein",
  company: "Unternehmen",
  employees: "Mitarbeiter & Zeichen",
  taxes: "Buchhaltung & Steuer",
  accounting: "Konten & Kostenstellen",
  branding: "Branding & Briefbogen",
  "text-templates": "Textvorlagen",
  "legal-texts": "Rechtstexte",
  "number-ranges": "Nummernkreise",
  "booking-page": "Buchungsseite",
  signatures: "Signaturen",
  subscription: "Tarif & Abo",
  enterprise: "Enterprise & SSO",
  privacy: "Datenschutz & DSGVO",
  api: "API & Sicherheit",
  webhooks: "Webhooks",
  audit: "Protokoll",
  apps: "Apps",
  "data-model": "Datenmodell",
}

export async function SettingsPageContent({
  tabParam,
  isModal,
  query = {},
}: {
  tabParam?: string | string[]
  isModal: boolean
  /** Weitere Parameter der Adresse, etwa die Filter des Protokolls. */
  query?: Record<string, string | string[] | undefined>
}) {
  const [
    me,
    rate,
    branding,
    apiKeys,
    audit,
    webhooks,
    profile,
    signatureSettings,
    docuseal,
    textTemplates,
    numberRanges,
    gdprRequests,
    subscription,
    supportAccess,
    customRoles,
    enterpriseSSO,
    ssoMappings,
    members,
    bookingAvailability,
    bookingOverrides,
    bookingFeed,
    paymentAccounts,
    paymentMethods,
    costCenters,
    accountingParties,
    allCustomers,
    dataObjects,
    tenantApps,
  ] = await Promise.all([
    api<Me>("/v1/me"),
    optional(api<Rate>("/v1/rate")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<APIKeyList>("/v1/api-keys")),
    optionalFeature(api<AuditVerification>("/v1/audit/verify")),
    optionalFeature(api<WebhookList>("/v1/webhooks")),
    optionalFeature(api<BillingProfile | null>("/v1/billing-profile")),
    optionalFeature(api<SignatureSettings>("/v1/signature-settings")),
    optionalFeature(api<DocuSealConfig>("/v1/integrations/docuseal")),
    optionalFeature(api<{ items: TextTemplate[] }>("/v1/text-templates")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
    optionalFeature(api<{ items: GDPRRequest[] }>("/v1/gdpr/requests")),
    optionalFeature(api<SaaSSubscription>("/v1/subscription")),
    optionalFeature(api<SupportAccessOverview>("/v1/support-access")),
    optionalFeature(api<{ items: CustomRole[] }>("/v1/roles")),
    optionalFeature(api<EnterpriseSSOConfig>("/v1/enterprise/sso")),
    optionalFeature(
      api<{ items: SSOGroupMapping[] }>("/v1/enterprise/group-mappings")
    ),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(
      api<{ items: BookingAvailabilityWindow[] }>("/v1/booking/availability")
    ),
    optionalFeature(
      api<{ items: BookingDateOverride[] }>("/v1/booking/overrides")
    ),
    optionalFeature(api<BookingFeedStatus>("/v1/booking/feed")),
    optionalFeature(api<{ items: PaymentAccount[] }>("/v1/payment-accounts")),
    optionalFeature(api<{ items: PaymentMethod[] }>("/v1/payment-methods")),
    optionalFeature(api<{ items: CostCenter[] }>("/v1/cost-centers")),
    optionalFeature(
      api<{ items: AccountingParty[] }>("/v1/accounting/parties")
    ),
    optionalFeature(api<CustomerPage>("/v1/customers?limit=200")),
    optionalFeature(api<{ items: DataObject[] }>("/v1/objects")),
    optionalFeature(api<{ items: TenantApp[] }>("/v1/apps")),
  ])

  const manage = canManage(me)
  const writeBooking = canWriteSales(me)
  const tabStr = typeof tabParam === "string" ? tabParam : undefined
  if (manage && tabStr === "payments") {
    redirect("/integrations?tab=payments")
  }

  const groups: SettingsNavGroup[] = [
    {
      label: "Profil",
      items: [
        { key: "general", label: "Allgemein", icon: "general" },
        ...(!manage && writeBooking
          ? [
              {
                key: "booking-page" as const,
                label: "Buchungsseite",
                icon: "booking-page" as const,
              },
            ]
          : []),
        ...(manage
          ? [
              {
                key: "api" as const,
                label: "API & Sicherheit",
                icon: "api" as const,
              },
              {
                key: "webhooks" as const,
                label: "Webhooks",
                icon: "webhooks" as const,
              },
            ]
          : []),
      ],
    },
    ...(manage
      ? [
          {
            label: "Anpassen",
            items: [
              { key: "apps" as const, label: "Apps", icon: "apps" as const },
              {
                key: "data-model" as const,
                label: "Datenmodell",
                icon: "data-model" as const,
              },
            ],
          },
          {
            label: "Unternehmen",
            items: [
              {
                key: "company" as const,
                label: "Unternehmen",
                icon: "company" as const,
              },
              {
                key: "employees" as const,
                label: "Mitarbeiter & Zeichen",
                icon: "employees" as const,
              },
              {
                key: "taxes" as const,
                label: "Buchhaltung & Steuer",
                icon: "taxes" as const,
              },
              {
                key: "accounting" as const,
                label: "Konten & Kostenstellen",
                icon: "accounting" as const,
              },
              {
                key: "branding" as const,
                label: "Branding",
                icon: "branding" as const,
              },
              {
                key: "text-templates" as const,
                label: "Textvorlagen",
                icon: "text-templates" as const,
              },
              {
                key: "legal-texts" as const,
                label: "Rechtstexte",
                icon: "legal-texts" as const,
              },
              {
                key: "number-ranges" as const,
                label: "Nummernkreise",
                icon: "number-ranges" as const,
              },
              {
                key: "booking-page" as const,
                label: "Buchungsseite",
                icon: "booking-page" as const,
              },
              ...(signatureSettings
                ? [
                    {
                      key: "signatures" as const,
                      label: "Signaturen",
                      icon: "signatures" as const,
                    },
                  ]
                : []),
            ],
          },
          {
            label: "Konto & Compliance",
            items: [
              ...(subscription
                ? [
                    {
                      key: "subscription" as const,
                      label: "Tarif & Abo",
                      icon: "subscription" as const,
                    },
                  ]
                : []),
              ...(enterpriseSSO
                ? [
                    {
                      key: "enterprise" as const,
                      label: "Enterprise & SSO",
                      icon: "enterprise" as const,
                    },
                  ]
                : []),
              {
                key: "privacy" as const,
                label: "Datenschutz & DSGVO",
                icon: "privacy" as const,
              },
              {
                key: "audit" as const,
                label: "Protokoll",
                icon: "audit" as const,
              },
            ],
          },
        ]
      : []),
  ]

  const allowedKeys = groups.flatMap((g) => g.items.map((i) => i.key))
  const rawTab =
    tabStr === "invoice-profile"
      ? "company"
      : tabStr === "whitelabel"
        ? "branding"
        : tabStr
  const activeKey: SettingsNavKey =
    allowedKeys.find((k) => k === rawTab) ?? "general"

  return (
    <SettingsWorkspace
      groups={groups}
      activeKey={activeKey}
      activeTitle={TITLES[activeKey]}
      tenantName={me.tenant}
      userEmail={me.email || me.user}
      isModal={isModal}
    >
      {activeKey === "general" && (
        <>
          <SettingsSection title="Allgemein">
            <SettingsCard>
              <SettingsRow label="Name">
                <span className="text-sm text-muted-foreground">{me.user}</span>
              </SettingsRow>
              <SettingsRow label="E-Mail">
                <span className="text-sm text-muted-foreground">
                  {me.email || "–"}
                </span>
              </SettingsRow>
              <SettingsRow label="Mandant &amp; Rolle">
                <span className="text-sm text-muted-foreground">
                  {me.tenant} ({staffRoles[me.role]})
                </span>
              </SettingsRow>
              <SettingsRow
                label="Externes Zeichen"
                description="Erscheint automatisch als „Unser Zeichen“ auf Rechnungen, Angeboten und Geschäftsbriefen."
              >
                <span className="flex items-center gap-2">
                  <code className="rounded bg-muted px-2 py-0.5 font-mono text-xs font-medium">
                    {me.externalRef}
                  </code>
                  <span className="text-xs text-muted-foreground">
                    Nr. {me.employeeNumber}
                  </span>
                </span>
              </SettingsRow>
              <SettingsRow label="Portal-Adresse">
                <code className="font-mono text-xs text-muted-foreground">
                  {me.tenantSlug}.manduo.app
                </code>
              </SettingsRow>
            </SettingsCard>
          </SettingsSection>

          <MCPConnections />

          {manage && (
            <SettingsSection
              title="Deine Daten"
              description="Portabler Gesamtexport deines Mandanten sowie revisionssicheres Audit-Protokoll (DSGVO Art. 15 &amp; 20)."
            >
              <SettingsCard>
                <SettingsRow
                  label="Mandantendaten herunterladen"
                  description="Kunden, Angebote, Aufträge, Projekte, Rechnungen und Audit-Log als portables ZIP-Archiv."
                >
                  <Button
                    variant="outline"
                    size="sm"
                    nativeButton={false}
                    render={<a href="/settings/tenant-export" download />}
                  >
                    Herunterladen
                  </Button>
                </SettingsRow>
                {me.role === "owner" && (
                  <>
                    <SettingsRow
                      label="Umzugsarchiv herunterladen"
                      description="Der ganze Mandant samt Testbereich, Belegen und Audit-Protokoll, zum Übertragen in einen neuen Mandanten."
                    >
                      <TenantTransferDownload />
                    </SettingsRow>
                    <SettingsRow
                      label="Aus Umzugsarchiv übernehmen"
                      description="Überträgt alles außer den Nutzern in diesen noch leeren Mandanten, etwa aus der Entwicklung. Anmeldung und Mitglieder bleiben."
                    >
                      <TenantTransferImport />
                    </SettingsRow>
                  </>
                )}
                <SettingsRow
                  label="GoBD-Prüferexport"
                  description="Vollständiger GDPdU/GoBD-Export inkl. index.xml, CSV-Tabellen und Beleg-Archiv."
                >
                  <Button
                    variant="outline"
                    size="sm"
                    nativeButton={false}
                    render={<a href="/settings/gobd-export" download />}
                  >
                    Herunterladen
                  </Button>
                </SettingsRow>
              </SettingsCard>
            </SettingsSection>
          )}

          {rate && (
            <RateSection
              scope="tenant"
              rate={rate}
              hint="Gilt, wenn weder für das Projekt noch für den Kunden ein Satz vereinbart ist."
              readOnly={!manage}
            />
          )}

          <SettingsSection title="Darstellung &amp; Sprache">
            <SettingsCard>
              <SettingsRow label="Sprache">
                <span className="text-sm text-muted-foreground">Deutsch</span>
              </SettingsRow>
              <SettingsRow label="Erscheinungsbild">
                <AppearanceSelect />
              </SettingsRow>
            </SettingsCard>
          </SettingsSection>
        </>
      )}

      {activeKey === "company" && manage && branding && (
        <CompanySection profile={profile ?? null} branding={branding} />
      )}

      {activeKey === "legal-texts" && manage && (
        <>
          <PortalLegalSection />
          <MailLegalSection />
          <CardLegalSection />
        </>
      )}

      {activeKey === "employees" && manage && (
        <StaffMembersSection members={members?.items ?? []} />
      )}

      {activeKey === "taxes" && manage && (
        <TaxSection profile={profile ?? null} />
      )}

      {activeKey === "accounting" && manage && (
        <AccountingSettingsSection
          paymentAccounts={paymentAccounts?.items ?? []}
          paymentMethods={paymentMethods?.items ?? []}
          costCenters={costCenters?.items ?? []}
          parties={accountingParties?.items ?? []}
          customers={allCustomers?.items ?? []}
        />
      )}

      {activeKey === "branding" && manage && branding && (
        <BrandingSection
          branding={branding}
          profile={profile ?? null}
          ourRef={me.externalRef}
        />
      )}

      {activeKey === "text-templates" && manage && (
        <TextTemplatesSection templates={textTemplates?.items ?? []} />
      )}

      {activeKey === "number-ranges" && manage && (
        <NumberRangesSection ranges={numberRanges?.items ?? []} />
      )}

      {activeKey === "booking-page" && writeBooking && (
        <BookingSettingsSection
          tenantSlug={me.tenantSlug}
          availability={bookingAvailability?.items ?? []}
          overrides={bookingOverrides?.items ?? []}
          writable={writeBooking}
        />
      )}
      {activeKey === "booking-page" && bookingFeed && (
        <BookingFeedCard status={bookingFeed} writable={writeBooking} />
      )}

      {activeKey === "signatures" && manage && signatureSettings && (
        <SignatureSettingsSection
          settings={signatureSettings}
          docusealConnected={Boolean(docuseal?.connected)}
        />
      )}

      {activeKey === "subscription" && manage && subscription && (
        <SubscriptionSection
          subscription={subscription}
          supportAccess={supportAccess ?? null}
        />
      )}

      {activeKey === "enterprise" && manage && enterpriseSSO && (
        <EnterpriseSection
          roles={customRoles?.items ?? []}
          sso={enterpriseSSO}
          mappings={ssoMappings?.items ?? []}
        />
      )}

      {activeKey === "audit" && manage && <AuditLogSection query={query} />}
      {activeKey === "apps" && manage && tenantApps && (
        <AppsSection apps={tenantApps.items} />
      )}
      {activeKey === "data-model" && manage && dataObjects && (
        <DataModelSection objects={dataObjects.items} />
      )}

      {activeKey === "privacy" && manage && (
        <GDPRSection requests={gdprRequests?.items ?? []} />
      )}

      {activeKey === "api" && manage && (
        <APIKeysSection keys={apiKeys?.items ?? []} audit={audit} />
      )}

      {activeKey === "webhooks" && manage && (
        <WebhooksSection webhooks={webhooks?.items ?? []} />
      )}
    </SettingsWorkspace>
  )
}
