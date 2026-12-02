import { DownloadIcon, EllipsisIcon, EyeIcon } from "lucide-react"
import Link from "next/link"
import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLinkItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

export function DocumentRowActions({
  href,
  pdf,
  label,
  children,
}: {
  href: string
  pdf?: string
  label: string
  children?: ReactNode
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Aktionen für ${label}`}
          />
        }
      >
        <EllipsisIcon aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuLinkItem render={<Link href={href} />}>
          <EyeIcon aria-hidden /> Details öffnen
        </DropdownMenuLinkItem>
        {pdf && (
          <DropdownMenuLinkItem render={<a href={pdf} download />}>
            <DownloadIcon aria-hidden /> PDF herunterladen
          </DropdownMenuLinkItem>
        )}
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
