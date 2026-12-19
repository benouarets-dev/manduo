import "server-only"

import { cookies, headers } from "next/headers"
import { notFound, redirect } from "next/navigation"
import { cache } from "react"

import type { components } from "./api-schema"
import { portalSlug } from "./hosts"
import { PreviewCaptured, previewCapture } from "./preview"
import { devEnabled, oidcEnabled, requestOrigin, required } from "./auth/env"
import { isOidcUnavailable } from "./auth/oidc"
import { getSession, sessionCookie, type Session } from "./auth/session"

export type Schemas = components["schemas"]
export type Me = Schemas["Me"]
export type SigningPreferences = Schemas["SigningPreferences"]
export type Stats = Schemas["Stats"]
export type Customer = Schemas["Customer"]
export type CustomerCreateInput = Schemas["CustomerCreateInput"]
export type CustomerInput = Schemas["CustomerInput"]
export type CustomerPage = Schemas["CustomerPage"]
export type CRMAddress = Schemas["CRMAddress"]
export type CRMChannel = Schemas["CRMChannel"]
export type CRMCustomField = Schemas["CRMCustomField"]
export type CRMProfile = Schemas["CRMProfile"]
export type CustomerCRMUpdateInput = Schemas["CustomerCRMUpdateInput"]
export type CustomerNote = Schemas["CustomerNote"]
export type CustomerPrice = Schemas["CustomerPrice"]
export type CustomerPriceInput = Schemas["CustomerPriceInput"]
export type CustomerCRMDetails = Schemas["CustomerCRMDetails"]
export type PortalRecordPage = Schemas["PortalRecordPage"]
export type CustomerFilePage = Schemas["CustomerFilePage"]
export type CustomerAnalytics = Schemas["CustomerAnalytics"]
export type StalwartConfig = Schemas["StalwartConfig"]
export type StalwartConfigInput = Schemas["StalwartConfigInput"]
export type StalwartTestResult = Schemas["StalwartTestResult"]
export type StalwartPackage = Schemas["StalwartPackage"]
export type StalwartPackageInput = Schemas["StalwartPackageInput"]
export type CustomerStalwartSubscription =
  Schemas["CustomerStalwartSubscription"]
export type CustomerStalwartSubscriptionInput =
  Schemas["CustomerStalwartSubscriptionInput"]
export type StalwartDomain = Schemas["StalwartDomain"]
export type StalwartDomainInput = Schemas["StalwartDomainInput"]
export type StalwartTenantDirectory = Schemas["StalwartTenantDirectory"]
export type StalwartTenantInput = Schemas["StalwartTenantInput"]
export type StalwartDirectoryOverview = Schemas["StalwartDirectoryOverview"]
export type StalwartMailbox = Schemas["StalwartMailbox"]
export type StalwartMailboxPackageInput = Schemas["StalwartMailboxPackageInput"]
export type StalwartMailboxInput = Schemas["StalwartMailboxInput"]
export type CustomerStalwartOverview = Schemas["CustomerStalwartOverview"]
export type Contact = Schemas["Contact"]
export type ContactInput = Schemas["ContactInput"]
export type ContactRole = Schemas["ContactRole"]
export type Invitation = Schemas["Invitation"]
export type Accepted = Schemas["Accepted"]
export type Portal = Schemas["Portal"]
export type PortalMe = Schemas["PortalMe"]
export type PortalPaymentMethod = Schemas["PortalPaymentMethod"]
export type PortalLegalText = Schemas["PortalLegalText"]
export type PortalLegalTexts = Schemas["PortalLegalTexts"]
export type CardLegal = Schemas["CardLegal"]
export type PortalCardMethods = Schemas["PortalCardMethods"]
export type CardSetupInput = Schemas["CardSetupInput"]
export type CardSetupResult = Schemas["CardSetupResult"]
export type Request = Schemas["Request"]
export type RequestInput = Schemas["RequestInput"]
export type RequestPage = Schemas["RequestPage"]
export type ArticleCategory = Schemas["ArticleCategory"]
export type ArticleCategoryInput = Schemas["ArticleCategoryInput"]
export type ArticleUnitVariant = Schemas["ArticleUnitVariant"]
export type Article = Schemas["Article"]
export type ArticleInput = Schemas["ArticleInput"]
export type ArticlePage = Schemas["ArticlePage"]
export type Warehouse = Schemas["Warehouse"]
export type WarehouseInput = Schemas["WarehouseInput"]
export type StockItem = Schemas["StockItem"]
export type InventoryMovement = Schemas["InventoryMovement"]
export type MovementInput = Schemas["MovementInput"]
export type SignedAgreement = Schemas["SignedAgreement"]
export type QuoteItem = Schemas["QuoteItem"]
export type Quote = Schemas["Quote"]
export type QuoteInput = Schemas["QuoteInput"]
export type QuotePage = Schemas["QuotePage"]
export type Offer = Schemas["Offer"]
export type Order = Schemas["Order"]
export type OrderPage = Schemas["OrderPage"]
export type Approval = Schemas["Approval"]
export type ApprovalRule = Schemas["ApprovalRule"]
export type Totals = Schemas["Totals"]
export type BillingProfile = Schemas["BillingProfile"]
export type SmallBusinessStatus = Schemas["SmallBusinessStatus"]
export type TaxSettings = Schemas["TaxSettings"]
export type ExpenseItem = Schemas["ExpenseItem"]
export type Expense = Schemas["Expense"]
export type ExpenseInput = Schemas["ExpenseInput"]
export type ReceiptScanResult = Schemas["ReceiptScanResult"]
export type PaymentAccount = Schemas["PaymentAccount"]
export type PaymentAccountInput = Schemas["PaymentAccountInput"]
export type PaymentMethod = Schemas["PaymentMethod"]
export type PaymentMethodInput = Schemas["PaymentMethodInput"]
export type CostCenter = Schemas["CostCenter"]
export type CostCenterInput = Schemas["CostCenterInput"]
export type AccountingParty = Schemas["AccountingParty"]
export type AccountingPartyInput = Schemas["AccountingPartyInput"]
export type BankTransaction = Schemas["BankTransaction"]
export type BankTransactionInput = Schemas["BankTransactionInput"]
export type BankTransactionMatchInput = Schemas["BankTransactionMatchInput"]
export type FinanceDashboardMonth = Schemas["FinanceDashboardMonth"]
export type DashboardOpenInvoice = Schemas["DashboardOpenInvoice"]
export type DashboardTopCustomer = Schemas["DashboardTopCustomer"]
export type DashboardTopCategory = Schemas["DashboardTopCategory"]
export type DashboardProductMetric = Schemas["DashboardProductMetric"]
export type DashboardActivity = Schemas["DashboardActivity"]
export type FinanceDashboard = Schemas["FinanceDashboard"]
export type ReportingMetric = Schemas["ReportingMetric"]
export type ReportingRange = Schemas["ReportingRange"]
export type ReportingResult = Schemas["ReportingResult"]
export type ReportingPanel = Schemas["ReportingPanel"]
export type ReportingVisualization = Schemas["ReportingVisualization"]
export type ReportingDashboard = Schemas["ReportingDashboard"]
export type ReportingDashboardInput = Schemas["ReportingDashboardInput"]
export type RecurringInvoice = Schemas["RecurringInvoice"]
export type RecurringInvoiceInput = Schemas["RecurringInvoiceInput"]
export type Invoice = Schemas["Invoice"]
export type InvoiceReminder = Schemas["InvoiceReminder"]
export type InvoicePayment = Schemas["InvoicePayment"]
export type ExpenseDunning = Schemas["ExpenseDunning"]
export type DunningCandidate = Schemas["DunningCandidate"]
export type InvoicePage = Schemas["InvoicePage"]
export type InstallmentForBilling = Schemas["InstallmentForBilling"]
export type InstallmentPage = Schemas["InstallmentPage"]
export type SyncRunPage = Schemas["SyncRunPage"]
export type Integration = Schemas["Integration"]
export type Project = Schemas["Project"]
export type ProjectPage = Schemas["ProjectPage"]
export type Task = Schemas["Task"]
export type TaskPage = Schemas["TaskPage"]
export type Board = Schemas["Board"]
export type Member = Schemas["Member"]
export type MemberRefInput = Schemas["MemberRefInput"]
export type Members = Schemas["Members"]
export type Rate = Schemas["Rate"]
export type GDPRRequest = Schemas["GDPRRequest"]
export type RetentionAssessment = Schemas["RetentionAssessment"]
export type RetentionReason = Schemas["RetentionReason"]
export type PublicStatus = Schemas["PublicStatus"]
export type SaaSPlan = Schemas["SaaSPlan"]
export type SaaSSubscription = Schemas["SaaSSubscription"]
export type SaaSInvoice = Schemas["SaaSInvoice"]
export type SupportAccessOverview = Schemas["SupportAccessOverview"]
export type SupportGrant = Schemas["SupportGrant"]
export type SupportAccessLog = Schemas["SupportAccessLog"]
export type OperatorTenantSummary = Schemas["OperatorTenantSummary"]
export type OperatorDiagnostic = Schemas["OperatorDiagnostic"]
export type SignupResult = Schemas["SignupResult"]
export type CustomRole = Schemas["CustomRole"]
export type EnterpriseSSOConfig = Schemas["EnterpriseSSOConfig"]
export type SCIMTokenResult = Schemas["SCIMTokenResult"]
export type SSOGroupMapping = Schemas["SSOGroupMapping"]
export type BookingEventType = Schemas["BookingEventType"]
export type BookingAvailabilityWindow = Schemas["BookingAvailabilityWindow"]
export type BookingDateOverride = Schemas["BookingDateOverride"]
export type Booking = Schemas["Booking"]
export type PublicBookingProfile = Schemas["PublicBookingProfile"]
export type BookingSlot = Schemas["BookingSlot"]
export type PublicBookingReceipt = Schemas["PublicBookingReceipt"]
export type PublicManagedBooking = Schemas["PublicManagedBooking"]
export type BookingFeedStatus = Schemas["BookingFeedStatus"]
export type BookingFeedToken = Schemas["BookingFeedToken"]
export type OutlookOverview = Schemas["OutlookOverview"]
export type OutlookApp = Schemas["OutlookApp"]
export type OutlookCalendar = Schemas["OutlookCalendar"]
export type OutlookTestResult = Schemas["OutlookTestResult"]
export type OutlookMailbox = Schemas["OutlookMailbox"]
export type OutlookConnectOutcome = Schemas["OutlookConnectOutcome"]
export type OutlookSyncResult = Schemas["OutlookSyncResult"]
export type Delivery = Schemas["Delivery"]
export type MailMessage = Schemas["MailMessage"]
export type MailMessagePage = Schemas["MailMessagePage"]
export type OutlookMailOverview = Schemas["OutlookMailOverview"]
export type OutlookMailAccount = Schemas["OutlookMailAccount"]
export type OutlookMailSender = Schemas["OutlookMailSender"]
export type OutlookMailPurpose = Schemas["OutlookMailPurpose"]
export type WebFormField = Schemas["WebFormField"]
export type WebForm = Schemas["WebForm"]
export type WebFormSubmission = Schemas["WebFormSubmission"]
export type CMSCollection = Schemas["CMSCollection"]
export type CMSEntry = Schemas["CMSEntry"]
export type CMSEntryRevision = Schemas["CMSEntryRevision"]
export type CMSMenu = Schemas["CMSMenu"]
export type AnalyticsBannerConfig = Schemas["AnalyticsBannerConfig"]
export type AnalyticsSite = Schemas["AnalyticsSite"]
export type AuditPage = Schemas["AuditPage"]
export type MailRules = Schemas["MailRules"]
export type WebsiteMonitor = Schemas["WebsiteMonitor"]
export type WebsiteMonitorInput = Schemas["WebsiteMonitorInput"]
export type AnalyticsSummary = Schemas["AnalyticsSummary"]
export type AnalyticsConsentRecord = Schemas["AnalyticsConsentRecord"]
export type AnalyticsReplayEvent = Schemas["AnalyticsReplayEvent"]
export type AnalyticsReplaySummary = Schemas["AnalyticsReplaySummary"]
export type AnalyticsReplayDetail = Schemas["AnalyticsReplayDetail"]
export type AnalyticsFunnel = Schemas["AnalyticsFunnel"]
export type AnalyticsFunnelStepResult = Schemas["AnalyticsFunnelStepResult"]
export type Billing = Schemas["Billing"]
export type ContractDraft = Schemas["ContractDraft"]
export type Document = Schemas["Document"]
export type ContractTerms = Schemas["ContractTerms"]
export type ContractTermsInput = Schemas["ContractTermsInput"]
export type DocumentFolder = Schemas["DocumentFolder"]
export type DocumentFileLink = Schemas["DocumentFileLink"]
export type DocumentInput = Schemas["DocumentInput"]
export type DocumentAccess = Schemas["DocumentAccess"]
export type DocumentPage = Schemas["DocumentPage"]
export type VersionPage = Schemas["VersionPage"]
export type Ticket = Schemas["Ticket"]
export type TicketPage = Schemas["TicketPage"]
export type TicketUpdate = Schemas["TicketUpdate"]
export type MessagePage = Schemas["MessagePage"]
export type BrandKit = Schemas["BrandKit"]
export type BrandItem = Schemas["BrandItem"]
export type TaskInput = Schemas["TaskInput"]
export type TimeEntry = Schemas["TimeEntry"]
export type TimePage = Schemas["TimePage"]
export type TimeInput = Schemas["TimeInput"]
export type Timer = Schemas["Timer"]
export type TimerSnapshot = Timer & { serverNow: number }
export type CustomerTimePage = Schemas["CustomerTimePage"]
export type Impact = Schemas["Impact"]
export type ExternalQuote = Schemas["ExternalQuote"]
export type ExternalOffer = Schemas["ExternalOffer"]
export type ExternalQuotePage = Schemas["ExternalQuotePage"]
export type ContactPage = Schemas["ContactPage"]
export type Branding = Schemas["Branding"]
export type TextTemplate = Schemas["TextTemplate"]
export type BusinessLetter = Schemas["BusinessLetter"]
export type BusinessLetterPage = Schemas["BusinessLetterPage"]
export type CreateLettersResult = Schemas["CreateLettersResult"]
export type SignatureField = Schemas["SignatureField"]
export type NumberRange = Schemas["NumberRange"]
export type SignatureSettings = Schemas["SignatureSettings"]
export type DocuSealConfig = Schemas["DocuSealConfig"]
export type DocuSealTestResult = Schemas["DocuSealTestResult"]
export type DocuSealSigner = Schemas["DocuSealSigner"]
export type DocuSealSubmission = Schemas["DocuSealSubmission"]
export type DocuSealMigrationResult = Schemas["DocuSealMigrationResult"]
export type PrintSettings = Schemas["PrintSettings"]
export type PrintMonthReport = Schemas["PrintMonthReport"]
export type PrintCustomerMonth = Schemas["PrintCustomerMonth"]
export type PrintSettingsInput = Schemas["PrintSettingsInput"]
export type PrintEnvelope = Schemas["PrintEnvelope"]
export type PostageRate = Schemas["PostageRate"]
export type PrintQuote = Schemas["PrintQuote"]
export type PrintQuoteInput = Schemas["PrintQuoteInput"]
export type PrintCreditPack = Schemas["PrintCreditPack"]
export type PrintCreditPackInput = Schemas["PrintCreditPackInput"]
export type PrintCreditOffer = Schemas["PrintCreditOffer"]
export type PrintCreditOrder = Schemas["PrintCreditOrder"]
export type PrintCreditAccount = Schemas["PrintCreditAccount"]
export type PrintJob = Schemas["PrintJob"]
export type PrintGateway = Schemas["PrintGateway"]
export type PrintGatewayDashboardKey = Schemas["PrintGatewayDashboardKey"]
export type PrintGatewayDashboardKeyCreated =
  Schemas["PrintGatewayDashboardKeyCreated"]
export type PrintJobAttempt = Schemas["PrintJobAttempt"]
export type PrintGatewayPairing = Schemas["PrintGatewayPairing"]

export class ApiError extends Error {
  constructor(readonly problem: Schemas["Problem"]) {
    super(problem.code)
  }
}

export const devSubjectCookie = "manduo_dev_subject"
export const customerCookie = "manduo_customer"
/** Verwaltung im Testbereich: eigener Schatten-Mandant, getrennt von den echten Daten. */
export const sandboxCookie = "manduo_sandbox"

async function sandboxHeader(): Promise<Record<string, string>> {
  const jar = await cookies()
  return jar.get(sandboxCookie)?.value === "1"
    ? { "X-Manduo-Sandbox": "1" }
    : {}
}

/** Öffentliche Angaben zum Portal des aktuellen Hosts. */
export const getPortal = cache(async (slug: string) => {
  const response = await request(
    `/v1/portals/${encodeURIComponent(slug)}`,
    {},
    true
  )
  return read<Portal>(response)
})

export async function staffPortal() {
  const slug = process.env.MANDUO_TENANT_SLUG
  if (!slug) return undefined
  const portal = await getPortal(slug)
  if (portal.id !== required("MANDUO_TENANT")) {
    throw new Error("MANDUO_TENANT_SLUG does not refer to MANDUO_TENANT")
  }
  return portal
}

export const webSession = cache(async () => {
  if (!oidcEnabled()) return null
  const host = (await headers()).get("host")
  const origin = requestOrigin(host)
  if (!origin) return null
  const key = (await cookies()).get(sessionCookie())?.value
  const session = await getSession(origin, key).catch((error: unknown) => {
    if (isOidcUnavailable(error)) redirect("/auth/problem?reason=unavailable")
    throw error
  })
  if (!session) return null
  const slug = portalSlug(host)
  if (slug === null && !process.env.MANDUO_TENANT_SLUG) return session
  const portal = slug ? await getPortal(slug) : await staffPortal()
  return session.organization === portal?.organizationId ? session : null
})

function unauthenticated() {
  return new ApiError({
    type: "about:blank",
    title: "Unauthorized",
    status: 401,
    code: "unauthenticated",
  })
}

async function identity(path = ""): Promise<Record<string, string>> {
  const slug = portalSlug((await headers()).get("host"))
  if (oidcEnabled()) {
    const session = await webSession()
    if (!session) {
      if (slug === null) redirect("/auth/login")
      throw unauthenticated()
    }
    const tenant = slug ? (await getPortal(slug)).id : staffTenant(session)
    const forMailbox =
      path === "/v1/portal/stalwart" ||
      path.startsWith("/v1/portal/mailboxes/") ||
      path === "/v1/portal/mail-storage"
    return {
      ...(slug &&
        forMailbox &&
        session.idToken && { "X-Manduo-Portal-Id-Token": session.idToken }),
      Authorization: `Bearer ${session.accessToken}`,
      ...(tenant && { "X-Manduo-Tenant": tenant }),
      ...(slug &&
        session.customer && { "X-Manduo-Customer": session.customer }),
      ...(!slug && (await sandboxHeader())),
    }
  }
  if (process.env.NODE_ENV === "development" && devEnabled()) {
    if (!slug) {
      return {
        "X-Dev-Subject": process.env.MANDUO_DEV_SUBJECT ?? "",
        "X-Manduo-Tenant": process.env.MANDUO_DEV_TENANT ?? "",
        ...(await sandboxHeader()),
      }
    }
    const [portal, jar] = await Promise.all([getPortal(slug), cookies()])
    return {
      "X-Dev-Subject": jar.get(devSubjectCookie)?.value ?? "",
      "X-Manduo-Tenant": portal.id,
      "X-Manduo-Customer": jar.get(customerCookie)?.value ?? "",
    }
  }
  throw unauthenticated()
}

function staffTenant(session: Session) {
  return session.organization && !process.env.MANDUO_TENANT_SLUG
    ? undefined
    : required("MANDUO_TENANT")
}

/** Prüft den Verwaltungszugang, bevor die Anmeldung eine Websitzung anlegt. */
export async function verifyStaffSession(session: Session) {
  const tenant = staffTenant(session)
  const response = await request("/v1/me", {
    headers: {
      Authorization: `Bearer ${session.accessToken}`,
      ...(tenant && { "X-Manduo-Tenant": tenant }),
    },
  })
  await read<Me>(response)
}

type Init = {
  signal?: AbortSignal
  method?: string
  body?: unknown
  headers?: Record<string, string>
}

function endpoint(path: string, publicRoute = false) {
  const setting =
    publicRoute && process.env.MANDUO_PUBLIC_API_URL
      ? "MANDUO_PUBLIC_API_URL"
      : "MANDUO_API_URL"
  const base = new URL(required(setting))
  if (
    oidcEnabled() &&
    base.protocol !== "https:" &&
    (process.env.MANDUO_ENV !== "development" ||
      base.protocol !== "http:" ||
      !["localhost", "127.0.0.1", "[::1]"].includes(base.hostname))
  ) {
    throw new Error(`${setting} requires HTTPS or local development`)
  }
  return new URL(path, base)
}

function request(path: string, init: Init, publicRoute = false) {
  return fetch(endpoint(path, publicRoute), {
    redirect: "error",
    method: init.method,
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
    headers: { "Content-Type": "application/json", ...init.headers },
    cache: "no-store",
    signal: init.signal ?? AbortSignal.timeout(10_000),
  })
}

async function read<T>(response: Response): Promise<T> {
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    throw new ApiError({
      type: "about:blank",
      title: response.statusText,
      code: typeof body?.code === "string" ? body.code : "upstream_error",
      status: response.status,
      ...(body?.errors && { errors: body.errors }),
    })
  }
  if (response.status === 204) return undefined as T
  return response.json()
}

export async function api<T>(path: string, init: Init = {}): Promise<T> {
  const headers: Record<string, string> = {
    ...init.headers,
    ...(await identity(path)),
  }
  const capture = previewCapture()
  if (capture && init.method && init.method !== "GET") {
    // Vorschau: dieselbe Anfrage, aber die API rendert das PDF und speichert nichts.
    headers["X-Manduo-Preview"] = "pdf"
    delete headers["Idempotency-Key"]
    const response = await request(path, {
      ...init,
      headers,
      signal: AbortSignal.timeout(30_000),
    })
    if (
      response.ok &&
      response.headers.get("Content-Type")?.startsWith("application/pdf")
    ) {
      capture.pdf = Buffer.from(await response.arrayBuffer()).toString("base64")
      throw new PreviewCaptured()
    }
    return read<T>(response)
  }
  return read<T>(await request(path, { ...init, headers }))
}

/** Öffentlicher API-Aufruf ohne Mandanten- oder Sitzungskontext (z. B. /v1/status, /v1/plans). */
export async function publicApi<T>(path: string, init: Init = {}): Promise<T> {
  return read<T>(await request(path, init, true))
}

/** Authentifizierter API-Aufruf ohne Mandantenkontext (z. B. Self-Service-Registrierung /v1/signup). */
export async function authApi<T>(path: string, init: Init = {}): Promise<T> {
  const authHeaders: Record<string, string> = {}
  if (oidcEnabled()) {
    const session = await webSession()
    if (session) authHeaders.Authorization = `Bearer ${session.accessToken}`
  } else if (devEnabled()) {
    authHeaders["X-Dev-Subject"] =
      process.env.MANDUO_DEV_SUBJECT ?? "admin@manduo.local"
  }
  return read<T>(
    await request(path, {
      ...init,
      headers: { ...init.headers, ...authHeaders },
    })
  )
}

export async function apiMultipart<T = unknown>(
  path: string,
  body: FormData,
  headers: Record<string, string> = {},
  method: "POST" | "PUT" = "POST"
): Promise<T> {
  const response = await fetch(endpoint(path), {
    method,
    redirect: "error",
    body,
    headers: { ...headers, ...(await identity()) },
    cache: "no-store",
    signal: AbortSignal.timeout(60_000),
  })
  return read<T>(response)
}

/** Öffnet einen authentifizierten SSE-Stream gegen die Go-API. */
export async function apiStream(path: string, signal?: AbortSignal) {
  const headers = { Accept: "text/event-stream", ...(await identity()) }
  return fetch(endpoint(path), {
    redirect: "error",
    headers,
    cache: "no-store",
    signal,
  })
}

/** Nimmt eine Einladung mit einer frei gewählten Entwicklungsidentität an. */
export async function acceptInvitation(token: string, subject: string) {
  if (!devEnabled()) throw unauthenticated()
  const headers = { ...(await identity()), "X-Dev-Subject": subject }
  const body = { token }
  return read<Accepted>(
    await request("/v1/invitations/accept", { method: "POST", body, headers })
  )
}

async function portalBearer(accessToken: string) {
  const slug = portalSlug((await headers()).get("host"))
  if (!slug) notFound()
  return {
    Authorization: `Bearer ${accessToken}`,
    "X-Manduo-Tenant": (await getPortal(slug)).id,
  }
}

/** Mit dem ID-Token prüft die API, dass die bestätigte E-Mail zur Einladung passt. */
export async function acceptOidcInvitation(
  token: string,
  accessToken: string,
  idToken?: string
) {
  return read<Accepted>(
    await request("/v1/invitations/accept", {
      method: "POST",
      body: { token },
      headers: {
        ...(await portalBearer(accessToken)),
        ...(idToken && { "X-Manduo-Portal-Id-Token": idToken }),
      },
    })
  )
}

export async function portalAccess(accessToken: string) {
  return read<{ id: string; name: string }[]>(
    await request("/v1/portal/access", {
      headers: await portalBearer(accessToken),
    })
  )
}

/** Sendet eine Datei als Rumpf, Angaben als JSON in der Adresse. */
export async function upload<T>(
  path: string,
  data: unknown,
  file: File | null
): Promise<T> {
  const query = new URLSearchParams({ data: JSON.stringify(data) })
  const response = await fetch(
    endpoint(`${path}?${query}`),

    {
      method: "POST",
      redirect: "error",
      body: file ? await file.arrayBuffer() : undefined,
      headers: {
        ...(file && {
          "X-Manduo-Filename": `=?utf-8?B?${Buffer.from(file.name, "utf8").toString("base64")}?=`,
          "Content-Type": "application/octet-stream",
        }),
        ...(await identity()),
      },
      cache: "no-store",
      signal: AbortSignal.timeout(60_000),
    }
  )
  return read<T>(response)
}

/** Reicht eine Datei der API an den Browser durch. */
export async function download(path: string): Promise<Response> {
  const response = await request(path, { headers: await identity() })
  if (!response.ok) return new Response("Nicht gefunden", { status: 404 })
  return fileResponse(response)
}

/** Lädt eine Datei der API in den Speicher, etwa um mehrere zu einem ZIP zu bündeln. */
export async function fetchFile(
  path: string
): Promise<{ bytes: Uint8Array; filename: string | null } | null> {
  const response = await request(path, {
    headers: await identity(path),
    signal: AbortSignal.timeout(30_000),
  })
  if (!response.ok) return null
  const disposition = response.headers.get("Content-Disposition") ?? ""
  const match =
    /filename\*=UTF-8''([^;]+)/i.exec(disposition) ??
    /filename="?([^";]+)"?/i.exec(disposition)
  return {
    bytes: new Uint8Array(await response.arrayBuffer()),
    filename: match ? decodeURIComponent(match[1]) : null,
  }
}

export async function downloadMailboxExport(
  id: string,
  signal: AbortSignal
): Promise<Response> {
  const path = `/v1/portal/mailboxes/${encodeURIComponent(id)}/export`
  const headers = await identity(path).catch((error: unknown) => {
    if (error instanceof ApiError && error.problem.status < 500) return null
    throw error
  })
  const response = headers
    ? await request(path, {
        headers,
        signal: AbortSignal.any([
          signal,
          AbortSignal.timeout(2 * 60 * 60 * 1000),
        ]),
      }).catch(() => null)
    : undefined
  if (response?.ok) return fileResponse(response)
  if (response === null || (response && response.status >= 500)) {
    return new Response(
      "Stalwart konnte das Postfach nicht exportieren. Bitte wende dich an den Support.",
      { status: 502, headers: { "Cache-Control": "private, no-store" } }
    )
  }
  return new Response(
    "Dieser Postfachexport ist nicht verfügbar oder die Frist ist abgelaufen.",
    { status: 404, headers: { "Cache-Control": "private, no-store" } }
  )
}

/** Reicht eine Datei anhand des versiegelten Links ohne Sitzung weiter. */
export async function redeemDocument(token: string): Promise<Response> {
  const response = await request("/v1/downloads/redeem", {
    method: "POST",
    body: { token },
  })
  if (!response.ok) {
    return new Response(null, { status: response.status >= 500 ? 502 : 404 })
  }
  return fileResponse(response)
}

const transferPath = "/v1/tenant/transfer"
const transferTimeout = 60 * 60 * 1000

/** Umzugsarchiv des Mandanten; bei vielen Belegen dauert das Erstellen eine Weile. */
export async function downloadTenantTransfer(): Promise<Response> {
  const response = await request(transferPath, {
    headers: await identity(),
    signal: AbortSignal.timeout(transferTimeout),
  })
  if (response.ok) return fileResponse(response)
  return Response.json(await response.json().catch(() => null), {
    status: response.status,
    headers: { "Cache-Control": "private, no-store" },
  })
}

/** Reicht ein hochgeladenes Umzugsarchiv ungepuffert an die API weiter. */
export async function importTenantTransfer(
  body: ReadableStream<Uint8Array>
): Promise<Schemas["TenantTransferResult"]> {
  const response = await fetch(endpoint(transferPath), {
    method: "POST",
    body,
    duplex: "half",
    redirect: "error",
    cache: "no-store",
    headers: { ...(await identity()), "Content-Type": "application/gzip" },
    signal: AbortSignal.timeout(transferTimeout),
  } as RequestInit & { duplex: "half" })
  return read(response)
}

function fileResponse(response: Response) {
  const headers = new Headers({ "Cache-Control": "private, no-store" })
  for (const name of [
    "Content-Type",
    "Content-Length",
    "Content-Disposition",
    "X-Content-Type-Options",
    "Content-Security-Policy",
  ]) {
    const value = response.headers.get(name)
    if (value) headers.set(name, value)
  }
  return new Response(response.body, { headers })
}

/** Nicht gefundene und ungültige Adressen führen zur 404-Seite. */
export async function load<T>(promise: Promise<T>): Promise<T> {
  try {
    return await promise
  } catch (error) {
    if (error instanceof ApiError && error.problem.status === 404) notFound()
    throw error
  }
}
