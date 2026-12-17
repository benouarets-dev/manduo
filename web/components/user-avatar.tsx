import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { cn } from "@/lib/utils"

function initials(name: string) {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .map((part) => part[0])
    .join("")
    .slice(0, 2)
    .toUpperCase()
}

/**
 * Profile picture of a user: initials on a quiet grey tile. No external avatar service is
 * asked (no e-mail hashes leave the installation).
 */
export function UserAvatar({
  name,
  size = "default",
  className,
}: {
  name: string
  /** Früher für die Farbe genutzt; bleibt für bestehende Aufrufer. */
  email?: string
  size?: "default" | "sm" | "lg"
  className?: string
}) {
  return (
    <Avatar
      size={size}
      className={cn("rounded-lg after:rounded-lg", className)}
    >
      <AvatarFallback
        className="rounded-lg bg-muted font-medium text-foreground ring-1 ring-border ring-inset"
        aria-hidden
      >
        {initials(name)}
      </AvatarFallback>
    </Avatar>
  )
}
