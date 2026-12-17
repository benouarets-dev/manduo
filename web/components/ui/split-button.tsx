"use client"

import { ChevronDownIcon } from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"

/**
 * Hauptaktion mit Menü für verwandte Aktionen: links der Knopf, rechts der Pfeil zum Menü. Regel in
 * Manduo: je Bereich höchstens eine sichtbare Hauptaktion; weitere Aktionen gehören in dieses Menü
 * oder in eine ButtonGroup.
 */
export function SplitButton({
  children,
  menu,
  label,
  variant = "default",
  menuLabel = "Weitere Aktionen",
  menuClassName,
}: {
  /** Die Hauptaktion, meist ein <Button> oder ein Button mit render={<Link/>}. */
  children: React.ReactElement
  /** Inhalt des Menüs: DropdownMenuItem, -Group, -Separator. */
  menu: React.ReactNode
  /** Name der Gruppe für Screenreader. */
  label: string
  variant?: "default" | "outline"
  menuLabel?: string
  menuClassName?: string
}) {
  return (
    <ButtonGroup aria-label={label}>
      {children}
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant={variant}
              size="icon"
              aria-label={menuLabel}
              className={cn(
                "w-8",
                variant === "default" &&
                  "border-l! border-primary-foreground/20"
              )}
            />
          }
        >
          <ChevronDownIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className={cn("w-60", menuClassName)}>
          {menu}
        </DropdownMenuContent>
      </DropdownMenu>
    </ButtonGroup>
  )
}
