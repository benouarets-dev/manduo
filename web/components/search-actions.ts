"use server"

import {
  api,
  type ArticlePage,
  type CustomerPage,
  type InvoicePage,
  type ProjectPage,
  type QuotePage,
  type TicketPage,
} from "@/lib/api"
import { formatCents } from "@/lib/money"

/** Ein Treffer der Volltextsuche. */
export type SearchHit = {
  id: string
  title: string
  detail: string
  href: string
  section: string
}

const per = 5

/** Holt eine Liste; fehlende Rechte oder Module zählen als keine Treffer. */
async function list<T>(path: string): Promise<T | null> {
  try {
    return await api<T>(path)
  } catch {
    return null
  }
}

/**
 * Volltextsuche über die wichtigsten Datensätze. Nutzt die Listen der API mit `search`, damit
 * Rechte und Mandantentrennung genau wie in den Listen gelten. Tickets werden samt Nachrichten,
 * Rechnungen und Angebote samt Positionen und Kunden samt Kontakthistorie durchsucht.
 */
export async function searchEverything(query: string): Promise<SearchHit[]> {
  const q = query.trim().slice(0, 200)
  if (q.length < 2) return []
  const s = `search=${encodeURIComponent(q)}&limit=${per}`
  const [customers, quotes, invoices, projects, tickets, articles] =
    await Promise.all([
      list<CustomerPage>(`/v1/customers?${s}`),
      list<QuotePage>(`/v1/quotes?${s}`),
      list<InvoicePage>(`/v1/invoices?${s}`),
      list<ProjectPage>(`/v1/projects?${s}`),
      list<TicketPage>(`/v1/tickets?${s}`),
      list<ArticlePage>(`/v1/articles?${s}`),
    ])
  const hits: SearchHit[] = []
  for (const c of customers?.items ?? []) {
    hits.push({
      id: `customer-${c.id}`,
      title: c.displayName,
      detail: [c.number, c.city].filter(Boolean).join(" · "),
      href: `/customers/${c.id}`,
      section: "Kontakte",
    })
  }
  for (const x of quotes?.items ?? []) {
    hits.push({
      id: `quote-${x.id}`,
      title: x.title || "Angebot",
      detail: [x.number ?? "Entwurf", x.customer].join(" · "),
      href: `/quotes/${x.id}`,
      section: "Angebote",
    })
  }
  for (const x of invoices?.items ?? []) {
    hits.push({
      id: `invoice-${x.id}`,
      title: x.title || "Rechnung",
      detail: [
        x.status === "draft" ? "Entwurf" : x.number,
        x.customer,
        formatCents(x.grossCents),
      ].join(" · "),
      href: `/invoices/${x.id}`,
      section: "Rechnungen",
    })
  }
  for (const x of projects?.items ?? []) {
    hits.push({
      id: `project-${x.id}`,
      title: x.title,
      detail: [x.number, x.customer].filter(Boolean).join(" · "),
      href: `/projects/${x.id}`,
      section: "Projekte",
    })
  }
  for (const x of tickets?.items ?? []) {
    hits.push({
      id: `ticket-${x.id}`,
      title: x.subject,
      detail: [`#${x.number}`, x.customer].filter(Boolean).join(" · "),
      href: `/tickets/${x.id}`,
      section: "Tickets",
    })
  }
  for (const x of articles?.items ?? []) {
    hits.push({
      id: `article-${x.id}`,
      title: x.name,
      detail: [x.number, formatCents(x.priceCents)].filter(Boolean).join(" · "),
      href: `/articles?q=${encodeURIComponent(x.number || x.name)}`,
      section: "Artikel",
    })
  }
  return hits
}
