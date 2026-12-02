import { mergeProps } from "@base-ui/react/merge-props"
import { useRender } from "@base-ui/react/use-render"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"

// Kumo's badge (Cloudflare's design system): its base and variant classes, shadcn variant names.
const badgeVariants = cva(
  "inline-flex w-fit flex-none shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-xs/4 font-medium whitespace-nowrap [&>svg]:pointer-events-none [&>svg]:size-3!",
  {
    variants: {
      variant: {
        default: "bg-kumo-info-tint text-kumo-info",
        secondary: "bg-kumo-fill text-kumo-badge-neutral-subtle",
        destructive: "bg-kumo-danger-tint text-kumo-danger",
        outline: "border border-kumo-fill bg-kumo-base text-kumo-default",
        ghost: "text-kumo-default hover:bg-kumo-tint",
        link: "text-kumo-link underline-offset-4 hover:underline",
        success: "bg-kumo-success-tint text-kumo-success",
        warning: "bg-kumo-warning-tint text-kumo-warning",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  }
)

function Badge({
  className,
  variant = "default",
  render,
  ...props
}: useRender.ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return useRender({
    defaultTagName: "span",
    props: mergeProps<"span">(
      {
        className: cn(badgeVariants({ variant }), className),
      },
      props
    ),
    render,
    state: {
      slot: "badge",
      variant,
    },
  })
}

export { Badge, badgeVariants }
