"use client"

import { PanelRightIcon, XIcon } from "lucide-react"
import type { ComponentProps, ReactNode } from "react"

import { IconTip } from "@/components/icon-tip"
import { useRowDialog } from "@/components/row-dialogs"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"

export function DetailsSheet({
  name,
  description,
  icon: Icon = PanelRightIcon,
  rowDialog,
  children,
}: {
  name: string
  description: string
  icon?: typeof PanelRightIcon
  rowDialog?: {
    handle: ComponentProps<typeof Sheet>["handle"]
    finalFocus: ComponentProps<typeof SheetContent>["finalFocus"]
  }
  children: ReactNode
}) {
  // Im Zeilenrahmen öffnet das Menü die Details, ein eigenes Symbol entfällt.
  const row = useRowDialog("details")
  return (
    <Sheet
      handle={rowDialog?.handle}
      {...(row && { open: row.open, onOpenChange: row.onOpenChange })}
    >
      {!rowDialog && !row && (
        <IconTip label={`Details für ${name}`}>
          <SheetTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Details für ${name} öffnen`}
              />
            }
          >
            <Icon aria-hidden />
          </SheetTrigger>
        </IconTip>
      )}
      <SheetContent
        finalFocus={rowDialog?.finalFocus}
        side="right"
        showCloseButton={false}
        className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-md"
      >
        <SheetHeader className="border-b px-6 pt-5 pr-14 pb-4">
          <SheetTitle className="wrap-anywhere">{name}</SheetTitle>
          <SheetDescription>{description}</SheetDescription>
        </SheetHeader>
        <SheetClose
          aria-label={`${description} schließen`}
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="absolute top-4 right-4"
            />
          }
        >
          <XIcon aria-hidden />
        </SheetClose>
        <div className="min-h-0 flex-1 space-y-6 overflow-y-auto px-6 py-5">
          {children}
        </div>
      </SheetContent>
    </Sheet>
  )
}

export function DetailFields({
  title,
  fields,
}: {
  title: string
  fields: [string, ReactNode][]
}) {
  return (
    <section className="space-y-2">
      <h3 className="font-medium">{title}</h3>
      <dl className="divide-y rounded-lg border bg-card">
        {fields.map(([label, value]) => (
          <div
            key={label}
            className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-3 py-2.5"
          >
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 font-medium wrap-anywhere tabular-nums">
              {value}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
