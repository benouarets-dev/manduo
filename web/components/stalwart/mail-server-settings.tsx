"use client"

import { CopyIcon } from "lucide-react"
import { toast } from "sonner"

import { IconTip } from "@/components/icon-tip"
import { Button } from "@/components/ui/button"
import type { CustomerStalwartOverview } from "@/lib/api"

export function MailServerSettings({
  imapHost,
  smtpHost,
}: Pick<CustomerStalwartOverview, "imapHost" | "smtpHost">) {
  const servers = [
    { label: "Posteingang (IMAP)", host: imapHost },
    { label: "Postausgang (SMTP)", host: smtpHost },
  ].filter(({ host }) => host)

  if (!servers.length) return null

  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <h2 className="text-sm font-semibold">
        Serverdaten für E-Mail-Programme
      </h2>
      <div className="grid gap-3 sm:grid-cols-2">
        {servers.map(({ label, host }) => (
          <div
            key={label}
            className="flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-sm"
          >
            <div className="min-w-0">
              <div className="text-xs text-muted-foreground">{label}</div>
              <div className="font-mono font-medium wrap-anywhere">{host}</div>
            </div>
            <IconTip label={`${label} kopieren`}>
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(host)
                    toast.success("Serveradresse kopiert.")
                  } catch {
                    toast.error(
                      "Die Serveradresse konnte nicht kopiert werden."
                    )
                  }
                }}
              >
                <CopyIcon aria-hidden />
              </Button>
            </IconTip>
          </div>
        ))}
      </div>
    </section>
  )
}
