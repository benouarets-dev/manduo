"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  Building2Icon,
  CalendarClockIcon,
  CreditCardIcon,
  DatabaseIcon,
  FileSignatureIcon,
  FileTextIcon,
  HashIcon,
  KeyRoundIcon,
  LandmarkIcon,
  LayoutGridIcon,
  PaletteIcon,
  PercentIcon,
  ScaleIcon,
  ScrollTextIcon,
  ShieldCheckIcon,
  ShieldIcon,
  SlidersHorizontalIcon,
  UsersIcon,
  WebhookIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"

import { Button } from "@/components/ui/button"

export type SettingsNavKey =
  | "general"
  | "company"
  | "employees"
  | "taxes"
  | "accounting"
  | "branding"
  | "text-templates"
  | "legal-texts"
  | "number-ranges"
  | "booking-page"
  | "signatures"
  | "subscription"
  | "enterprise"
  | "privacy"
  | "api"
  | "webhooks"
  | "audit"
  | "apps"
  | "data-model"

export type SettingsNavGroup = {
  label: string
  items: {
    key: SettingsNavKey
    label: string
    icon: SettingsNavKey
  }[]
}

const ICONS: Record<SettingsNavKey, LucideIcon> = {
  general: SlidersHorizontalIcon,
  company: Building2Icon,
  employees: UsersIcon,
  taxes: PercentIcon,
  accounting: LandmarkIcon,
  branding: PaletteIcon,
  "text-templates": FileTextIcon,
  "legal-texts": ScaleIcon,
  "number-ranges": HashIcon,
  "booking-page": CalendarClockIcon,
  signatures: FileSignatureIcon,
  subscription: CreditCardIcon,
  enterprise: ShieldIcon,
  privacy: ShieldCheckIcon,
  api: KeyRoundIcon,
  webhooks: WebhookIcon,
  audit: ScrollTextIcon,
  apps: LayoutGridIcon,
  "data-model": DatabaseIcon,
}

function initialsFor(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return "M"
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}

/**
 * Einstellungs-Dialog im Stil der opngw-Console:
 * öffnet sich als schwebendes Vollbild-Modal über der aktuellen Seite (mit Backdrop, Escape & Schließen-X),
 * mit gruppierter Seitenleiste links, Mandanten-Footer und zentrierter Inhaltsspalte.
 */
export function SettingsWorkspace({
  groups,
  activeKey,
  activeTitle,
  tenantName,
  userEmail,
  isModal = false,
  children,
}: {
  groups: SettingsNavGroup[]
  activeKey: SettingsNavKey
  activeTitle: string
  tenantName: string
  userEmail: string
  isModal?: boolean
  children: React.ReactNode
}) {
  const router = useRouter()
  const ActiveIcon = ICONS[activeKey] ?? SlidersHorizontalIcon
  const handleClose = React.useCallback(() => {
    if (isModal) {
      router.back()
    } else {
      router.push("/overview")
    }
  }, [isModal, router])

  const popupRef = React.useRef<HTMLDivElement>(null)
  return (
    <DialogPrimitive.Root
      open
      onOpenChange={(open) => {
        if (!open) handleClose()
      }}
    >
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop className="fixed inset-0 z-40 bg-black/45 backdrop-blur-[2px] data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0" />
        <DialogPrimitive.Popup
          ref={popupRef}
          initialFocus={popupRef}
          data-slot="settings-dialog"
          className="fixed inset-2 z-40 flex overflow-hidden rounded-2xl border bg-background text-foreground shadow-2xl outline-none sm:inset-3 md:inset-5 data-open:animate-in data-open:fade-in-0 data-open:zoom-in-98"
        >
          {/* Linke gruppierte Einstellungs-Sidebar */}
          <aside
            aria-label="Einstellungsnavigation"
            className="hidden w-64 shrink-0 flex-col justify-between border-r bg-background md:flex"
          >
            <nav className="flex-1 overflow-y-auto px-3 py-4">
              {groups.map((group, gi) => (
                <div key={group.label} className={gi > 0 ? "mt-5" : ""}>
                  <div className="px-2.5 pb-1.5 text-[11px] font-medium text-muted-foreground">
                    {group.label}
                  </div>
                  <ul className="flex flex-col gap-0.5">
                    {group.items.map((item) => {
                      const Icon = ICONS[item.icon]
                      const active = item.key === activeKey
                      return (
                        <li key={item.key}>
                          <Link
                            replace
                            scroll={false}
                            href={`/settings?tab=${encodeURIComponent(item.key)}`}
                            aria-current={active ? "page" : undefined}
                            className={`flex items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-[13.5px] transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/35 ${
                              active
                                ? "bg-muted font-medium text-foreground"
                                : "text-muted-foreground hover:bg-muted/60 hover:text-foreground"
                            }`}
                          >
                            <Icon
                              aria-hidden
                              className={`size-4 shrink-0 ${
                                active
                                  ? "text-foreground"
                                  : "text-muted-foreground"
                              }`}
                            />
                            <span className="truncate">{item.label}</span>
                          </Link>
                        </li>
                      )
                    })}
                  </ul>
                </div>
              ))}
            </nav>

            {/* Mandanten-/Benutzer-Footer unten links */}
            <div className="border-t px-3 py-3">
              <div className="flex items-center gap-2.5">
                <div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary text-xs font-semibold text-primary-foreground">
                  {initialsFor(tenantName)}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs leading-tight font-semibold">
                    {tenantName}
                  </div>
                  <div className="truncate text-[11px] text-muted-foreground">
                    {userEmail}
                  </div>
                </div>
              </div>
            </div>
          </aside>

          {/* Rechter Hauptbereich: zentrierte Spalte + dezentes X oben rechts */}
          <div className="relative flex min-w-0 flex-1 flex-col overflow-hidden bg-muted/15">
            <div className="absolute top-3.5 right-3.5 z-10">
              <DialogPrimitive.Close
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Einstellungen schließen"
                  />
                }
              >
                <XIcon className="size-4" />
              </DialogPrimitive.Close>
            </div>

            {/* Mobile Navigationsleiste */}
            <div className="border-b bg-background px-4 py-2.5 pr-14 md:hidden">
              <select
                aria-label="Einstellungsbereich"
                className="h-9 w-full rounded-md border bg-background px-2 text-sm text-foreground focus-visible:outline-2 focus-visible:outline-ring"
                value={activeKey}
                onChange={(event) =>
                  router.replace(
                    `/settings?tab=${encodeURIComponent(event.target.value)}`,
                    { scroll: false }
                  )
                }
              >
                {groups.map((group) => (
                  <optgroup key={group.label} label={group.label}>
                    {group.items.map((item) => (
                      <option key={item.key} value={item.key}>
                        {item.label}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
            </div>

            <div className="flex-1 overflow-y-auto px-4 py-5 sm:px-8 lg:px-10 lg:py-8">
              <div className="mx-auto w-full max-w-7xl">
                <header className="mb-6 border-b pb-4">
                  <div className="flex items-center gap-2.5">
                    <ActiveIcon
                      aria-hidden
                      className="size-5 text-muted-foreground"
                    />
                    <DialogPrimitive.Title className="text-xl font-semibold tracking-tight">
                      {activeTitle}
                    </DialogPrimitive.Title>
                  </div>
                  <DialogPrimitive.Description className="sr-only">
                    Einstellungen für {activeTitle}
                  </DialogPrimitive.Description>
                </header>

                <div className="flex flex-col gap-6 pb-8">{children}</div>
              </div>
            </div>
          </div>
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
