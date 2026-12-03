"use client"

import { EllipsisIcon } from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

type RowDialogState = {
  open: string | null
  setOpen: (name: string | null) => void
}

const RowDialogContext = React.createContext<RowDialogState | null>(null)

/**
 * Rahmen einer Tabellenzeile: Dialoge darin (Details, Bearbeiten) öffnen aus dem Zeilenmenü
 * statt über eigene Symbole. So hat jede Zeile nur das „…“-Menü.
 */
export function RowDialogs({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = React.useState<string | null>(null)
  return (
    <RowDialogContext.Provider value={{ open, setOpen }}>
      <div className="flex items-center justify-end">{children}</div>
    </RowDialogContext.Provider>
  )
}

/** Steuerung eines Dialogs aus dem Zeilenmenü; ohne Rahmen null (dann mit eigenem Symbol). */
export function useRowDialog(name: string) {
  const row = React.useContext(RowDialogContext)
  if (!row) return null
  return {
    open: row.open === name,
    onOpenChange: (open: boolean) => row.setOpen(open ? name : null),
  }
}

/** Menüeintrag, der einen Dialog der Zeile öffnet. */
export function RowDialogItem({
  name,
  children,
}: {
  name: string
  children: React.ReactNode
}) {
  const row = React.useContext(RowDialogContext)
  if (!row) return null
  return (
    <DropdownMenuItem
      onClick={() => row.setOpen(name)}
      className="not-data-[variant=destructive]:[&_svg]:text-muted-foreground"
    >
      {children}
    </DropdownMenuItem>
  )
}

/** Zeilenmenü nur mit Dialog-Einträgen, etwa wenn keine weiteren Aktionen erlaubt sind. */
export function RowDialogMenu({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={`Aktionen für ${label}`}
          />
        }
      >
        <EllipsisIcon aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-max min-w-52">
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
