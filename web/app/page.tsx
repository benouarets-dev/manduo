import { redirect } from "next/navigation"
import { connection } from "next/server"

import { PortalCard } from "@/components/portal-card"
import { Button } from "@/components/ui/button"
import { webSession } from "@/lib/api"
import { oidcEnabled } from "@/lib/auth/env"

export default async function Page() {
  await connection()
  if (oidcEnabled() && !(await webSession())) {
    return (
      <PortalCard
        title="Anmelden"
        description="Melde dich in der Verwaltung an."
      >
        <Button
          size="lg"
          className="w-full justify-center"
          nativeButton={false}
          render={<a href="/auth/login" />}
        >
          Anmelden
        </Button>
      </PortalCard>
    )
  }
  redirect("/overview")
}
