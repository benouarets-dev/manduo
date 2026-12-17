"use client"

import { PanelBottomOpenIcon } from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import { useTyping } from "@/hooks/use-typing"
import { cn } from "@/lib/utils"

const queries = {
  lg: "(max-width: 1023.98px)",
  xl: "(max-width: 1279.98px)",
} as const

function useBelow(breakpoint: keyof typeof queries) {
  const query = queries[breakpoint]
  return React.useSyncExternalStore(
    (onChange) => {
      const mql = window.matchMedia(query)
      mql.addEventListener("change", onChange)
      return () => mql.removeEventListener("change", onChange)
    },
    () => window.matchMedia(query).matches,
    () => false
  )
}

/**
 * Detail-Panel einer Detailseite (Ticket, Projekt, Kunde, Beleg). Ab `breakpoint` steht es wie
 * gewohnt rechts; darunter öffnet eine feste Schaltfläche „Details“ es als Sheet von unten, statt
 * es unter den Verlauf zu hängen. Der Server rendert die breite Fassung und blendet sie schmal per
 * CSS aus, damit beim Laden nichts springt.
 */
export function DetailSheet({
  children,
  title = "Details",
  breakpoint = "xl",
}: {
  children: React.ReactNode
  title?: string
  /** Ab dieser Breite steht das Panel neben dem Inhalt (wie das Raster der Seite). */
  breakpoint?: keyof typeof queries
}) {
  const compact = useBelow(breakpoint)
  const [open, setOpen] = React.useState(false)
  const typing = useTyping()

  if (!compact) {
    return (
      <div
        className={cn(
          "contents",
          breakpoint === "xl" ? "max-xl:hidden" : "max-lg:hidden"
        )}
      >
        {children}
      </div>
    )
  }

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger
        render={
          <Button
            variant="outline"
            className={cn(
              "fixed bottom-(--floating-bottom) left-4 z-30 h-11 rounded-full bg-background px-4 shadow-lg",
              typing && "hidden"
            )}
          />
        }
      >
        <PanelBottomOpenIcon aria-hidden />
        {title}
      </SheetTrigger>
      <SheetContent
        side="bottom"
        className="max-h-[85dvh] gap-3 overflow-y-auto rounded-t-2xl px-4 pt-2 pb-[max(1rem,env(safe-area-inset-bottom))] [&>[data-slot=sheet-close]]:top-2.5"
      >
        {/* Griffleiste; zugleich Platz für das Schließen-Kreuz rechts oben. */}
        <div
          aria-hidden
          className="flex h-7 shrink-0 items-center justify-center"
        >
          <div className="h-1 w-10 rounded-full bg-muted-foreground/25" />
        </div>
        {/* Die Karten im Panel tragen eigene Überschriften; der Titel dient Screenreadern. */}
        <SheetHeader className="sr-only">
          <SheetTitle>{title}</SheetTitle>
        </SheetHeader>
        {children}
      </SheetContent>
    </Sheet>
  )
}
