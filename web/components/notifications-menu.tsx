"use client"

import { BellIcon, CheckCheckIcon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"

import {
  markAllNotificationsRead,
  type NotificationItem,
} from "./notification-actions"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { formatDateTime } from "@/lib/dates"

export function NotificationsMenu({
  items,
  unread,
}: {
  items: NotificationItem[]
  unread: number
}) {
  const router = useRouter()
  const [pending, start] = React.useTransition()

  function readAll() {
    start(async () => {
      await markAllNotificationsRead()
      router.refresh()
    })
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={
              unread > 0
                ? `${unread} ungelesene Benachrichtigungen`
                : "Benachrichtigungen"
            }
            className="relative"
          />
        }
      >
        <BellIcon aria-hidden className="size-4" />
        {unread > 0 && (
          <span className="absolute -top-0.5 -right-0.5 flex size-4 items-center justify-center rounded-full bg-kumo-brand text-[10px] font-semibold text-white tabular-nums">
            {unread > 9 ? "9+" : unread}
          </span>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80">
        <DropdownMenuGroup>
          <div className="flex items-center justify-between px-2 py-1.5">
            <DropdownMenuLabel className="p-0">
              Benachrichtigungen
            </DropdownMenuLabel>
            {unread > 0 && (
              <button
                type="button"
                disabled={pending}
                onClick={readAll}
                className="inline-flex cursor-pointer items-center gap-1 text-xs text-kumo-link hover:underline disabled:opacity-50"
              >
                <CheckCheckIcon aria-hidden className="size-3.5" />
                Alle gelesen
              </button>
            )}
          </div>
          <DropdownMenuSeparator />
          {items.length === 0 ? (
            <p className="px-3 py-6 text-center text-xs text-muted-foreground">
              Keine Benachrichtigungen.
            </p>
          ) : (
            <div className="max-h-80 overflow-y-auto">
              {items.slice(0, 15).map((item) => (
                <DropdownMenuItem
                  key={item.id}
                  render={item.href ? <Link href={item.href} /> : undefined}
                  className="flex flex-col items-start gap-0.5 py-2"
                >
                  <span className="flex w-full items-center justify-between gap-2 text-sm font-medium">
                    <span className="truncate">{item.title}</span>
                    {!item.readAt && (
                      <span
                        aria-hidden
                        className="size-2 shrink-0 rounded-full bg-kumo-brand"
                      />
                    )}
                  </span>
                  {item.body && (
                    <span className="line-clamp-2 text-xs text-muted-foreground">
                      {item.body}
                    </span>
                  )}
                  <span className="text-[11px] text-muted-foreground tabular-nums">
                    {formatDateTime(item.createdAt)}
                  </span>
                </DropdownMenuItem>
              ))}
            </div>
          )}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
