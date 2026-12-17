import type { Metadata } from "next"
import { Geist, Geist_Mono } from "next/font/google"

import "sonner/dist/styles.css"
import "./globals.css"
import { ThemeProvider } from "@/components/theme-provider"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

// Text in Geist Sans, Code in Geist Mono (beim Build heruntergeladen und selbst ausgeliefert).
const fontSans = Geist({
  subsets: ["latin"],
  variable: "--font-geist-sans",
})

const fontMono = Geist_Mono({
  subsets: ["latin"],
  variable: "--font-geist-mono",
})

export const metadata: Metadata = {
  title: { default: "Manduo", template: "%s · Manduo" },
  robots: { index: false, follow: false },
  icons: {
    icon: [
      { url: "/manduo_icon_black.png", media: "(prefers-color-scheme: light)" },
      { url: "/manduo_icon_white.png", media: "(prefers-color-scheme: dark)" },
    ],
    apple: "/manduo_icon_black.png",
  },
}

const toastOffset = {
  right: "var(--floating-right)",
  bottom: "calc(var(--floating-bottom) + var(--running-timer-clearance, 0px))",
}

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode
}>) {
  return (
    <html
      lang="de"
      suppressHydrationWarning
      className={cn(
        "antialiased",
        fontSans.variable,
        fontMono.variable,
        "font-sans"
      )}
    >
      <body>
        <ThemeProvider>
          <TooltipProvider>
            {children}
            <Toaster
              position="bottom-right"
              offset={toastOffset}
              mobileOffset={toastOffset}
            />
          </TooltipProvider>
        </ThemeProvider>
      </body>
    </html>
  )
}
