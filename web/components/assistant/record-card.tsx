"use client"

import { ArrowRightIcon } from "lucide-react"
import Link from "next/link"
import { usePathname, useRouter } from "next/navigation"
import { useState, useTransition } from "react"
import { toast } from "sonner"

import { deleteQuoteDraft } from "@/components/sales/actions"
import { cn } from "cn"

/** Kurzfassung eines Entwurfs, wie der Worker sie ins Protokoll schreibt (assistant/record.go). */
export type DraftRecord = {
  type: "invoice" | "quote"
  id: string
  title: string
  number?: string
  customer?: string
  status?: string
  version?: number
  items: { name: string; quantity: string; unit?: string; netCents: number }[]
  more?: number
  netCents: number
  grossCents: number
}

export type Change = { label: string; before?: string; after?: string }

export function asRecord(value: unknown): DraftRecord | null {
  if (!value || typeof value !== "object") return null
  const r = value as Partial<DraftRecord>
  if (
    (r.type !== "invoice" && r.type !== "quote") ||
    typeof r.id !== "string" ||
    !Array.isArray(r.items)
  ) {
    return null
  }
  return r as DraftRecord
}

export function asChanges(value: unknown): Change[] {
  if (!Array.isArray(value)) return []
  return value.filter(
    (c): c is Change =>
      !!c && typeof c === "object" && typeof (c as Change).label === "string"
  )
}

const money = new Intl.NumberFormat("de-DE", {
  style: "currency",
  currency: "EUR",
})
const euro = (cents: number) => money.format(cents / 100)

const typeLabel = { invoice: "Rechnungsentwurf", quote: "Angebotsentwurf" }
const base = { invoice: "/invoices/", quote: "/quotes/" }

/** Ergebniskarte: was der Assistent angelegt hat, mit Summen und den nächsten Schritten. */
export function RecordCard({ record }: { record: DraftRecord }) {
  const pathname = usePathname()
  const router = useRouter()
  const href = base[record.type] + record.id
  const [confirming, setConfirming] = useState(false)
  const [discarded, setDiscarded] = useState(false)
  const [pending, startTransition] = useTransition()
  // Rechnungsentwürfe haben keinen Löschweg; Angebotsentwürfe schon.
  const canDiscard =
    record.type === "quote" &&
    record.status === "draft" &&
    typeof record.version === "number"

  function discard() {
    startTransition(async () => {
      const result = await deleteQuoteDraft(
        record.id,
        record.version ?? 0,
        false
      )
      if (result.ok) {
        setDiscarded(true)
        toast.success("Angebotsentwurf verworfen.")
        // Wer gerade auf dem Entwurf steht, landet in der Liste.
        if (pathname === href) router.push("/quotes")
      } else {
        setConfirming(false)
        toast.error(
          result.error ??
            "Verwerfen hat nicht funktioniert. Der Entwurf wurde inzwischen geändert – bitte auf der Seite löschen."
        )
      }
    })
  }

  return (
    <section
      className={cn(
        "mt-2 overflow-hidden rounded-xl border bg-card text-[13px] shadow-xs motion-safe:animate-in motion-safe:fade-in",
        discarded && "opacity-60"
      )}
    >
      <header className="space-y-0.5 px-3.5 pt-3 pb-2">
        <p className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
          {typeLabel[record.type]}
          {record.number ? ` · ${record.number}` : ""}
        </p>
        <p className={cn("font-medium", discarded && "line-through")}>
          {record.title || "Ohne Titel"}
        </p>
        {record.customer && (
          <p className="text-muted-foreground">{record.customer}</p>
        )}
      </header>
      {record.items.length > 0 && (
        <ul className="divide-y border-y px-3.5">
          {record.items.map((item, i) => (
            <li key={i} className="flex items-baseline gap-3 py-1.5">
              <span className="min-w-0 flex-1 truncate" title={item.name}>
                {item.name}
              </span>
              <span className="shrink-0 text-muted-foreground tabular-nums">
                {item.quantity}
                {item.unit ? ` ${item.unit}` : ""}
              </span>
              <span className="w-20 shrink-0 text-right tabular-nums">
                {euro(item.netCents)}
              </span>
            </li>
          ))}
          {!!record.more && (
            <li className="py-1.5 text-muted-foreground">
              + {record.more} weitere Positionen
            </li>
          )}
        </ul>
      )}
      <dl className="flex items-baseline justify-end gap-x-4 px-3.5 py-2 tabular-nums">
        <div className="flex gap-1.5 text-muted-foreground">
          <dt>Netto</dt>
          <dd>{euro(record.netCents)}</dd>
        </div>
        <div className="flex gap-1.5 font-medium">
          <dt>Brutto</dt>
          <dd>{euro(record.grossCents)}</dd>
        </div>
      </dl>
      <footer className="flex flex-wrap items-center gap-2 border-t bg-muted/30 px-3.5 py-2">
        {discarded ? (
          <span className="text-muted-foreground">Verworfen</span>
        ) : confirming ? (
          <>
            <span className="mr-auto text-muted-foreground">
              Endgültig löschen?
            </span>
            <button
              type="button"
              disabled={pending}
              onClick={discard}
              className="inline-flex h-7 items-center rounded-full bg-destructive px-3 text-[12px] font-medium text-white focus-visible:ring-3 focus-visible:ring-destructive/30 focus-visible:outline-none disabled:opacity-50"
            >
              Verwerfen
            </button>
            <button
              type="button"
              disabled={pending}
              onClick={() => setConfirming(false)}
              className="inline-flex h-7 items-center rounded-full px-3 text-[12px] font-medium hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none"
            >
              Behalten
            </button>
          </>
        ) : (
          <>
            <Link
              href={href}
              className="inline-flex h-7 items-center gap-1 rounded-full bg-foreground px-3 text-[12px] font-medium text-background focus-visible:ring-3 focus-visible:ring-ring/40 focus-visible:outline-none"
            >
              Prüfen
              <ArrowRightIcon aria-hidden className="size-3" />
            </Link>
            {canDiscard && (
              <button
                type="button"
                onClick={() => setConfirming(true)}
                className="inline-flex h-7 items-center rounded-full px-3 text-[12px] font-medium text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none"
              >
                Verwerfen
              </button>
            )}
            <span className="ml-auto text-[12px] text-muted-foreground">
              {record.type === "invoice"
                ? "Festsetzen und Versenden machst du"
                : "Versenden machst du"}
            </span>
          </>
        )}
      </footer>
    </section>
  )
}

/** Vorher/Nachher einer Entwurfsänderung: nur, was sich geändert hat. */
export function ChangeList({ changes }: { changes: Change[] }) {
  if (changes.length === 0) {
    return (
      <p className="mt-1 text-[12px] text-muted-foreground">
        Keine inhaltliche Änderung
      </p>
    )
  }
  return (
    <ul
      aria-label="Änderungen"
      className="mt-1.5 space-y-1 rounded-lg bg-muted/50 px-3 py-2 text-[12px] leading-5"
    >
      {changes.map((c, i) => (
        <li key={i}>
          <span className="block text-muted-foreground">{c.label}</span>
          {c.before && (
            <del className="text-muted-foreground/80 decoration-muted-foreground/50">
              {c.before}
            </del>
          )}
          {c.before && c.after && (
            <span aria-hidden className="px-1.5 text-muted-foreground">
              →
            </span>
          )}
          {c.after && (
            <ins className="font-medium text-foreground no-underline">
              {c.after}
            </ins>
          )}
        </li>
      ))}
    </ul>
  )
}
