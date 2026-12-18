"use client"

import * as React from "react"
import { ThemeProvider as NextThemesProvider, useTheme } from "next-themes"

function ThemeProvider({
  children,
  ...props
}: React.ComponentProps<typeof NextThemesProvider>) {
  return (
    <NextThemesProvider
      attribute={["class", "data-mode"]}
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
      {...props}
    >
      <ThemeHotkey />
      {children}
    </NextThemesProvider>
  )
}

function isTypingTarget(target: EventTarget | null) {
  if (!(target instanceof HTMLElement)) {
    return false
  }

  return (
    target.isContentEditable ||
    target.tagName === "INPUT" ||
    target.tagName === "TEXTAREA" ||
    target.tagName === "SELECT"
  )
}

function ThemeHotkey() {
  const { resolvedTheme, setTheme } = useTheme()

  // ⌥⇧D bzw. Alt+Umschalt+D wechselt hell/dunkel. The window listener is attached by a ref callback with cleanup
  // (React 19) instead of an effect.
  const attach = React.useCallback(
    (node: HTMLSpanElement | null) => {
      if (!node) return
      function onKeyDown(event: KeyboardEvent) {
        if (event.defaultPrevented || event.repeat) {
          return
        }

        // Nur mit Zusatztasten (⌥⇧D bzw. Alt+Umschalt+D): Einzeltasten würden beim
        // Diktieren oder Tippen versehentlich auslösen (WCAG 2.1.4).
        if (
          !event.altKey ||
          !event.shiftKey ||
          event.metaKey ||
          event.ctrlKey ||
          event.code !== "KeyD"
        ) {
          return
        }
        event.preventDefault()

        if (isTypingTarget(event.target)) {
          return
        }

        setTheme(resolvedTheme === "dark" ? "light" : "dark")
      }
      window.addEventListener("keydown", onKeyDown)
      return () => window.removeEventListener("keydown", onKeyDown)
    },
    [resolvedTheme, setTheme]
  )

  return <span ref={attach} hidden />
}

export { ThemeProvider }
