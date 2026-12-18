import { cn } from "@/lib/utils"

/**
 * Aktionen einer Listenzeile, die erst beim Überfahren erscheinen.
 * Die Zeile braucht die Klasse `group/row`. Sichtbar wird der Bereich
 * beim Überfahren der Zeile (Maus), sobald ein Knopf darin den Fokus hat
 * (Tastatur, WCAG 2.1.1) und auf Touch-Geräten immer, weil es dort kein
 * Überfahren gibt.
 */
export function RowActions({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="row-actions"
      className={cn(
        "flex shrink-0 items-center opacity-0 transition-opacity group-hover/row:opacity-100 focus-within:opacity-100 pointer-coarse:opacity-100",
        className
      )}
      {...props}
    />
  )
}
