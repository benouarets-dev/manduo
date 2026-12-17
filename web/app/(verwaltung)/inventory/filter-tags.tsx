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
          className="inline-flex min-h-6 items-center rounded-full border border-border bg-background px-2.5 py-0.5 text-xs font-medium text-muted-foreground hover:bg-accent hover:text-foreground aria-current:border-input aria-current:bg-accent aria-current:text-foreground"
        >
          {item.label}
        </Link>
      ))}
    </nav>
  )
}
