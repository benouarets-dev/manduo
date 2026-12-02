import { DownloadIcon, FilesIcon, PaletteIcon } from "lucide-react"

import { searchBrandKitCandidates } from "@/components/collab/actions"
import { DocumentBreadcrumb } from "@/components/collab/document-breadcrumb"
import { DocumentCreateGroup } from "@/components/collab/document-create-group"
import {
  DocumentExplorerHeader,
  DocumentExplorerSidebar,
} from "@/components/collab/document-explorer"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  api,
  type BillingProfile,
  type Branding,
  type CustomerPage,
  type DocumentFolder,
  type NumberRange,
} from "@/lib/api"
import { optionalFeature } from "@/lib/roles"

async function DocumentCreateActions({
  folders,
  customers: suppliedCustomers,
  activeFolder,
  defaultOpenBrandKit,
}: {
  folders: DocumentFolder[]
  customers?: CustomerPage["items"]
  activeFolder: string
  defaultOpenBrandKit?: boolean
}) {
  const [customers, branding, profile, numberRanges, candidates] =
    await Promise.all([
      suppliedCustomers ??
        api<CustomerPage>("/v1/customers?limit=200").then((page) => page.items),
      optionalFeature(api<Branding>("/v1/branding")),
      optionalFeature(api<BillingProfile>("/v1/billing/profile")),
      optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
      searchBrandKitCandidates("", 1),
    ])
  return (
    <DocumentCreateGroup
      customers={customers
        .map(
          ({
            id,
            displayName,
            primaryContact,
            number,
            street,
            postalCode,
            city,
          }) => ({
            id,
            name: displayName,
            primaryContact,
            number,
            street,
            postalCode,
            city,
          })
        )
        .sort((a, b) => a.name.localeCompare(b.name, "de"))}
      folders={folders}
      activeFolder={activeFolder}
      branding={branding}
      profile={profile}
      suggestedContractNumber={
        numberRanges?.items.find(({ kind }) => kind === "contract")?.preview
      }
      brandKitCandidates={candidates}
      defaultOpenBrandKit={defaultOpenBrandKit}
    />
  )
}

export async function DocumentWorkspace({
  children,
  folders: suppliedFolders,
  customers,
  canWrite,
  activeFolder = "",
  rootOnly = false,
  unassignedOnly = false,
  brandKit = false,
  customerName,
  archive,
  defaultOpenBrandKit,
}: {
  children: React.ReactNode
  folders?: DocumentFolder[]
  customers?: CustomerPage["items"]
  canWrite: boolean
  activeFolder?: string
  rootOnly?: boolean
  unassignedOnly?: boolean
  brandKit?: boolean
  customerName?: string
  archive?: string
  defaultOpenBrandKit?: boolean
}) {
  const folders =
    suppliedFolders ??
    (
      await optionalFeature(
        api<{ items: DocumentFolder[] }>("/v1/document-folders")
      )
    )?.items ??
    []
  return (
    <>
      <PageHeader
        icon={brandKit ? PaletteIcon : FilesIcon}
        title={brandKit ? "Brand-Kit" : "Dokumente"}
        titleBadge={
          customerName && (
            <Badge
              variant="secondary"
              className="min-w-0 flex-initial tracking-normal wrap-anywhere whitespace-normal"
            >
              {customerName}
            </Badge>
          )
        }
        info={
          brandKit && customerName
            ? "Logos, Farben, Typografie und Vorlagen des Corporate Designs."
            : undefined
        }
      >
        {archive && (
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={archive} download />}
          >
            <DownloadIcon aria-hidden />
            Alles herunterladen
          </Button>
        )}
        {canWrite && (
          <DocumentCreateActions
            folders={folders}
            customers={customers}
            activeFolder={activeFolder}
            defaultOpenBrandKit={defaultOpenBrandKit}
          />
        )}
      </PageHeader>

      <div className="grid items-start gap-5 lg:grid-cols-[260px_minmax(0,1fr)]">
        <DocumentExplorerSidebar
          brandKit={brandKit}
          folders={folders}
          activeFolder={activeFolder}
          rootOnly={rootOnly}
          unassignedOnly={unassignedOnly}
          canWrite={canWrite}
        />
        <div className="flex min-w-0 flex-col gap-4">
          {brandKit ? (
            <DocumentBreadcrumb
              segments={
                customerName
                  ? [
                      { label: "Brand-Kit", href: "/documents/brand-kit" },
                      { label: customerName },
                    ]
                  : [{ label: "Brand-Kit" }]
              }
            />
          ) : (
            <DocumentExplorerHeader
              folders={folders}
              activeFolder={activeFolder}
              rootOnly={rootOnly}
              unassignedOnly={unassignedOnly}
            />
          )}
          {children}
        </div>
      </div>
    </>
  )
}
