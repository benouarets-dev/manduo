import { AccountMenu } from "@/components/account-menu"
import { roles } from "@/components/contacts/roles"
import { PortalCard } from "@/components/portal-card"
import { Shell } from "@/components/shell"
import { Button } from "@/components/ui/button"
import { currentAccount } from "@/lib/account"
import { ApiError, getPortal, load, portalAccess, webSession } from "@/lib/api"
import { oidcEnabled } from "@/lib/auth/env"
import { tenantAccentVars } from "@/lib/brand"
import { canSeeInvoices, getPortalMe } from "@/lib/portal"

export default async function Layout({
  children,
  params,
}: LayoutProps<"/portal/[slug]">) {
  const { slug } = await params
  const [me, portal] = await Promise.all([getPortalMe(), load(getPortal(slug))])
  if (!me) {
    const session = await webSession()
    const choices = session
      ? await portalAccess(session.accessToken).catch((error: unknown) => {
          if (error instanceof ApiError && error.problem.status === 403)
            return []
          throw error
        })
      : []
    return (
      <PortalCard
        title={portal.name}
        description={
          choices.length > 0
            ? "Wähle deinen Kundenzugang."
            : "Melde dich mit deinem bestehenden Konto an oder öffne den Link aus deiner Einladung."
        }
      >
        {choices.length > 0 && (
          <form
            action="/auth/customer"
            method="post"
            className="flex flex-col gap-2"
          >
            {choices.map(({ id, name }) => (
              <Button
                key={id}
                type="submit"
                name="customer"
                value={id}
                variant="outline"
                size="lg"
                className="w-full justify-center"
              >
                {name}
              </Button>
            ))}
          </form>
        )}
        {oidcEnabled() && !session && (
          <Button
            size="lg"
            className="w-full justify-center"
            nativeButton={false}
            render={<a href="/auth/login" />}
          >
            Anmelden
          </Button>
        )}
        {session && (
          <AccountMenu
            account={await currentAccount({ name: "Konto", email: "" })}
            canSignOut
            trigger={
              <Button variant="outline" className="h-12 justify-start" />
            }
          />
        )}
      </PortalCard>
    )
  }
  const admin =
    me.contact.role === "admin" && me.customer.kind === "organization"
  const account = await currentAccount({
    name: `${me.contact.firstName} ${me.contact.lastName}`,
    email: me.contact.email ?? "",
  })
  return (
    // Die Marke des Mandanten führt: Hauptaktionen und Fokus in seiner Farbe.
    <div className="contents" style={tenantAccentVars(portal.accent)}>
      <Shell
        area={
          admin
            ? "portalAdmin"
            : canSeeInvoices(me)
              ? "portalFinance"
              : "portal"
        }
        managed={me.managed}
        canShop={me.contact.role === "admin"}
        hasBrandKit={me.customer.brandKitEnabled}
        title={portal.name}
        subtitle={me.customer.displayName}
        account={{ ...account, role: roles[me.contact.role] }}
      >
        {children}
      </Shell>
    </div>
  )
}
