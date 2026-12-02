"use client"

import { Dialog } from "@base-ui/react/dialog"
import {
  DownloadIcon,
  HardDriveIcon,
  KeyRoundIcon,
  KeySquareIcon,
  LockKeyholeIcon,
  PackagePlusIcon,
  PanelRightIcon,
} from "lucide-react"
import { useRef, useState } from "react"

import { MailboxAppleConfig } from "@/components/stalwart/mailbox-apple-config"
import {
  MailboxLicenseDialog,
  type MailboxLicenseMode,
} from "@/components/stalwart/mailbox-license-actions"
import { MailboxDetails } from "@/components/stalwart/mail-directory-details"
import {
  MailRowAction,
  MailRowActions,
} from "@/components/stalwart/mail-row-actions"
import { PortalMailboxReset } from "@/components/stalwart/portal-mail-admin"
import { MailboxPasswords } from "@/components/stalwart/portal-mail-self-service"
import { StorageCart } from "@/components/stalwart/portal-mail-storage-cart"
import { DropdownMenuSeparator } from "@/components/ui/dropdown-menu"
import { Apple } from "@/components/ui/svgs/apple"
import { AppleDark } from "@/components/ui/svgs/appleDark"
import type { Schemas, StalwartMailbox } from "@/lib/api"

export function PortalMailboxMenu({
  mailbox,
  canManage,
  imapHost,
  smtpHost,
  licenses,
  addons,
  storage,
}: {
  mailbox: StalwartMailbox
  canManage: boolean
  imapHost: string
  smtpHost: string
  licenses: { id: string; name: string }[]
  addons: { id: string; name: string }[]
  storage?: Schemas["PortalMailStorage"]
}) {
  const finalFocus = useRef<HTMLButtonElement>(null)
  const [handles] = useState(() => ({
    details: Dialog.createHandle(),
    passwords: Dialog.createHandle(),
    apple: Dialog.createHandle(),
    reset: Dialog.createHandle(),
    storage: Dialog.createHandle(),
  }))
  const [licenseMode, setLicenseMode] = useState<MailboxLicenseMode>()
  const { id, email, displayName } = mailbox
  const active = mailbox.status === "active"
  const canSetUp = mailbox.selfService || (canManage && active)
  const current = mailbox.package?.subscriptionId

  return (
    <>
      <MailRowActions label={email} triggerRef={finalFocus}>
        <MailRowAction onClick={() => handles.details.open(null)}>
          <PanelRightIcon aria-hidden />
          Details
        </MailRowAction>
        {mailbox.exportUntil && (
          <MailRowAction
            render={
              <a href={`/email/mailboxes/${encodeURIComponent(id)}/export`} />
            }
          >
            <DownloadIcon aria-hidden />
            Postfach als ZIP exportieren
          </MailRowAction>
        )}
        {canSetUp && (
          <>
            <MailRowAction onClick={() => handles.passwords.open(null)}>
              <LockKeyholeIcon aria-hidden />
              App-Passwörter
            </MailRowAction>
            <MailRowAction onClick={() => handles.apple.open(null)}>
              <Apple className="dark:hidden" aria-hidden />
              <AppleDark className="hidden dark:block" aria-hidden />
              Apple-Konfiguration
            </MailRowAction>
          </>
        )}
        {storage && (
          <MailRowAction onClick={() => handles.storage.open(null)}>
            <HardDriveIcon aria-hidden />
            Speicher anfragen
          </MailRowAction>
        )}
        {canManage && (
          <>
            <MailRowAction onClick={() => handles.reset.open(null)}>
              <KeySquareIcon aria-hidden />
              Hauptpasswort zurücksetzen
            </MailRowAction>
            <DropdownMenuSeparator />
            <MailRowAction onClick={() => setLicenseMode("license")}>
              <KeyRoundIcon aria-hidden />
              {current ? "Lizenz wechseln" : "Lizenz zuweisen"}
            </MailRowAction>
            {active && (
              <MailRowAction onClick={() => setLicenseMode("addon")}>
                <PackagePlusIcon aria-hidden />
                Add-on hinzufügen
              </MailRowAction>
            )}
            {current && (
              <MailRowAction
                variant="destructive"
                onClick={() => setLicenseMode("revoke")}
              >
                <KeyRoundIcon aria-hidden />
                Lizenz entziehen
              </MailRowAction>
            )}
          </>
        )}
      </MailRowActions>
      <MailboxDetails
        mailbox={mailbox}
        rowDialog={{ handle: handles.details, finalFocus }}
      />
      {canSetUp && (
        <>
          <MailboxPasswords
            id={id}
            email={email}
            handle={handles.passwords}
            finalFocus={finalFocus}
          />
          <MailboxAppleConfig
            id={id}
            email={email}
            displayName={displayName}
            imapHost={imapHost}
            smtpHost={smtpHost}
            handle={handles.apple}
            finalFocus={finalFocus}
          />
        </>
      )}
      {storage && (
        <StorageCart
          mailboxes={[mailbox]}
          storage={storage}
          rowDialog={{ handle: handles.storage, finalFocus }}
        />
      )}
      {canManage && (
        <>
          <PortalMailboxReset
            id={id}
            email={email}
            handle={handles.reset}
            finalFocus={finalFocus}
          />
          <MailboxLicenseDialog
            id={id}
            email={email}
            current={current}
            licenses={licenses}
            addons={addons}
            mode={licenseMode}
            onClose={() => setLicenseMode(undefined)}
            finalFocus={finalFocus}
          />
        </>
      )}
    </>
  )
}
