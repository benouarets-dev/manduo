"use client"

import { useLayoutEffect, useRef, type ReactNode } from "react"

export function ProjectConversationFrame({
  children,
  fill = true,
}: {
  children: ReactNode
  /** false: so hoch wie der Inhalt (z. B. leere Unterhaltung) statt bis zum Fensterrand. */
  fill?: boolean
}) {
  const ref = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    const frame = ref.current
    if (!frame || !fill) return

    const main = frame.closest("main")
    const viewport = window.visualViewport
    const fit = () => {
      if (frame.getClientRects().length === 0) return
      // Use the layout position so scrolling the page does not resize the chat.
      const top = frame.getBoundingClientRect().top + window.scrollY
      const bottomPadding = main
        ? Number.parseFloat(getComputedStyle(main).paddingBottom)
        : 0
      const available =
        (viewport?.height ?? window.innerHeight) - top - bottomPadding
      frame.style.height = `${Math.max(0, Math.floor(available))}px`
    }

    const observer = new ResizeObserver(fit)
    observer.observe(frame)
    // Wrapped project metrics, headings and tabs can move the top edge of the chat.
    for (
      let parent: Element | null = frame;
      parent && parent !== main;
      parent = parent.parentElement
    ) {
      for (
        let sibling = parent.previousElementSibling;
        sibling;
        sibling = sibling.previousElementSibling
      ) {
        observer.observe(sibling)
      }
    }
    window.addEventListener("resize", fit)
    viewport?.addEventListener("resize", fit)
    fit()

    return () => {
      observer.disconnect()
      window.removeEventListener("resize", fit)
      viewport?.removeEventListener("resize", fit)
    }
  }, [fill])

  return (
    <div
      ref={ref}
      className={fill ? "h-[calc(100dvh-18rem)] min-h-64 min-w-0" : "min-w-0"}
    >
      {children}
    </div>
  )
}
