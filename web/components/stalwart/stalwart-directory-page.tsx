import { StalwartDirectorySection } from "@/components/stalwart/stalwart-directory-section"
import {
  api,
  type CustomerPage,
  type Me,
  type StalwartDirectoryOverview,
  type StalwartPackage,
  type StalwartTenantDirectory,
} from "@/lib/api"
import { canManage, canWriteSales, optionalFeature } from "@/lib/roles"

export async function StalwartDirectoryPage({
  view,
}: {
  view: "mailboxes" | "domains"
}) {
  const [me, directory, customersRes, packages] = await Promise.all([
    api<Me>("/v1/me"),
    optionalFeature(api<StalwartDirectoryOverview>("/v1/stalwart/directory")),
    api<CustomerPage>("/v1/customers?limit=200"),
    optionalFeature(api<{ items: StalwartPackage[] }>("/v1/stalwart/packages")),
  ])

  const canEditDomains = view === "domains" && canManage(me)
  const tenantDirectory = canEditDomains && directory?.configured
    ? await optionalFeature(api<StalwartTenantDirectory>("/v1/stalwart/tenants"))
    : null

  const customers = customersRes.items
    .map((c) => ({
      id: c.id,
      name: c.displayName,
      number: c.number,
    }))
    .sort((a, b) => a.name.localeCompare(b.name, "de"))

  const safeOverview: StalwartDirectoryOverview = directory ?? {
    configured: false,
    baseUrl: "",
    webmailUrl: "",
    imapHost: "",
    smtpHost: "",
    lastError: "",
    lastSyncedAt: null,
    stats: {
      totalDomains: 0,
      assignedDomains: 0,
      unassignedDomains: 0,
      totalMailboxes: 0,
      assignedMailboxes: 0,
      unassignedMailboxes: 0,
      totalQuotaMb: 0,
      totalUsedMb: 0,
    },
    domains: [],
    mailboxes: [],
  }

  return (
    <StalwartDirectorySection
      view={view}
      overview={safeOverview}
      customers={customers}
      packages={packages?.items ?? []}
      canManage={canWriteSales(me)}
      canEditDomains={canEditDomains && safeOverview.configured}
      tenants={tenantDirectory?.status === "ready" ? tenantDirectory.items : undefined}
    />
  )
}
