"use client"

import { Tabs as TabsPrimitive } from "@base-ui/react/tabs"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"
import Link from "next/link"

function Tabs({
  className,
  orientation = "horizontal",
  ...props
}: TabsPrimitive.Root.Props) {
  return (
    <TabsPrimitive.Root
      data-slot="tabs"
      data-orientation={orientation}
      className={cn(
        "group/tabs flex gap-2 data-horizontal:flex-col",
        className
      )}
      {...props}
    />
  )
}

const tabsListVariants = cva(
  "group/tabs-list inline-flex w-fit max-w-full flex-wrap items-center justify-start rounded-lg p-[3px] text-muted-foreground group-data-vertical/tabs:flex-col data-[variant=line]:rounded-none",
  {
    variants: {
      variant: {
        default: "bg-muted ring ring-border",
        // Wie Notion: Textreiter mit Unterstrich auf einer Hairline.
        line: cn(
          "w-full gap-4 border-b bg-transparent px-0 pt-0 pb-1 group-data-vertical/tabs:w-fit group-data-vertical/tabs:border-b-0",
          // Am Handy eine scrollbare Zeile statt zwei umbrechender Reihen.
          "group-data-horizontal/tabs:*:shrink-0 max-sm:group-data-horizontal/tabs:[scrollbar-width:none] max-sm:group-data-horizontal/tabs:flex-nowrap max-sm:group-data-horizontal/tabs:overflow-x-auto max-sm:group-data-horizontal/tabs:pb-1.5"
        ),
        // Zweite Ebene unter einer Reiterleiste: ruhige Chips statt Reiter in Reitern.
        chips:
          "gap-1 bg-transparent p-0 *:shrink-0 max-sm:max-w-none max-sm:[scrollbar-width:none] max-sm:flex-nowrap max-sm:overflow-x-auto",
      },
    },
    defaultVariants: {
      variant: "line",
    },
  }
)

function TabsList({
  className,
  variant = "line",
  ...props
}: TabsPrimitive.List.Props & VariantProps<typeof tabsListVariants>) {
  return (
    <TabsPrimitive.List
      data-slot="tabs-list"
      data-variant={variant}
      className={cn(tabsListVariants({ variant }), className)}
      {...props}
    />
  )
}

const tabsTriggerClass = cn(
  "relative inline-flex min-h-8 flex-none items-center justify-center gap-1.5 rounded-md border border-transparent px-1.5 py-0.5 text-left text-sm font-medium text-muted-foreground transition-all group-data-vertical/tabs:w-full group-data-vertical/tabs:justify-start hover:text-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-1 focus-visible:outline-ring disabled:pointer-events-none disabled:opacity-50 has-data-[icon=inline-end]:pr-1 has-data-[icon=inline-start]:pl-1 aria-disabled:pointer-events-none aria-disabled:opacity-50 dark:text-muted-foreground dark:hover:text-foreground group-data-[variant=default]/tabs-list:data-active:shadow-sm group-data-[variant=line]/tabs-list:data-active:shadow-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  "group-data-[variant=line]/tabs-list:bg-transparent group-data-[variant=line]/tabs-list:px-0.5 group-data-[variant=line]/tabs-list:data-active:bg-transparent dark:group-data-[variant=line]/tabs-list:data-active:border-transparent dark:group-data-[variant=line]/tabs-list:data-active:bg-transparent",
  "group-data-[variant=default]/tabs-list:px-2.5 data-active:bg-background data-active:text-foreground group-data-[variant=default]/tabs-list:data-active:ring group-data-[variant=default]/tabs-list:data-active:ring-input",
  "group-data-[variant=chips]/tabs-list:min-h-7 group-data-[variant=chips]/tabs-list:px-2.5 group-data-[variant=chips]/tabs-list:font-normal group-data-[variant=chips]/tabs-list:text-muted-foreground group-data-[variant=chips]/tabs-list:hover:bg-accent group-data-[variant=chips]/tabs-list:data-active:bg-accent group-data-[variant=chips]/tabs-list:data-active:font-medium group-data-[variant=chips]/tabs-list:data-active:text-foreground",
  "after:absolute after:bg-foreground after:opacity-0 after:transition-opacity group-data-horizontal/tabs:after:inset-x-0 group-data-horizontal/tabs:after:bottom-[-5px] group-data-horizontal/tabs:after:h-0.5 group-data-vertical/tabs:after:inset-y-0 group-data-vertical/tabs:after:-right-1 group-data-vertical/tabs:after:w-0.5 group-data-[variant=line]/tabs-list:data-active:after:opacity-100"
)

function TabsTrigger({ className, ...props }: TabsPrimitive.Tab.Props) {
  return (
    <TabsPrimitive.Tab
      data-slot="tabs-trigger"
      className={cn(tabsTriggerClass, className)}
      {...props}
    />
  )
}

/** Navigation zwischen separat geladenen Ansichten im selben Stil wie Tabs. */
function TabLinks({
  label,
  items,
  variant = "line",
}: {
  label: string
  items: { href: string; label: string; active: boolean }[]
  /**
   * `chips`: ruhige Schnellfilter (wie Notion) – für Filter unterhalb von Ansichts-Reitern, damit
   * nicht zwei gleich aussehende Reiterleisten übereinander stehen.
   */
  variant?: "line" | "chips"
}) {
  if (variant === "chips") {
    return (
      <nav
        aria-label={label}
        className="flex items-center gap-1 *:shrink-0 max-sm:-mx-4 max-sm:[scrollbar-width:none] max-sm:overflow-x-auto max-sm:px-4 sm:flex-wrap"
      >
        {items.map(({ href, label, active }) => (
          <Link
            key={href}
            href={href}
            aria-current={active ? "page" : undefined}
            className="inline-flex h-7 items-center rounded-md px-2.5 text-sm text-muted-foreground transition-colors outline-none hover:bg-accent hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/35 aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground"
          >
            {label}
          </Link>
        ))}
      </nav>
    )
  }
  return (
    <nav
      aria-label={label}
      data-slot="tabs-list"
      data-variant="line"
      className={cn(
        tabsListVariants({ variant: "line" }),
        "*:shrink-0 max-sm:[scrollbar-width:none] max-sm:flex-nowrap max-sm:overflow-x-auto max-sm:pb-1.5"
      )}
    >
      {items.map(({ href, label, active }) => (
        <Link
          key={href}
          href={href}
          data-slot="tabs-trigger"
          data-active={active ? "" : undefined}
          aria-current={active ? "page" : undefined}
          className={tabsTriggerClass}
        >
          {label}
        </Link>
      ))}
    </nav>
  )
}

function TabsContent({ className, ...props }: TabsPrimitive.Panel.Props) {
  return (
    <TabsPrimitive.Panel
      data-slot="tabs-content"
      className={cn(
        "flex-1 rounded-md text-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/35",
        className
      )}
      {...props}
    />
  )
}

export { Tabs, TabsList, TabsTrigger, TabsContent, TabLinks, tabsListVariants }
