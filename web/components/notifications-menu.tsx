"use client"

import {
  BellIcon,
  CheckCheckIcon,
  CheckIcon,
  Settings2Icon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  deleteAllNotifications,
  deleteNotification,
  markAllNotificationsRead,
  markNotificationRead,
  type NotificationItem,
} from "./notification-actions"
import { NotificationPreferencesDialog } from "./notification-preferences"
import { IconTip } from "@/components/icon-tip"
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

/**
 * Icon-Aktion als Menüeintrag: So bekommt sie beim Öffnen keinen Fokus (base-ui fokussiert sonst
 * den ersten Knopf im Popup) und bleibt per Pfeiltasten erreichbar.
 */
function IconAction({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string
  disabled?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <IconTip label={label}>
      <DropdownMenuItem
        closeOnClick={false}
        disabled={disabled}
        onClick={onClick}
        className="size-6 justify-center p-0 text-muted-foreground data-highlighted:text-foreground"
      >
        {children}
      </DropdownMenuItem>
    </IconTip>
  )
}

export function NotificationsMenu({
  items,
  unread,
}: {
  items: NotificationItem[]
  unread: number
}) {
  const router = useRouter()
  const [pending, start] = React.useTransition()
  // Sofort sichtbar, bis router.refresh() die Liste vom Server neu liefert.
  const [read, setRead] = React.useState<Set<string>>(() => new Set())
  const [removed, setRemoved] = React.useState<Set<string>>(() => new Set())
  const [settingsOpen, setSettingsOpen] = React.useState(false)

  const visible = items.filter((item) => !removed.has(item.id))
  const isRead = (item: NotificationItem) =>
    Boolean(item.readAt) || read.has(item.id)
  const unreadCount = Math.max(
    0,
    unread -
      items.filter(
        (item) => !item.readAt && (read.has(item.id) || removed.has(item.id))
      ).length
  )

  function run(action: () => Promise<unknown>, apply: () => void) {
    apply()
    start(async () => {
      await action()
      router.refresh()
    })
  }

  const add = (set: Set<string>, ids: string[]) => new Set([...set, ...ids])

  // Löschen erst nach Ablauf des Hinweises; „Rückgängig“ holt die Einträge zurück.
  function remove(ids: string[], commit: () => Promise<unknown>) {
    setRemoved((set) => add(set, ids))
    let undone = false
    const finish = () => {
      if (undone) return
      undone = true
      run(commit, () => {})
    }
    toast(
      ids.length === 1
        ? "Benachrichtigung gelöscht."
        : `${ids.length} Benachrichtigungen gelöscht.`,
      {
        duration: 5000,
        action: {
          label: "Rückgängig",
          onClick: () => {
            undone = true
            setRemoved(
              (set) => new Set([...set].filter((id) => !ids.includes(id)))
            )
          },
        },
        onAutoClose: finish,
        onDismiss: finish,
      }
    )
  }

  // Neue Benachrichtigungen kommen live: Der Server meldet „changed“, die Liste lädt neu.
  React.useEffect(() => {
    const source = new EventSource("/api/notifications/events")
    source.onmessage = () => router.refresh()
    return () => source.close()
  }, [router])

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={
                unreadCount > 0
                  ? `${unreadCount} ungelesene Benachrichtigungen`
                  : "Benachrichtigungen"
              }
              className="relative"
            />
          }
        >
          <BellIcon aria-hidden className="size-4" />
          {unreadCount > 0 && (
            <span className="absolute -top-0.5 -right-0.5 flex size-4 items-center justify-center rounded-full bg-primary text-[10px] font-semibold text-primary-foreground tabular-nums">
              {unreadCount > 9 ? "9+" : unreadCount}
            </span>
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-80">
          <DropdownMenuGroup>
            <div className="flex items-center justify-between gap-2 py-1 pr-1 pl-2">
              <DropdownMenuLabel className="p-0">
                Benachrichtigungen
              </DropdownMenuLabel>
              <div className="flex items-center">
                {visible.length > 0 && (
                  <>
                    <IconAction
                      label="Alle als gelesen markieren"
                      disabled={pending || unreadCount === 0}
                      onClick={() =>
                        run(markAllNotificationsRead, () =>
                          setRead((set) =>
                            add(
                              set,
                              items.map((item) => item.id)
                            )
                          )
                        )
                      }
                    >
                      <CheckCheckIcon aria-hidden />
                    </IconAction>
                    <IconAction
                      label="Alle löschen"
                      disabled={pending}
                      onClick={() =>
                        remove(
                          visible.map((item) => item.id),
                          deleteAllNotifications
                        )
                      }
                    >
                      <Trash2Icon aria-hidden />
                    </IconAction>
                  </>
                )}
                <IconAction
                  label="Einstellungen"
                  onClick={() => setSettingsOpen(true)}
                >
                  <Settings2Icon aria-hidden />
                </IconAction>
              </div>
            </div>
            <DropdownMenuSeparator />
            {visible.length === 0 ? (
              <p className="px-3 py-6 text-center text-xs text-muted-foreground">
                Keine Benachrichtigungen.
              </p>
            ) : (
              <div className="max-h-80 overflow-y-auto">
                {visible.slice(0, 15).map((item) => (
                  <div key={item.id} className="group/notification relative">
                    <DropdownMenuItem
                      render={item.href ? <Link href={item.href} /> : undefined}
                      className="flex flex-col items-start gap-0.5 py-2"
                    >
                      <span className="flex w-full items-center justify-between gap-2 pr-12 text-sm font-medium">
                        <span className="truncate">{item.title}</span>
                        {!isRead(item) && (
                          <span
                            aria-hidden
                            className="size-2 shrink-0 rounded-full bg-primary group-focus-within/notification:opacity-0 group-hover/notification:opacity-0"
                          />
                        )}
                      </span>
                      {item.body && (
                        <span className="w-full truncate text-xs text-muted-foreground">
                          {item.body}
                        </span>
                      )}
                      <span className="text-xs text-muted-foreground tabular-nums">
                        {formatDateTime(item.createdAt)}
                      </span>
                    </DropdownMenuItem>
                    <div className="absolute top-1.5 right-1.5 flex opacity-0 group-focus-within/notification:opacity-100 group-hover/notification:opacity-100 pointer-coarse:opacity-100">
                      {!isRead(item) && (
                        <IconAction
                          label="Als gelesen markieren"
                          onClick={() =>
                            run(
                              () => markNotificationRead(item.id),
                              () => setRead((set) => add(set, [item.id]))
                            )
                          }
                        >
                          <CheckIcon aria-hidden />
                        </IconAction>
                      )}
                      <IconAction
                        label="Löschen"
                        onClick={() =>
                          remove([item.id], () => deleteNotification(item.id))
                        }
                      >
                        <Trash2Icon aria-hidden />
                      </IconAction>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <NotificationPreferencesDialog
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
      />
    </>
  )
}
