import { CheckCircle2Icon, ChevronRightIcon } from "lucide-react"
import Link from "next/link"

import { cn } from "@/lib/utils"

export type Todo = {
  id: string
  label: string
  detail: string
  href: string
  /** Rechts: Betrag oder Anzahl, tabellarisch gesetzt. */
  figure?: string
  tone: "danger" | "warning" | "info" | "neutral"
}

const dot: Record<Todo["tone"], string> = {
  danger: "bg-destructive",
  warning: "bg-muted-foreground",
  info: "bg-primary",
  neutral: "bg-muted-foreground/50",
}

/** „Zu erledigen“: was heute auf die Person wartet, dringendstes zuerst. */
export function TodoList({
  items,
  className,
}: {
  items: Todo[]
  className?: string
}) {
  return (
    <section
      aria-labelledby="todo-heading"
      className={cn("flex flex-col rounded-xl border bg-card", className)}
    >
      <header className="flex items-baseline justify-between gap-3 px-5 pt-4 pb-3">
        <h2 id="todo-heading" className="text-sm font-semibold">
          Zu erledigen
        </h2>
        {items.length > 0 && (
          <span className="text-xs text-muted-foreground tabular-nums">
            {items.length === 1 ? "1 Punkt" : `${items.length} Punkte`}
          </span>
        )}
      </header>
      {items.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-5 pt-6 pb-10 text-center">
          <CheckCircle2Icon
            aria-hidden
            className="size-6 text-foreground dark:text-muted-foreground"
          />
          <p className="text-sm font-medium">Alles erledigt</p>
          <p className="max-w-xs text-xs text-muted-foreground">
            Keine überfälligen Rechnungen, offenen Entwürfe oder fälligen
            Tickets.
          </p>
        </div>
      ) : (
        <ul className="border-t">
          {items.map((item) => (
            <li key={item.id} className="border-b last:border-b-0">
              <Link
                href={item.href}
                className="group flex items-center gap-3 px-5 py-3 transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
              >
                <span
                  aria-hidden
                  className={cn("size-2 shrink-0 rounded-full", dot[item.tone])}
                />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium">
                    {item.label}
                  </span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {item.detail}
                  </span>
                </span>
                {item.figure && (
                  <span
                    className={cn(
                      "shrink-0 text-sm font-medium tabular-nums",
                      item.tone === "danger" && "text-destructive"
                    )}
                  >
                    {item.figure}
                  </span>
                )}
                <ChevronRightIcon
                  aria-hidden
                  className="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-foreground motion-reduce:transition-none"
                />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
