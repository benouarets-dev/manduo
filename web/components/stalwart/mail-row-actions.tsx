"use client"

import { MoreHorizontalIcon } from "lucide-react"
import type { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import type { ComponentProps, RefObject } from "react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

export type MailRowDialogControls = {
  handle: ReturnType<typeof DialogPrimitive.createHandle>
  finalFocus: RefObject<HTMLButtonElement | null>
}

export function MailRowActions({
  label,
  children,
  triggerRef,
}: {
  label: string
  children: React.ReactNode
  triggerRef?: RefObject<HTMLButtonElement | null>
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={`Aktionen für ${label}`}
        render={<Button ref={triggerRef} variant="ghost" size="icon-sm" />}
      >
        <MoreHorizontalIcon aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-max min-w-56"
      >
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function MailRowAction({
  variant,
  ...props
}: Omit<ComponentProps<typeof DropdownMenuItem>, "className">) {
  return (
    <DropdownMenuItem
      {...props}
      variant={variant}
      className="not-data-[variant=destructive]:[&_svg]:text-muted-foreground"
    />
  )
}
