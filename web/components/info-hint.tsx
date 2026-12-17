"use client"

import { InfoIcon } from "lucide-react"
import * as React from "react"

import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

/**
 * Dezenter (i)-Hinweis-Button:
 * - Kurze Texte erscheinen direkt beim Überfahren als Tooltip und öffnen beim Klick einen Dialog.
 * - Längere oder strukturierte Hinweise zeigen im Tooltip „Hinweis anzeigen“ und öffnen beim Klick den Dialog.
 */
export function InfoHint({
  content,
  title = "Hinweis",
  label,
  className,
}: {
  content: React.ReactNode
  title?: string
  label?: string
  className?: string
}) {
  const [open, setOpen] = React.useState(false)
  if (!content) return null

  const isPlainText = typeof content === "string"
  const shortTooltip =
    isPlainText && content.trim().length <= 150
      ? content.trim()
      : `${title} – Details anzeigen`

  const ariaLabel = label ?? `Info zu ${title}`

  return (
    <>
      <Tooltip>
        <TooltipTrigger
          render={
            <button
              type="button"
              aria-label={ariaLabel}
              onClick={(e) => {
                e.preventDefault()
                e.stopPropagation()
                setOpen(true)
              }}
              className={cn(
                "-m-0.5 inline-flex size-6 shrink-0 items-center justify-center rounded-full text-muted-foreground/70 transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none",
                className
              )}
            />
          }
        >
          <InfoIcon aria-hidden className="size-3.5" />
        </TooltipTrigger>
        <TooltipContent className="max-w-xs text-pretty leading-relaxed">
          {shortTooltip}
        </TooltipContent>
      </Tooltip>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-base">
              <InfoIcon aria-hidden className="size-4 text-primary" />
              {title}
            </DialogTitle>
          </DialogHeader>
          <div className="text-sm leading-relaxed text-muted-foreground">
            {content}
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
