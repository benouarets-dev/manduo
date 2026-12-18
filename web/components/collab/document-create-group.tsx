"use client"

import {
  ChevronDownIcon,
  PaletteIcon,
  ScrollTextIcon,
  UploadIcon,
} from "lucide-react"
import { useState } from "react"

import {
  BrandKitCreateDialog,
  type BrandKitCandidates,
} from "@/components/collab/brand-kit-create-dialog"
import {
  ContractStudioDialog,
  type ContractCustomerOption,
} from "@/components/collab/contract-dialog"
import { UploadDialog } from "@/components/collab/documents"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { BillingProfile, Branding, DocumentFolder } from "@/lib/api"

type Action = "upload" | "contract" | "brandKit"

export function DocumentCreateGroup({
  customers,
  folders,
  activeFolder,
  branding,
  profile,
  suggestedContractNumber,
  brandKitCandidates,
  defaultOpenBrandKit,
}: {
  customers: ContractCustomerOption[]
  folders: DocumentFolder[]
  activeFolder: string
  branding: Branding | null
  profile: BillingProfile | null
  suggestedContractNumber?: string
  brandKitCandidates: BrandKitCandidates
  defaultOpenBrandKit?: boolean
}) {
  const [active, setActive] = useState<Action | null>(
    defaultOpenBrandKit ? "brandKit" : null
  )
  const [brandKitDialogKey, setBrandKitDialogKey] = useState(0)

  return (
    <>
      <ButtonGroup aria-label="Dokumente anlegen">
        <Button
          type="button"
          className="px-2.5"
          data-shortcut="new"
          onClick={() => setActive("upload")}
        >
          <UploadIcon aria-hidden />
          Dokument hochladen
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                size="icon"
                aria-label="Weitere Dokumentaktionen"
                className="w-8 border-l! border-primary-foreground/20"
              />
            }
          >
            <ChevronDownIcon aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            className="w-auto min-w-56 rounded-xl p-2"
          >
            <DropdownMenuItem
              className="min-h-10 gap-2 px-3"
              onClick={() => setActive("upload")}
            >
              <UploadIcon aria-hidden />
              Dokument hochladen
            </DropdownMenuItem>
            <DropdownMenuItem
              className="min-h-10 gap-2 px-3"
              onClick={() => setActive("contract")}
            >
              <ScrollTextIcon aria-hidden />
              Vertrag erstellen
            </DropdownMenuItem>
            <DropdownMenuItem
              className="min-h-10 gap-2 px-3"
              onClick={() => {
                setBrandKitDialogKey((key) => key + 1)
                setActive("brandKit")
              }}
            >
              <PaletteIcon aria-hidden />
              Brand-Kit anlegen
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>
      <UploadDialog
        staff
        customers={customers}
        folders={folders}
        defaultFolder={activeFolder}
        open={active === "upload"}
        onOpenChange={(open) => !open && setActive(null)}
        hideTrigger
      />
      <ContractStudioDialog
        key={suggestedContractNumber ?? "new-contract"}
        customers={customers}
        folders={folders}
        defaultFolder={activeFolder}
        branding={branding}
        profile={profile}
        suggestedContractNumber={suggestedContractNumber}
        open={active === "contract"}
        onOpenChange={(open) => !open && setActive(null)}
        hideTrigger
      />
      <BrandKitCreateDialog
        key={brandKitDialogKey}
        candidates={brandKitCandidates}
        open={active === "brandKit"}
        onOpenChange={(open) => !open && setActive(null)}
      />
    </>
  )
}
