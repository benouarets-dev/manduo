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
}: {
  area: Area
  managed: boolean
  hasBrandKit?: boolean
  canShop?: boolean
}) {
  const pathname = usePathname()
  const detail = useContext(BreadcrumbDetailContext)?.detail
  const detailLabel = detail?.href === pathname ? detail.label : null
  const params = useSearchParams()
  const workspace =
    area === "staff"
      ? staffWorkspace(pathname, params.get("area"))
      : undefined
  const place = navigationLinks(
    sectionsFor(area, managed, workspace, hasBrandKit, canShop)
  ).find((item) => isActive(pathname, item.href))
  if (!place) return null
  return (
    <Breadcrumb className={detailLabel ? "min-w-0" : undefined}>
      <BreadcrumbList className={detailLabel ? "flex-nowrap" : undefined}>
        {place.section && (
          <>
            <BreadcrumbItem className="hidden shrink-0 md:inline-flex">
              {place.section}
            </BreadcrumbItem>
            <BreadcrumbSeparator className="hidden md:block" />
          </>
        )}
        <BreadcrumbItem className="shrink-0">
          {pathname === place.href ? (
            <BreadcrumbPage>{place.label}</BreadcrumbPage>
          ) : (
            <BreadcrumbLink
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
