import Link from "next/link"

export function FilterTags({
  label,
  active,
  items,
}: {
  label: string
  active: string
  items: { value: string; label: string; href: string }[]
}) {
  return (
    <nav aria-label={label} className="flex flex-wrap gap-1.5">
      {items.map((item) => (
        <Link
          key={item.value}
          href={item.href}
          prefetch={false}
          scroll={false}
          aria-current={item.value === active ? "true" : undefined}
          className="inline-flex min-h-6 items-center rounded-full border border-kumo-hairline bg-kumo-base px-2.5 py-0.5 text-xs font-medium text-muted-foreground hover:bg-kumo-tint hover:text-foreground aria-current:border-kumo-line aria-current:bg-kumo-tint aria-current:text-foreground"
        >
          {item.label}
        </Link>
      ))}
    </nav>
  )
}
