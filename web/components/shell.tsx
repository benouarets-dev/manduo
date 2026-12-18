import { ShortcutHelp } from "@/components/shortcut-help"
import { FlaskConicalIcon } from "lucide-react"

import { AppGate, type DisabledApp } from "@/components/app-gate"
import { AppSidebar } from "@/components/app-sidebar"
import { oidcEnabled } from "@/lib/auth/env"
import {
  HeaderBreadcrumb,
  HeaderBreadcrumbProvider,
} from "@/components/header-breadcrumb"
import { ThemeToggle } from "@/components/theme-toggle"
import { Separator } from "@/components/ui/separator"
import {
  SidebarInset,
  SidebarProvider,
  SidebarTrigger,
} from "@/components/ui/sidebar"

/** Rahmen von Verwaltung und Portal. */
export function Shell({
  children,
  actions,
  aside,
  disabledApps = [],
  appManager = false,
  ...sidebar
}: Omit<React.ComponentProps<typeof AppSidebar>, "canSignOut"> & {
  /** Ausgeschaltete Apps: ihre Seiten zeigen einen Hinweis statt des Inhalts. */
  disabledApps?: DisabledApp[]
  /** Darf Apps einschalten (Inhaber, Admin). */
  appManager?: boolean
  children: React.ReactNode
  /** Rechts im Kopfbereich. */
  actions?: React.ReactNode
  /** Feste Elemente neben dem Inhalt, etwa der Assistent. */
  aside?: React.ReactNode
}) {
  return (
    <SidebarProvider>
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground focus:shadow-lg focus:outline-2 focus:outline-offset-2 focus:outline-ring"
      >
        Zum Hauptinhalt springen
      </a>
      <AppSidebar {...sidebar} canSignOut={oidcEnabled()} />
      <SidebarInset className="min-w-0">
        <HeaderBreadcrumbProvider>
          <header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 bg-background px-4">
            <SidebarTrigger
              className="-ml-1"
              aria-label="Seitenleiste umschalten"
            />
            <Separator
              orientation="vertical"
              className="mr-2 self-center! data-[orientation=vertical]:h-4"
            />
            <HeaderBreadcrumb
              area={sidebar.area}
              managed={sidebar.managed}
              hasBrandKit={sidebar.hasBrandKit}
              canShop={sidebar.canShop}
              hiddenPages={sidebar.hiddenPages}
            />
            <div className="ml-auto flex shrink-0 items-center gap-2">
              {actions}
              <ThemeToggle />
              <ShortcutHelp />
            </div>
          </header>
          {sidebar.sandbox?.active && (
            <div
              role="status"
              className="sticky top-12 z-20 flex items-center justify-center gap-2 border-b border-border bg-muted px-4 py-1.5 text-xs font-medium text-foreground"
            >
              <FlaskConicalIcon aria-hidden className="size-3.5" />
              Testmodus: Du arbeitest mit Testdaten, getrennt von deinen echten
              Daten.
            </div>
          )}
          <div className="flex min-w-0 flex-1 overflow-x-clip [--marketplace-cart-width:clamp(14rem,23vw,20rem)] md:has-[[data-slot=marketplace-cart-sidebar]]:pr-(--marketplace-cart-width) lg:has-[[data-slot=assistant-sidebar]]:pr-96 xl:has-[[data-slot=guide-sidebar][data-open]]:pr-96">
            <main
              id="main-content"
              tabIndex={-1}
              className="mx-auto flex w-full max-w-[1400px] min-w-0 flex-1 flex-col gap-6 px-4 py-6 outline-none sm:px-6 lg:px-10 lg:py-8"
            >
              <AppGate apps={disabledApps} canManage={appManager}>
                {children}
              </AppGate>
            </main>
            {aside}
          </div>
        </HeaderBreadcrumbProvider>
      </SidebarInset>
    </SidebarProvider>
  )
}
