"use client"

import { CreditCardIcon } from "lucide-react"
import { useTransition } from "react"
import { toast } from "sonner"

import { startPortalCheckout } from "./actions"
import { IconTip } from "@/components/icon-tip"
import { Button } from "@/components/ui/button"

export function PortalPayButton({
  invoiceId,
  number,
}: {
  invoiceId: string
  number: string
}) {
  const [pending, start] = useTransition()
  return (
    <IconTip label={`${number} online bezahlen`}>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        disabled={pending}
        aria-label={`${number} online bezahlen`}
        onClick={() =>
          start(async () => {
            const res = await startPortalCheckout(invoiceId)
            if (res.error) {
              toast.error(res.error)
              return
            }
            if (res.checkoutUrl) {
              window.location.assign(res.checkoutUrl)
            }
          })
        }
      >
        <CreditCardIcon />
      </Button>
    </IconTip>
  )
}
