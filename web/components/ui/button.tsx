"use client"

import { Button as ButtonPrimitive } from "@base-ui/react/button"
import { buttonVariants as kumoButtonVariants } from "@cloudflare/kumo/components/button"
import { cn } from "cn"

/**
 * Button in Kumo's style (Cloudflare's design system): Kumo's own variant classes on the Base UI
 * button, so `render` (links, dialog triggers) keeps working. The shadcn variant names stay.
 */
type Variant =
  "default" | "outline" | "secondary" | "ghost" | "destructive" | "link"
type Size =
  "default" | "xs" | "sm" | "lg" | "icon" | "icon-xs" | "icon-sm" | "icon-lg"

const VARIANTS = {
  default: "primary",
  outline: "outline",
  secondary: "secondary",
  ghost: "ghost",
  destructive: "destructive",
} as const

const SIZES = {
  default: "base",
  xs: "xs",
  sm: "sm",
  lg: "lg",
  icon: "base",
  "icon-xs": "xs",
  "icon-sm": "sm",
  "icon-lg": "lg",
} as const

// Kumo's Button sets these variables inline (with a gradient layer); same colour mixes here.
const EMPHASIS: Partial<Record<Variant, string>> = {
  default:
    "[--kumo-button-emphasis-bg:color-mix(in_oklch,var(--color-kumo-brand),white_30%)] [--kumo-button-emphasis-ring:color-mix(in_oklch,var(--color-kumo-brand),black_10%)] bg-linear-to-b from-[color-mix(in_oklch,var(--color-kumo-brand),white_15%)] to-(--color-kumo-brand) hover:from-(--kumo-button-emphasis-bg)",
  destructive:
    "[--kumo-button-emphasis-bg:color-mix(in_oklch,var(--color-kumo-danger),white_30%)] [--kumo-button-emphasis-ring:color-mix(in_oklch,var(--color-kumo-danger),black_10%)] bg-linear-to-b from-[color-mix(in_oklch,var(--color-kumo-danger),white_15%)] to-(--color-kumo-danger) hover:from-(--kumo-button-emphasis-bg)",
}

function buttonVariants({
  variant = "default",
  size = "default",
  className,
}: { variant?: Variant | null; size?: Size | null; className?: string } = {}) {
  const v = variant ?? "default"
  const s = size ?? "default"
  if (v === "link") {
    return cn(
      "inline-flex items-center gap-1.5 text-sm font-medium text-kumo-link underline-offset-4 hover:underline",
      className
    )
  }
  return cn(
    kumoButtonVariants({
      variant: VARIANTS[v],
      size: SIZES[s],
      shape: s.startsWith("icon") ? "square" : "base",
    }),
    EMPHASIS[v],
    "cursor-pointer disabled:cursor-not-allowed [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
    className
  )
}

function Button({
  className,
  variant = "default",
  size = "default",
  ...props
}: Omit<ButtonPrimitive.Props, "className"> & {
  className?: string
  variant?: Variant | null
  size?: Size | null
}) {
  return (
    <ButtonPrimitive
      data-slot="button"
      className={buttonVariants({ variant, size, className })}
      {...props}
    />
  )
}

export { Button, buttonVariants }
