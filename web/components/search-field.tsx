import { SearchIcon } from "lucide-react"
import type { ComponentProps } from "react"

import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"

export function SearchField({
  className,
  placeholder,
  ...props
}: Omit<ComponentProps<typeof Input>, "type">) {
  return (
    <div className={cn("relative min-w-0 flex-1", className)}>
      <SearchIcon
        aria-hidden
        className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <Input
        type="search"
        placeholder={placeholder}
        aria-label={placeholder}
        className="w-full pl-9"
        {...props}
      />
    </div>
  )
}
