import { OptionSelect as Select } from "@/components/ui/option-select"
import { cn } from "@/lib/utils"

/** Full-width option select for forms and filters. */
export function OptionSelect({
  className,
  ...props
}: React.ComponentProps<typeof Select>) {
  return <Select className={cn("w-full", className)} {...props} />
}
