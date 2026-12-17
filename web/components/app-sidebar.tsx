"use client"

import { Building2Icon, ChevronRightIcon, ServerIcon } from "lucide-react"
import Link from "next/link"
import { usePathname, useSearchParams } from "next/navigation"

import { AccountMenu, type Account } from "@/components/account-menu"
import type { Profile } from "@/components/profile-dialog"
import { CommandSearch } from "@/components/command-search"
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
} from "@/components/ui/sidebar"
import {
  isActive,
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
  const workspace =
    area === "staff" ? staffWorkspace(pathname, params.get("area")) : undefined
  const sections = sectionsFor(area, managed, workspace, hasBrandKit, canShop)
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
            const active = isActive(pathname, item.href)
            const link = (
              <SidebarMenuButton
                isActive={active}
                tooltip={item.label}
                render={
                  <Link
                    href={workspaceHref(item.href, workspace)}
                    aria-current={
                      active && (!item.children || pathname === item.href)
                        ? "page"
                        : undefined
                    }
                  />
                }
              >
                <item.icon aria-hidden="true" />
                <span>{item.label}</span>
              </SidebarMenuButton>
            )
            const subLinks = item.children?.map((child) => {
              const current = isActive(pathname, child.href)
              return (
                <SidebarMenuSubItem key={child.href}>
                  <SidebarMenuSubButton
                    isActive={current}
                    render={
                      <Link
                        href={child.href}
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
            if (
              (item.href === "/mail" ||
                item.href === "/email" ||
                item.href === "/billing") &&
              subLinks
            ) {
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
        {workspace && (
          <nav aria-label="Arbeitsbereich">
            <SidebarMenu className="grid grid-cols-2 gap-0.5 rounded-md bg-sidebar-accent/70 p-0.5 group-data-[collapsible=icon]:grid-cols-1 group-data-[collapsible=icon]:bg-transparent group-data-[collapsible=icon]:p-0">
              {staffWorkspaces.map(({ value, label, href, icon: Icon }) => (
                <SidebarMenuItem key={value}>
                  <SidebarMenuButton
                    size="sm"
                    className="justify-center gap-1 px-1 text-xs data-active:bg-background data-active:shadow-[0_1px_2px_oklch(0_0_0/0.06)]"
                    isActive={workspace === value}
                    tooltip={label}
                    render={
                      <Link
                        href={href}
                        aria-label={label}
                        aria-current={workspace === value ? "true" : undefined}
                      />
                    }
                  >
                    <Icon
                      aria-hidden="true"
                      className="hidden group-data-[collapsible=icon]:block"
                    />
                    <span className="group-data-[collapsible=icon]:hidden">
                      {label}
                    </span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </nav>
        )}
        <CommandSearch items={searchItems} />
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
