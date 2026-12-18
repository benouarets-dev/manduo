import type { Metadata } from "next"

import { PortalCard } from "@/components/portal-card"
import { Button } from "@/components/ui/button"

function titleFor(reason: string | string[] | undefined) {
  return reason === "unavailable"
    ? "Anmeldung vorübergehend nicht erreichbar"
    : reason === "invitation"
      ? "Einladung ungültig"
      : "Anmeldung unterbrochen"
}

export async function generateMetadata({
  searchParams,
}: PageProps<"/auth/problem">): Promise<Metadata> {
  return { title: titleFor((await searchParams).reason) }
}

export default async function Page({
  searchParams,
}: PageProps<"/auth/problem">) {
  const reason = (await searchParams).reason
  const unavailable = reason === "unavailable"
  const invitation = reason === "invitation"

  const title = titleFor(reason)

  const description = unavailable
    ? "Der Anmeldedienst antwortet momentan nicht. Versuche es in einem Moment erneut. Falls du eine Einladung hast, öffne dazu den ursprünglichen Manduo-Link."
    : invitation
      ? "Dieser Einladungslink ist abgelaufen oder wurde bereits verwendet. Bitte wende dich an deinen Ansprechpartner oder öffne den ursprünglichen Manduo-Link."
      : "Die Anmeldung wurde abgebrochen. Öffne bei einer Einladung noch einmal den ursprünglichen Manduo-Link – ein bereits bestätigtes Konto kannst du dort direkt verwenden."

  return (
    <PortalCard title={title} description={description}>
      <Button
        size="lg"
        className="w-full justify-center"
        nativeButton={false}
        render={<a href="/auth/login" />}
      >
        Erneut anmelden
      </Button>
    </PortalCard>
  )
}
