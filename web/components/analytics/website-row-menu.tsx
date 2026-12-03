"use client"

import {
  ActivityIcon,
  BarChart3Icon,
  CookieIcon,
  EllipsisIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { deleteAnalyticsSite } from "@/components/analytics/actions"
import { MonitorDialog } from "@/components/analytics/website-monitor"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { WebsiteMonitor } from "@/lib/api"

/** Zeilenmenü einer Website: Analytics, Cookie-Banner, Überwachung und Löschen. */
export function WebsiteRowMenu({
  id,
  name,
  canDelete,
  monitor,
}: {
  id: string
  name: string
  canDelete: boolean
  monitor?: WebsiteMonitor
}) {
  const router = useRouter()
  const [confirm, setConfirm] = React.useState(false)
  const [monitorOpen, setMonitorOpen] = React.useState(false)
  const [pending, start] = React.useTransition()
  const site = encodeURIComponent(id)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${name}`}
              disabled={pending}
            />
          }
        >
          <EllipsisIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-52">
          <DropdownMenuLinkItem
            render={<Link href={`/websites/${site}/analytics`} />}
          >
            <BarChart3Icon aria-hidden /> Analytics öffnen
          </DropdownMenuLinkItem>
          <DropdownMenuLinkItem
            render={<Link href={`/websites/${site}/cookies`} />}
          >
            <CookieIcon aria-hidden /> Cookie-Banner
          </DropdownMenuLinkItem>
          {canDelete && (
            <DropdownMenuItem onClick={() => setMonitorOpen(true)}>
              <ActivityIcon aria-hidden /> Überwachung und Bericht
            </DropdownMenuItem>
          )}
          {canDelete && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setConfirm(true)}
              >
                <Trash2Icon aria-hidden /> Löschen
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {monitorOpen && (
        <MonitorDialog
          siteId={id}
          name={name}
          monitor={monitor}
          open={monitorOpen}
          onOpenChange={setMonitorOpen}
        />
      )}
      <AlertDialog open={confirm} onOpenChange={setConfirm}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>„{name}“ löschen?</AlertDialogTitle>
            <AlertDialogDescription>
              Die Website wird mit allen Analytics-Events, Consents und Session
              Replays gelöscht.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() =>
                start(async () => {
                  const state = await deleteAnalyticsSite(id)
                  if (state.error) {
                    toast.error(state.error)
                    return
                  }
                  toast.success("Website gelöscht.")
                  router.refresh()
                })
              }
            >
              Löschen
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
