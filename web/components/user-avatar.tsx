import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { cn } from "@/lib/utils"

/** Background colours of the initials; picked by a hash of the e-mail address. */
const COLORS = [
  "bg-sky-600",
  "bg-violet-600",
  "bg-emerald-600",
  "bg-amber-600",
  "bg-rose-600",
  "bg-indigo-600",
  "bg-teal-600",
  "bg-fuchsia-600",
]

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
 * Profile picture of a user: initials on a colour of their own. No external avatar service is
 * asked (no e-mail hashes leave the installation).
 */
export function UserAvatar({
  name,
  email,
  size = "default",
  className,
}: {
  name: string
  email: string
  size?: "default" | "sm" | "lg"
  className?: string
}) {
  let hash = 0
  for (const c of email.toLowerCase()) hash = (hash * 31 + c.charCodeAt(0)) | 0
  const color = COLORS[Math.abs(hash) % COLORS.length]
  return (
    <Avatar
      size={size}
      className={cn("rounded-lg after:rounded-lg", className)}
    >
      <AvatarFallback
        className={cn("rounded-lg font-medium text-white", color)}
        aria-hidden
      >
        {initials(name)}
      </AvatarFallback>
    </Avatar>
  )
}
