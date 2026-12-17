import Link from "next/link"

import { ManduoLogo } from "@/components/manduo-brand"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

const links = [
  { href: "/register", label: "Registrieren", secondary: false },
  { href: "/status", label: "Status", secondary: false },
  { href: "/help", label: "Hilfe", secondary: true },
  { href: "/legal", label: "Rechtliches", secondary: true },
]

/** Kopfzeile der öffentlichen Seiten (Status, Registrierung, Hilfe, Rechtliches). */
export function PublicHeader({
  current,
  width = "max-w-4xl",
  signIn = false,
}: {
  /** Die eigene Seite erscheint nicht als Link. */
  current: string
  width?: "max-w-4xl" | "max-w-5xl"
  /** „Anmelden“ für Besucher, die schon einen Zugang haben. */
  signIn?: boolean
}) {
  return (
    <header className="border-b bg-card">
      <div
        className={cn(
          "mx-auto flex items-center justify-between gap-4 px-4 py-3 sm:px-6 sm:py-4",
          width
        )}
      >
        <Link href="/" aria-label="Manduo Startseite" className="shrink-0">
          <ManduoLogo className="h-5 w-auto sm:h-6" />
        </Link>
        <nav
          aria-label="Öffentliche Navigation"
          className="flex min-w-0 items-center gap-3 text-sm sm:gap-4"
        >
          {links
            .filter((link) => link.href !== current)
            .map((link) => (
              <Link
                key={link.href}
                href={link.href}
                className={cn(
                  "inline-flex min-h-6 items-center whitespace-nowrap text-muted-foreground transition-colors hover:text-foreground",
                  // Am Handy ist oben kein Platz; Hilfe und Rechtliches stehen dort im Fuß.
                  link.secondary && "max-sm:hidden"
                )}
              >
                {link.label}
              </Link>
            ))}
          {signIn && (
            <Button
              variant="outline"
              size="sm"
              nativeButton={false}
              render={<Link href="/overview" />}
            >
              Anmelden
            </Button>
          )}
        </nav>
      </div>
    </header>
  )
}

/** Fußzeile der öffentlichen Seiten am Handy mit den Links, die oben keinen Platz haben. */
export function PublicFooter({ current }: { current: string }) {
  return (
    <footer className="mx-auto flex max-w-5xl items-center justify-center gap-4 px-4 pt-4 pb-10 text-sm text-muted-foreground sm:hidden">
      {links
        .filter((link) => link.secondary && link.href !== current)
        .map((link) => (
          <Link
            key={link.href}
            href={link.href}
            className="inline-flex min-h-6 items-center transition-colors hover:text-foreground"
          >
            {link.label}
          </Link>
        ))}
    </footer>
  )
}
