import { mergeProps } from "@base-ui/react/merge-props"
import { useRender } from "@base-ui/react/use-render"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"

// Kennzeichen für Status und Zählwerte: getönte Fläche, Text in der Zustandsfarbe.
const badgeVariants = cva(
  "inline-flex w-fit flex-none shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-xs/4 font-medium whitespace-nowrap [&>svg]:pointer-events-none [&>svg]:size-3!",
  {
    variants: {
      variant: {
        default: "bg-info-tint text-info",
        secondary: "bg-accent text-muted-foreground",
        destructive: "bg-destructive-tint text-destructive",
        outline: "border border-input bg-background text-foreground",
        ghost: "text-foreground hover:bg-accent",
        link: "text-link underline-offset-4 hover:underline",
        success: "bg-success-tint text-success",
        warning: "bg-warning-tint text-warning",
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
