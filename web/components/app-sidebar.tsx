"use client"

import { Building2Icon, ChevronRightIcon, ServerIcon } from "lucide-react"
import Link from "next/link"
import { usePathname, useSearchParams } from "next/navigation"

import { AccountMenu, type Account } from "@/components/account-menu"
import type { Profile } from "@/components/profile-dialog"
import { CommandSearch } from "@/components/command-search"
import { IconTip } from "@/components/icon-tip"
import { ManduoIcon, ManduoLogo } from "@/components/manduo-brand"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarRail,
  useSidebar,
} from "@/components/ui/sidebar"
import { cn } from "@/lib/utils"
import {
  isActive,
  isActiveItem,
  navigationLinks,
  sectionsFor,
  staffWorkspace,
  workspaceHref,
  type Area,
} from "@/lib/navigation"

const administrationHome = "/mail"

const staffWorkspaces = [
  {
    value: "verwaltung",
    label: "Verwaltung",
    href: "/overview",
    icon: Building2Icon,
  },
  {
    value: "administration",
    label: "Administration",
    href: administrationHome,
    icon: ServerIcon,
  },
] as const

export function AppSidebar({
  area,
  managed,
  hasBrandKit,
  canShop,
  hiddenPages,
  title,
  subtitle,
  account,
  canSignOut,
  sandbox,
  profile,
}: {
  area: Area
  /** sevDesk führt die Daten. */
  managed: boolean
  hasBrandKit?: boolean
  canShop?: boolean
  /** Seiten ausgeschalteter Apps. */
  hiddenPages?: string[]
  title: string
  subtitle: string
  account: Account
  canSignOut: boolean
  /** Nur in der Verwaltung: Testbereich statt echter Daten. */
  sandbox?: { active: boolean; canReset: boolean }
  /** Nur in der Verwaltung: eigene Angaben bearbeiten. */
  profile?: Profile
}) {
  const pathname = usePathname()
  const params = useSearchParams()
  const collapsed = useSidebar().state === "collapsed"
  const workspace =
    area === "staff" ? staffWorkspace(pathname, params.get("area")) : undefined
  const sections = sectionsFor(
    area,
    managed,
    workspace,
    hasBrandKit,
    canShop,
    hiddenPages
  )
  const searchItems = navigationLinks(sections).map((item) => ({
    title: item.label,
    href: workspaceHref(item.href, workspace),
    section: item.section ?? "Allgemein",
  }))

  const renderSection = (
    section: (typeof sections)[number],
    className?: string
  ) => (
    <SidebarGroup key={section.label ?? "start"} className={className}>
      {section.label && <SidebarGroupLabel>{section.label}</SidebarGroupLabel>}
      <SidebarGroupContent>
        <SidebarMenu>
          {section.items.map((item) => {
            const active = isActiveItem(pathname, item)
            const link = (
              <SidebarMenuButton
                // Mit Unterseiten markiert die Unterseite die Stelle; der Hauptpunkt wird nur kräftiger.
                isActive={active && (!item.children || collapsed)}
                className={
                  item.children && active
                    ? "font-medium text-sidebar-accent-foreground"
                    : undefined
                }
                tooltip={item.label}
                render={
                  <Link
                    href={workspaceHref(item.href, workspace)}
                    aria-current={!item.children && active ? "page" : undefined}
                  />
                }
              >
                <item.icon aria-hidden="true" />
                <span>{item.label}</span>
              </SidebarMenuButton>
            )
            // Nur der genaueste passende Unterpunkt ist aktiv (Brand-Kit statt Dokumente).
            const currentChild = (item.children ?? [])
              .filter((child) => isActive(pathname, child.href))
              .sort((a, b) => b.href.length - a.href.length)[0]
            const subLinks = item.children?.map((child) => {
              const current = child === currentChild
              return (
                <SidebarMenuSubItem key={child.href}>
                  <SidebarMenuSubButton
                    isActive={current}
                    render={
                      <Link
                        href={workspaceHref(child.href, workspace)}
                        aria-current={current ? "page" : undefined}
                      />
                    }
                  >
                    <child.icon aria-hidden="true" />
                    <span>{child.label}</span>
                  </SidebarMenuSubButton>
                </SidebarMenuSubItem>
              )
            })
            // Hauptpunkte mit Unterseiten klappen auf; offen, solange man darin arbeitet.
            if (subLinks) {
              return (
                <Collapsible
                  key={`${item.href}:${active}`}
                  defaultOpen={active}
                  render={<SidebarMenuItem />}
                >
                  {link}
                  <CollapsibleTrigger
                    render={
                      <SidebarMenuAction className="group/mail-trigger" />
                    }
                    aria-label={`${item.label}-Unterseiten ein- oder ausklappen`}
                  >
                    <ChevronRightIcon
                      aria-hidden
                      className="group-aria-expanded/mail-trigger:rotate-90 motion-safe:transition-transform"
                    />
                  </CollapsibleTrigger>
                  <CollapsibleContent render={<SidebarMenuSub />}>
                    {subLinks}
                  </CollapsibleContent>
                </Collapsible>
              )
            }
            return (
              <SidebarMenuItem key={item.href}>
                {link}
                {subLinks && <SidebarMenuSub>{subLinks}</SidebarMenuSub>}
              </SidebarMenuItem>
            )
          })}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  )

  const footerSection = sections.at(-1)

  return (
    <Sidebar collapsible="icon" aria-label="Hauptnavigation">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              size="lg"
              render={
                <Link
                  href={
                    workspace === "administration" ? administrationHome : "/"
                  }
                  aria-label={
                    area === "staff"
                      ? workspace === "administration"
                        ? "Manduo Administration Startseite"
                        : "Manduo Verwaltung Startseite"
                      : `${title} Portal Startseite`
                  }
                />
              }
            >
              {area === "staff" ? (
                <>
                  <div className="hidden aspect-square size-8 shrink-0 items-center justify-center rounded-md border border-sidebar-border bg-sidebar-accent/40 p-1 group-data-[collapsible=icon]:flex">
                    <ManduoIcon className="h-3.5 w-auto" />
                  </div>
                  <div className="flex min-w-0 flex-1 items-center text-left group-data-[collapsible=icon]:hidden">
                    <ManduoLogo className="h-5 w-auto" />
                  </div>
                </>
              ) : (
                <>
                  <div className="flex aspect-square size-8 shrink-0 items-center justify-center rounded-md border border-sidebar-border bg-sidebar-accent/40 p-1">
                    <ManduoIcon className="h-3.5 w-auto" />
                  </div>
                  <div className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">{title}</span>
                    <span className="truncate text-xs text-muted-foreground">
                      {subtitle}
                    </span>
                  </div>
                </>
              )}
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
        <CommandSearch items={searchItems} />
        {workspace && (
          <nav
            aria-label="Arbeitsbereich"
            className="flex items-center gap-1 px-0.5 group-data-[collapsible=icon]:flex-col group-data-[collapsible=icon]:px-0"
          >
            {/* Wie Notions „Home“-Leiste: der aktive Bereich mit Namen, die anderen als Symbol. */}
            {staffWorkspaces.map(({ value, label, href, icon: Icon }) => {
              const active = workspace === value
              const link = (
                <Link
                  href={href}
                  aria-label={label}
                  aria-current={active ? "true" : undefined}
                  className={cn(
                    "flex h-8 shrink-0 items-center justify-center gap-2 rounded-lg text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-3 focus-visible:ring-ring/35 [&_svg]:size-[18px] [&_svg]:shrink-0",
                    active
                      ? "bg-sidebar-accent px-2.5 font-semibold text-sidebar-accent-foreground group-data-[collapsible=icon]:size-8 group-data-[collapsible=icon]:px-0"
                      : "size-8"
                  )}
                >
                  <Icon aria-hidden="true" />
                  {active && (
                    <span className="text-base group-data-[collapsible=icon]:hidden">
                      {label}
                    </span>
                  )}
                </Link>
              )
              return active ? (
                <span key={value} className="contents">
                  {link}
                </span>
              ) : (
                <IconTip key={value} label={label}>
                  {link}
                </IconTip>
              )
            })}
          </nav>
        )}
      </SidebarHeader>
      <SidebarContent>
        {sections.slice(0, -1).map((section) => renderSection(section))}
      </SidebarContent>
      <SidebarFooter>
        {/* Der Fuß rückt schon selbst ein; so steht „System“ bündig mit den Gruppen darüber. */}
        {footerSection && renderSection(footerSection, "px-0")}
        <SidebarMenu>
          <SidebarMenuItem>
            <AccountMenu
              account={account}
              canSignOut={canSignOut}
              trigger={<SidebarMenuButton size="lg" />}
              sandbox={sandbox}
              profile={profile}
            />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
