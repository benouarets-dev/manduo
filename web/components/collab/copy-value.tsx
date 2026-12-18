"use client"

import { CopyIcon } from "lucide-react"
import { toast } from "sonner"

/** Wert, der sich mit einem Klick kopieren lässt. */
export function CopyValue({ label, value }: { label: string; value: string }) {
  return (
    <button
      type="button"
      className="group flex items-center justify-between gap-3 rounded-md px-1.5 py-1 text-left text-sm hover:bg-muted"
      onClick={() =>
        navigator.clipboard.writeText(value).then(
          () => toast.success(`${label} kopiert.`),
          () => toast.error("Kopieren nicht möglich.")
        )
      }
    >
      <span className="text-muted-foreground">{label}</span>
      <span className="flex items-center gap-2 font-mono">
        {value}
        <CopyIcon
          className="size-3.5 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"
          aria-hidden
        />
      </span>
    </button>
  )
}
