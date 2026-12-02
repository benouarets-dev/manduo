import { ShoppingCartIcon } from "lucide-react"
import type { ReactNode } from "react"

export function MailCartSummary({
  item,
  detail,
  children,
}: {
  item?: string
  detail?: ReactNode
  children?: ReactNode
}) {
  return (
    <section
      aria-label="Bestellübersicht"
      className="min-w-0 self-start rounded-xl border bg-muted/30 p-4 sm:p-5"
    >
      <h3 className="flex items-center gap-2 text-sm font-semibold">
        <ShoppingCartIcon
          aria-hidden
          className="size-4 text-muted-foreground"
        />
        Bestellübersicht
      </h3>
      {item ? (
        <>
          <div className="mt-4 flex items-start gap-3">
            <span
              aria-label="Menge 1"
              className="grid size-8 shrink-0 place-items-center rounded-md border bg-background text-xs tabular-nums"
            >
              1
            </span>
            <div className="min-w-0">
              <p className="text-sm font-medium break-words">{item}</p>
              {detail && (
                <div className="mt-0.5 text-xs break-words text-muted-foreground">
                  {detail}
                </div>
              )}
            </div>
          </div>
          {children && (
            <div className="mt-4 space-y-3 border-t pt-4">{children}</div>
          )}
        </>
      ) : (
        <p className="mt-3 text-sm text-muted-foreground">
          Dein Warenkorb ist leer.
        </p>
      )}
    </section>
  )
}
