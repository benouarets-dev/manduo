import { PlugIcon } from "lucide-react"
import type { Metadata } from "next"

import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { ApiError, api, type Me } from "@/lib/api"
import { mcpScopeLabels } from "@/lib/mcp-scopes"

import { finishMcpConsent } from "./actions"

export const metadata: Metadata = {
  title: "Manduo-Konnektor verbinden",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
}

type Consent = { provider: string; scopes: string[]; allowed: boolean }

export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ request?: string; error?: string }>
}) {
  const { request, error } = await searchParams
  if (typeof request !== "string" || request.length > 3000) {
    return <p>Der Verbindungslink ist ungültig oder abgelaufen.</p>
  }
  const [me, consent] = await Promise.all([
    api<Me>("/v1/me"),
    api<Consent>("/v1/mcp/oauth/preview", {
      method: "POST",
      body: { request },
    }).catch((error: unknown) => {
      if (error instanceof ApiError && error.problem.status < 500) return null
      throw error
    }),
  ])
  if (!consent) return <p>Diese Verbindungsanfrage ist nicht mehr verfügbar.</p>

  return (
    <div className="w-full max-w-2xl space-y-5">
      <PageHeader
        icon={PlugIcon}
        title={`${consent.provider} mit Manduo verbinden`}
      />
      <p className="text-sm text-muted-foreground">
        {consent.provider} erhält Zugriff auf den Mandanten{" "}
        <strong className="text-foreground">{me.tenant}</strong> mit den
        freigegebenen Rechten deines Manduo-Kontos.
      </p>
      <section className="space-y-3 rounded-lg border bg-card p-4">
        <h2 className="font-semibold">Angefragte Rechte</h2>
        <ul className="list-disc space-y-1.5 pl-5 text-sm">
          {consent.scopes.map((scope) => (
            <li key={scope}>{mcpScopeLabels[scope] ?? scope}</li>
          ))}
        </ul>
        <p className="text-sm text-muted-foreground">
          Die Verbindung kann bis zu 30 Tage automatisch verlängert werden. Du
          kannst sie jederzeit in den Manduo-Einstellungen trennen.
        </p>
      </section>
      {(!consent.allowed || error) && (
        <p role="alert" className="text-sm text-destructive">
          {error === "oauth_request_already_used"
            ? "Diese Anfrage wurde bereits verwendet. Starte die Verbindung im Konnektor erneut."
            : "Für diese Freigabe fehlen Rechte oder die Anfrage ist abgelaufen."}
        </p>
      )}
      <form className="flex flex-wrap gap-2">
        <Button
          type="submit"
          formAction={finishMcpConsent.bind(null, request, true)}
          disabled={!consent.allowed || error === "oauth_request_already_used"}
        >
          Verbindung erlauben
        </Button>
        <Button
          type="submit"
          variant="outline"
          formAction={finishMcpConsent.bind(null, request, false)}
        >
          Ablehnen
        </Button>
      </form>
    </div>
  )
}
