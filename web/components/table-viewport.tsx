"use client"

import { MoveHorizontalIcon } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"

import { cn } from "@/lib/utils"

export function TableViewport({
  embedded,
  children,
}: {
  embedded: boolean
  children: ReactNode
}) {
  const viewport = useRef<HTMLDivElement>(null)
  const [overflow, setOverflow] = useState(false)

  useEffect(() => {
    const element = viewport.current
    if (!element) return
    const check = () => setOverflow(element.scrollWidth > element.clientWidth)
    const observer = new ResizeObserver(check)
    observer.observe(element)
    const table = element.querySelector("table")
    if (table) observer.observe(table)
    return () => observer.disconnect()
  }, [])

  return (
    <div className="min-w-0">
      {overflow && (
        <p
          className="mb-1.5 flex items-center justify-end gap-1.5 text-xs text-muted-foreground"
          aria-hidden
        >
          <MoveHorizontalIcon className="size-3.5" />
          Weitere Spalten seitlich ansehen
        </p>
      )}
      <div
        ref={viewport}
        role={overflow ? "region" : undefined}
        tabIndex={overflow ? 0 : undefined}
        aria-label={overflow ? "Tabelle horizontal scrollen" : undefined}
        className={cn(
          "relative overflow-x-auto focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
          !embedded && "rounded-lg border bg-card"
        )}
      >
        {children}
      </div>
    </div>
  )
}
