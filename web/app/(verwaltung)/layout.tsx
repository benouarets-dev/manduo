import { cookies } from "next/headers"
import { connection } from "next/server"

import type { NotificationList } from "@/components/notification-actions"
import { AssistantDock } from "@/components/assistant/assistant-dock"
import {
  assistantModeCookie,
  parseAssistantMode,
} from "@/components/assistant/mode"
import { NotificationsMenu } from "@/components/notifications-menu"
import type { TenantApp } from "@/components/objects/actions"
import { RunningTimer } from "@/components/projects/running-timer"
import { Shell } from "@/components/shell"
import { currentAccount } from "@/lib/account"
import { api, type Me, type Timer } from "@/lib/api"
import { optionalFeature, staffRoles } from "@/lib/roles"

export default async function Layout({
  children,
  modal,
}: {
  children: React.ReactNode
  modal: React.ReactNode
}) {
  await connection()
  const [me, timer, notifications, apps] = await Promise.all([
    api<Me>("/v1/me"),
    api<Timer>("/v1/timer"),
    optionalFeature(api<NotificationList>("/v1/notifications")),
    optionalFeature(api<{ items: TenantApp[] }>("/v1/apps")),
  ])
  const disabledApps = (apps?.items ?? []).filter((app) => !app.enabled)
  // Basiert auf dem Zeitpunkt, zu dem der Server den laufenden Eintrag gelesen hat.
  // eslint-disable-next-line react-hooks/purity
  const timerSnapshot = { ...timer, serverNow: Date.now() }
  const account = await currentAccount({ name: me.user, email: me.email })
  const assistantMode = parseAssistantMode(
    (await cookies()).get(assistantModeCookie)?.value
  )
  return (
    <>
      <Shell
        area="staff"
        managed={me.managed}
        title={me.tenant}
        subtitle="Manduo"
        disabledApps={disabledApps}
        hiddenPages={disabledApps.flatMap((app) => app.pages)}
        appManager={me.role === "owner" || me.role === "admin"}
        account={{ ...account, role: staffRoles[me.role] }}
        profile={{
          name: me.user,
          email: me.email,
          phone: me.phone,
          jobTitle: me.jobTitle,
        }}
        sandbox={{
          active: me.sandbox,
          canReset: me.role === "owner" || me.role === "admin",
        }}
        actions={
          notifications && (
            <NotificationsMenu
              items={notifications.items}
              unread={notifications.unread}
            />
          )
        }
        aside={
          !me.sandbox &&
          assistantMode !== "off" && <AssistantDock mode={assistantMode} />
        }
      >
        {children}
      </Shell>
      {modal}
      <RunningTimer initial={timerSnapshot} />
    </>
  )
}
