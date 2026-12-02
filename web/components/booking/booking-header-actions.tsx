"use client"

import { ChevronDownIcon, ExternalLinkIcon } from "lucide-react"

import { EventTypeDialog } from "@/components/booking/event-type-dialog"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLinkItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { Member, OutlookCalendar } from "@/lib/api"

export function BookingHeaderActions({
  tenantSlug,
  writable,
  calendars,
  members,
}: {
  tenantSlug: string
  writable: boolean
  calendars?: OutlookCalendar[]
  members?: Member[]
}) {
  const bookingPage = (
    <a href={`/book/${tenantSlug}`} target="_blank" rel="noreferrer" />
  )
  if (!writable) {
    return (
      <Button variant="outline" nativeButton={false} render={bookingPage}>
        <ExternalLinkIcon aria-hidden />
        Buchungsseite öffnen
      </Button>
    )
  }

  return (
    <ButtonGroup aria-label="Buchungsaktionen">
      <EventTypeDialog
        tenantSlug={tenantSlug}
        calendars={calendars}
        members={members}
      />
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              size="icon"
              aria-label="Weitere Buchungsaktionen"
              className="w-8 border-l! border-primary-foreground/20"
            />
          }
        >
          <ChevronDownIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuLinkItem render={bookingPage}>
            <ExternalLinkIcon aria-hidden className="size-4" />
            Buchungsseite öffnen
          </DropdownMenuLinkItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </ButtonGroup>
  )
}
