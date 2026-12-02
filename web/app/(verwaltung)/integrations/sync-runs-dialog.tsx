"use client"

import { HistoryIcon } from "lucide-react"
import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"

export function SyncRunsDialog({
  total,
  children,
}: {
  total: number
  children: ReactNode
}) {
  return (
    <Dialog>
      <DialogTrigger
        render={<Button type="button" variant="outline" size="sm" />}
      >
        <HistoryIcon /> Verlauf{total > 0 ? ` (${total})` : ""}
      </DialogTrigger>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>Synchronisationsverlauf</DialogTitle>
          <DialogDescription>
            Protokoll der bisherigen sevDesk-Synchronisationsläufe.
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">{children}</div>
      </DialogContent>
    </Dialog>
  )
}
