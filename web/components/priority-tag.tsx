import { ChevronDownIcon, ChevronUpIcon, EqualIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"

export const priorities = {
  high: "Hoch",
  medium: "Mittel",
  low: "Niedrig",
} as const

const details = {
  high: { icon: ChevronUpIcon, variant: "destructive" },
  medium: { icon: EqualIcon, variant: "outline" },
  low: { icon: ChevronDownIcon, variant: "secondary" },
} as const

export function PriorityTag({
  priority,
}: {
  priority: keyof typeof priorities
}) {
  const { icon: Icon, variant } = details[priority]
  return (
    <Badge variant={variant}>
      <Icon aria-hidden />
      <span className="sr-only">Priorität </span>
      {priorities[priority]}
    </Badge>
  )
}
