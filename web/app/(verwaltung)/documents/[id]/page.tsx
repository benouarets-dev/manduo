import { FileSignatureIcon, FilesIcon } from "lucide-react"
import type { Metadata } from "next"

import { uploadVersion } from "@/components/collab/actions"
import { ContractStudioDialog } from "@/components/collab/contract-dialog"
import {
  ContractTermsBadge,
  ContractTermsDialog,
} from "@/components/collab/contract-terms"
import { ContractFromTemplateDialog } from "@/components/collab/contract-from-template-dialog"
import { DocuSealCreateDialog } from "@/components/collab/docuseal-dialog"
import { DocuSealSubmissionsSection } from "@/components/collab/docuseal-submissions"
import { DocumentAccessDialog } from "@/components/collab/document-access"
import {
  SignatureBuilder,
  SignatureEditorProvider,
} from "@/components/collab/signature-builder"
import { SigningToolbar } from "@/components/collab/signing-toolbar"
import { CreateDialog } from "@/components/create-dialog"
import { FileField } from "@/components/file-field"
import { HeaderBreadcrumbDetail } from "@/components/header-breadcrumb"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import {
  api,
  load,
  type BillingProfile,
  type ContractTerms,
  type Branding,
  type CustomerPage,
  type DocuSealConfig,
  type DocuSealSubmission,
  type Document,
  type DocumentAccess,
  type DocumentFolder,
  type Me,
  type SignatureSettings,
  type SigningPreferences,
  type VersionPage,
} from "@/lib/api"
import { canTrack, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Dokument" }

export default async function Page({ params }: PageProps<"/documents/[id]">) {
  const { id } = await params
  const path = `/v1/documents/${encodeURIComponent(id)}`
  const [
    document,
    versions,
    me,
    submissions,
    docuseal,
    sigSettings,
    customersRes,
    foldersRes,
    branding,
    profile,
  ] = await load(
    Promise.all([
      api<Document>(path),
      // Nur für die Auswahl beim Signieren; der Verlauf steht im Zeilenmenü der Liste.
      api<VersionPage>(`${path}/versions?limit=50`),
      api<Me>("/v1/me"),
      optionalFeature(
        api<{ items: DocuSealSubmission[] }>(
          `/v1/docuseal/submissions?documentId=${encodeURIComponent(id)}`
        )
      ),
      optionalFeature(api<DocuSealConfig>("/v1/integrations/docuseal")),
      optionalFeature(api<SignatureSettings>("/v1/signature-settings")),
      optionalFeature(api<CustomerPage>("/v1/customers?limit=200")),
      optionalFeature(api<{ items: DocumentFolder[] }>("/v1/document-folders")),
      optionalFeature(api<Branding>("/v1/branding")),
      optionalFeature(api<BillingProfile>("/v1/billing/profile")),
    ])
  )
  const [access, terms] = canTrack(me)
    ? await Promise.all([
        api<DocumentAccess>(`${path}/access`),
        optionalFeature(api<ContractTerms | null>(`${path}/terms`)),
      ])
    : [null, null]
  const canUploadVersion = canTrack(me) && !document.archivedAt
  const canEditContract =
    canTrack(me) && !document.archivedAt && Boolean(document.sourceData)
  const canStartSignature =
    canTrack(me) &&
    !document.archivedAt &&
    Boolean(document.customerId) &&
    document.mime === "application/pdf"

  const contractCustomers = (customersRes?.items ?? [])
    .map((c) => ({
      id: c.id,
      name: c.displayName,
      primaryContact: c.primaryContact,
      number: c.number,
      street: c.street,
      postalCode: c.postalCode,
      city: c.city,
    }))
    .sort((a, b) => a.name.localeCompare(b.name, "de"))

  const builder =
    Boolean(document.signable) && document.mime === "application/pdf"
  const readOnly = !canTrack(me) || Boolean(document.archivedAt)
  // Dokumente zum Signieren bekommen die Kopfzeile wie bei DocuSeal.
  const preferences =
    builder && !readOnly
      ? await api<SigningPreferences>(`${path}/signing-preferences`)
      : null

  const content = (
    <>
      <HeaderBreadcrumbDetail href={`/documents/${id}`} label={document.name} />
      <PageHeader
        className="relative border-b-0 pb-8 after:absolute after:-inset-x-[100vw] after:bottom-0 after:h-px after:bg-border"
        icon={FilesIcon}
        title={document.name}
        titleBadge={
          <>
            {document.signable && (
              <Badge variant="secondary" className="gap-1">
                <FileSignatureIcon className="size-3" />
                Zum Signieren
              </Badge>
            )}
            <ContractTermsBadge
              terms={terms ?? null}
              today={new Date().toISOString().slice(0, 10)}
            />
          </>
        }
        description={[document.customer, document.project, document.folder]
          .filter(Boolean)
          .join(" · ")}
      >
        <div className="flex flex-wrap items-center gap-2">
          {canEditContract && document.sourceData?.isTemplate && (
            <ContractFromTemplateDialog
              templateId={document.id}
              title={document.sourceData.title}
              variables={(document.sourceData.variables ?? []).map((v) => ({
                ...v,
                fillBy: v.fillBy === "signer" ? "signer" : "sender",
              }))}
              customers={contractCustomers.map((c) => ({
                id: c.id,
                name: c.name,
              }))}
            />
          )}
          {canTrack(me) && !document.archivedAt && (
            <ContractTermsDialog
              documentId={document.id}
              terms={terms ?? null}
            />
          )}
          {canEditContract && (
            <ContractStudioDialog
              key={`edit-contract-${document.id}-${document.version}`}
              customers={contractCustomers}
              folders={foldersRes?.items ?? []}
              branding={branding ?? null}
              profile={profile ?? null}
              document={document}
            />
          )}
          {preferences && (
            <SigningToolbar
              document={document}
              me={{ name: me.user, email: me.email }}
              preferences={preferences}
              docusealConnected={Boolean(docuseal?.connected)}
              preferredProvider={sigSettings?.preferredProvider ?? "manduo"}
              defaultLevel={
                sigSettings?.defaultLevel ?? docuseal?.signatureLevel ?? "ses"
              }
              defaultMessage={sigSettings?.defaultMessage ?? ""}
            />
          )}
          {canUploadVersion && !preferences && (
            <CreateDialog
              outline={canEditContract}
              trigger="Neue Version hochladen"
              title={`Neue Version für „${document.name}“`}
              description="Die neue Datei wird als nächste Version gespeichert. Alle früheren Versionen bleiben abrufbar."
              action={uploadVersion.bind(null, id)}
              submit="Version hochladen"
            >
              <FileField required />
            </CreateDialog>
          )}
          {canStartSignature && !preferences && (
            <DocuSealCreateDialog
              documentId={id}
              documentName={document.name}
              versions={versions.items}
              docusealConnected={Boolean(docuseal?.connected)}
              preferredProvider={sigSettings?.preferredProvider ?? "manduo"}
              defaultLevel={
                sigSettings?.defaultLevel ?? docuseal?.signatureLevel ?? "ses"
              }
              defaultMessage={sigSettings?.defaultMessage ?? ""}
              customerRole={document.sourceData?.customerRoleLabel}
              providerRole={document.sourceData?.providerRoleLabel}
              fieldRoles={
                document.sourceData
                  ? []
                  : [
                      ...new Set(
                        (document.signatureFields ?? []).map((f) => f.role)
                      ),
                    ]
              }
            />
          )}
          {access && Boolean(document.customerId) && !document.signable && (
            <DocumentAccessDialog id={id} access={access} />
          )}
        </div>
      </PageHeader>
      {document.sourceData?.isTemplate && (
        <div className="mt-4 flex items-center gap-2 rounded-lg border bg-muted/30 px-4 py-2.5 text-xs text-muted-foreground">
          <Badge variant="secondary">Mustervertrag</Badge>
          <span>
            Vorlage ohne Kunden. Über „Vertrag aus Muster erstellen“ legst du
            einen Vertrag für einen Kunden an, füllst Werte wie den Preis aus
            und sendest ihn direkt zum Signieren.
          </span>
        </div>
      )}
      {builder && <SignatureBuilder readOnly={readOnly} />}
      <DocuSealSubmissionsSection
        documentId={id}
        submissions={submissions?.items ?? []}
        fields={document.signatureFields ?? []}
      />
    </>
  )

  return builder ? (
    <SignatureEditorProvider
      key={document.version}
      documentId={id}
      initialFields={document.signatureFields ?? []}
    >
      {content}
    </SignatureEditorProvider>
  ) : (
    content
  )
}
