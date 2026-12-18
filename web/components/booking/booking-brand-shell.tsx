import { GlobeIcon } from "lucide-react"
import * as React from "react"

import { BookingLegalFooter } from "@/components/booking/booking-legal-footer"
import { IconTip } from "@/components/icon-tip"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import { contrastForeground, normalizeHex } from "@/lib/brand"

export type BookingBrandInfo = {
  tenantSlug: string
  tenantName: string
  accent?: string | null
  secondary?: string | null
  logoUrl?: string | null
  hasUploadedLogo?: boolean
  logoMime?: string | null
  website?: string | null
}

export function resolveBookingLogoSrc(brand: BookingBrandInfo): string | null {
  if (brand.hasUploadedLogo) {
    return `/book/${encodeURIComponent(brand.tenantSlug)}/logo?v=${encodeURIComponent(brand.logoMime || "1")}`
  }
  const url = (brand.logoUrl ?? "").trim()
  return url || null
}

export function resolveBookingWebsiteHref(
  brand: BookingBrandInfo
): string | null {
  const website = brand.website?.trim()
  if (!website) return null
  return /^https?:\/\//i.test(website) ? website : `https://${website}`
}

export function BookingWebsiteIcon({ href }: { href: string }) {
  return (
    <IconTip label="Website öffnen (neuer Tab)">
      <Button
        variant="outline"
        size="icon-sm"
        nativeButton={false}
        render={<a href={href} target="_blank" rel="noreferrer" />}
      >
        <GlobeIcon aria-hidden />
      </Button>
    </IconTip>
  )
}

function bookingBrandCssVars(brand: BookingBrandInfo): React.CSSProperties {
  const accent = normalizeHex(brand.accent, "#0052CC")
  const secondary = normalizeHex(brand.secondary, "#111827")
  const fg = contrastForeground(accent)
  return {
    "--primary-hover": `color-mix(in oklch, ${accent}, black 10%)`,
    "--primary": accent,
    "--primary-foreground": fg,
    "--ring": accent,
    "--brand-accent": accent,
    "--brand-secondary": secondary,
    "--brand-accent-fg": fg,
  } as React.CSSProperties
}

export function BookingBrandShell({
  brand,
  maxWidthClass = "max-w-6xl",
  children,
}: {
  brand: BookingBrandInfo
  maxWidthClass?: string
  children: React.ReactNode
}) {
  return (
    <div
      style={bookingBrandCssVars(brand)}
      className="flex min-h-dvh flex-col bg-background text-foreground antialiased"
    >
      <div className="fixed top-4 right-4 z-20 rounded-md bg-background">
        <ThemeToggle />
      </div>
      <main
        id="main-content"
        className={`mx-auto my-auto flex w-full min-w-0 ${maxWidthClass} flex-col gap-6 px-4 py-12 sm:px-6`}
      >
        {children}
        <BookingLegalFooter tenantSlug={brand.tenantSlug} />
      </main>
    </div>
  )
}
