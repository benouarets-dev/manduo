"use client"

import {
  CircleXIcon,
  CreditCardIcon,
  PackageIcon,
  KeyRoundIcon,
  MailIcon,
  MinusIcon,
  ReceiptTextIcon,
  RefreshCwIcon,
  StoreIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useRef, useState, useTransition } from "react"
import { toast } from "sonner"

import { cancelPortalSubscription } from "@/components/stalwart/actions"
import { MailboxLicenseDialog } from "@/components/stalwart/mailbox-license-actions"
import {
  MailRowAction,
  MailRowActions,
} from "@/components/stalwart/mail-row-actions"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"

export function LicenseRefresh({ inMenu = false }: { inMenu?: boolean }) {
  const router = useRouter()
  const [pending, start] = useTransition()
  const refresh = () => start(() => router.refresh())

  if (inMenu) {
    return (
      <DropdownMenuItem disabled={pending} onClick={refresh}>
        <RefreshCwIcon aria-hidden /> Aktualisieren
      </DropdownMenuItem>
    )
  }

  return (
    <Button
      variant="outline"
      type="button"
      disabled={pending}
      onClick={refresh}
    >
      {pending ? <Spinner /> : <RefreshCwIcon aria-hidden />}
      Aktualisieren
    </Button>
  )
}

export function LicenseActions({
  name,
  licensesHref,
  billingHref,
  marketHref,
  invoicesHref,
  showPaymentSettings,
  cancellationId,
  mailbox,
}: {
  name: string
  licensesHref?: string
  billingHref?: string
  marketHref?: string
  invoicesHref?: string
  showPaymentSettings?: boolean
  cancellationId?: string
  mailbox?: { id: string; email: string; canRevoke: boolean }
}) {
  const router = useRouter()
  const trigger = useRef<HTMLButtonElement>(null)
  const [dialog, setDialog] = useState<"cancel" | "revoke">()
  const [pending, start] = useTransition()

  return (
    <>
      <MailRowActions label={name} triggerRef={trigger}>
        {licensesHref && (
          <DropdownMenuLinkItem render={<Link href={licensesHref} />}>
            <KeyRoundIcon aria-hidden /> Lizenzzuweisungen öffnen
          </DropdownMenuLinkItem>
        )}
        {billingHref && (
          <DropdownMenuLinkItem render={<Link href={billingHref} />}>
            <PackageIcon aria-hidden /> Gebuchte Produkte
          </DropdownMenuLinkItem>
        )}
        {invoicesHref && (
          <DropdownMenuLinkItem render={<Link href={invoicesHref} />}>
            <ReceiptTextIcon aria-hidden /> Abonnementrechnungen
          </DropdownMenuLinkItem>
        )}
        {showPaymentSettings && (
          <DropdownMenuLinkItem
            render={<Link href="/billing/payment-method" />}
          >
            <CreditCardIcon aria-hidden /> Zahlungsmethode verwalten
          </DropdownMenuLinkItem>
        )}
        {marketHref && (
          <DropdownMenuLinkItem render={<Link href={marketHref} />}>
            <StoreIcon aria-hidden /> Im Marktplatz ansehen
          </DropdownMenuLinkItem>
        )}
        {mailbox && (
          <DropdownMenuLinkItem
            render={
              <Link
                href={`/email/mailboxes?q=${encodeURIComponent(mailbox.email)}`}
              />
            }
          >
            <MailIcon aria-hidden /> Postfach öffnen
          </DropdownMenuLinkItem>
        )}
        {(cancellationId || mailbox?.canRevoke) && (
          <>
            <DropdownMenuSeparator />
            {cancellationId && (
              <MailRowAction
                variant="destructive"
                onClick={() => setDialog("cancel")}
              >
                <CircleXIcon aria-hidden /> Abonnement kündigen
              </MailRowAction>
            )}
            {mailbox?.canRevoke && (
              <MailRowAction
                variant="destructive"
                onClick={() => setDialog("revoke")}
              >
                <MinusIcon aria-hidden /> Lizenz entziehen
              </MailRowAction>
            )}
          </>
        )}
      </MailRowActions>
      {cancellationId && (
        <AlertDialog
          open={dialog === "cancel"}
          onOpenChange={(open) => !open && !pending && setDialog(undefined)}
        >
          <AlertDialogContent finalFocus={trigger}>
            <AlertDialogHeader>
              <AlertDialogTitle>Abonnement kündigen?</AlertDialogTitle>
              <AlertDialogDescription>
                Die Kündigung von „{name}“ stoppt zukünftige Abrechnungen.
                Bereits ausgestellte Rechnungen bleiben bestehen.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel disabled={pending}>
                Abbrechen
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() =>
                  start(async () => {
                    const result =
                      await cancelPortalSubscription(cancellationId)
                    if (!result.ok) {
                      toast.error(
                        result.error ??
                          "Die Kündigung konnte nicht gespeichert werden."
                      )
                      return
                    }
                    setDialog(undefined)
                    toast.success("Abonnement gekündigt.")
                    router.refresh()
                  })
                }
              >
                {pending && <Spinner />}
                Abonnement kündigen
              </Button>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
      {mailbox?.canRevoke && (
        <MailboxLicenseDialog
          id={mailbox.id}
          email={mailbox.email}
          licenses={[]}
          addons={[]}
          mode={dialog === "revoke" ? "revoke" : undefined}
          onClose={() => setDialog(undefined)}
          finalFocus={trigger}
        />
      )}
    </>
  )
}
