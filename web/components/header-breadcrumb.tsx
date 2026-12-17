"use client"

import Link from "next/link"
import { usePathname, useSearchParams } from "next/navigation"
import { createContext, useContext, useEffect, useState } from "react"

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb"
import {
  isActive,
  overviewPlace,
  navigationLinks,
  sectionsFor,
  staffWorkspace,
  workspaceHref,
  type Area,
} from "@/lib/navigation"

type BreadcrumbDetail = { href: string; label: string }

const BreadcrumbDetailContext = createContext<{
  detail: BreadcrumbDetail | null
  setDetail: React.Dispatch<React.SetStateAction<BreadcrumbDetail | null>>
} | null>(null)

export function HeaderBreadcrumbProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const [detail, setDetail] = useState<BreadcrumbDetail | null>(null)
  return (
    <BreadcrumbDetailContext.Provider value={{ detail, setDetail }}>
      {children}
    </BreadcrumbDetailContext.Provider>
  )
}

export function HeaderBreadcrumbDetail({ href, label }: BreadcrumbDetail) {
  const setDetail = useContext(BreadcrumbDetailContext)?.setDetail

  useEffect(() => {
    const detail = { href, label }
    setDetail?.(detail)
    return () => setDetail?.((current) => (current === detail ? null : current))
  }, [href, label, setDetail])

  return null
}

/** Bereich › Seite, aus der URL abgeleitet und passend zur Seitenleiste. */
export function HeaderBreadcrumb({
  area,
  managed,
  hasBrandKit,
  canShop,
  hiddenPages,
}: {
  area: Area
  managed: boolean
  hasBrandKit?: boolean
  canShop?: boolean
  hiddenPages?: string[]
}) {
  const pathname = usePathname()
  const detail = useContext(BreadcrumbDetailContext)?.detail
  const detailLabel = detail?.href === pathname ? detail.label : null
  const params = useSearchParams()
  const workspace =
    area === "staff" ? staffWorkspace(pathname, params.get("area")) : undefined
  // Der genaueste Eintrag gewinnt (z. B. /documents/brand-kit vor /documents).
  const sections = sectionsFor(
    area,
    managed,
    workspace,
    hasBrandKit,
    canShop,
    hiddenPages
  )
  const place =
    navigationLinks(sections)
      .filter((item) => isActive(pathname, item.href))
      .sort((a, b) => b.href.length - a.href.length)[0] ??
    overviewPlace(sections, pathname)
  if (!place) return null
  return (
    <Breadcrumb className="min-w-0">
      <BreadcrumbList className="flex-nowrap">
        {place.section && place.section !== place.label && (
          <>
            <BreadcrumbItem className="hidden shrink-0 md:inline-flex">
              {place.section}
            </BreadcrumbItem>
            <BreadcrumbSeparator className="hidden md:block" />
          </>
        )}
        <BreadcrumbItem className={detailLabel ? "shrink-0" : "min-w-0"}>
          {pathname === place.href ? (
            <BreadcrumbPage className="truncate">{place.label}</BreadcrumbPage>
          ) : (
            <BreadcrumbLink
              className="truncate"
              render={<Link href={workspaceHref(place.href, workspace)} />}
            >
              {place.label}
            </BreadcrumbLink>
          )}
        </BreadcrumbItem>
        {detailLabel && (
          <>
            <BreadcrumbSeparator className="shrink-0" />
            <BreadcrumbItem className="min-w-0">
              <BreadcrumbPage className="truncate" title={detailLabel}>
                {detailLabel}
              </BreadcrumbPage>
            </BreadcrumbItem>
          </>
        )}
      </BreadcrumbList>
    </Breadcrumb>
  )
}
