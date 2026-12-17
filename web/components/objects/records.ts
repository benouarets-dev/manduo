"use server"

import {
  api,
  type Article,
  type ArticlePage,
  type CustomerPage,
  type Invoice,
  type InvoicePage,
  type Project,
  type ProjectPage,
  type Quote,
  type QuotePage,
  type Ticket,
  type TicketPage,
} from "@/lib/api"

/** Ein Datensatz zur Auswahl in Verknüpfungsfeldern. */
export type RecordChoice = { id: string; label: string; href?: string }

const enc = encodeURIComponent

async function safe<T>(send: () => Promise<T>): Promise<T | null> {
  try {
    return await send()
  } catch {
    return null
  }
}

const label = {
  quote: (x: Pick<Quote, "number" | "title">) =>
    [x.number ?? "Entwurf", x.title].filter(Boolean).join(" · "),
  invoice: (x: Pick<Invoice, "number" | "title" | "status">) =>
    [x.status === "draft" ? "Entwurf" : x.number, x.title]
      .filter(Boolean)
      .join(" · "),
  project: (x: Pick<Project, "number" | "title">) =>
    [x.number, x.title].filter(Boolean).join(" · "),
  ticket: (x: Pick<Ticket, "number" | "subject">) =>
    `#${x.number} ${x.subject}`,
  article: (x: Pick<Article, "number" | "name">) =>
    [x.number, x.name].filter(Boolean).join(" · "),
}

/** Datensätze eines Objekts für die Auswahl, nach Suchbegriff. */
export async function findRecords(
  object: string,
  query: string
): Promise<RecordChoice[]> {
  const q = `search=${enc(query.trim().slice(0, 200))}&limit=8`
  switch (object) {
    case "customers": {
      const page = await safe(() => api<CustomerPage>(`/v1/customers?${q}`))
      return (page?.items ?? []).map((c) => ({
        id: c.id,
        label: c.displayName,
        href: `/customers/${c.id}`,
      }))
    }
    case "quotes": {
      const page = await safe(() => api<QuotePage>(`/v1/quotes?${q}`))
      return (page?.items ?? []).map((x) => ({
        id: x.id,
        label: label.quote(x),
        href: `/quotes/${x.id}`,
      }))
    }
    case "invoices": {
      const page = await safe(() => api<InvoicePage>(`/v1/invoices?${q}`))
      return (page?.items ?? []).map((x) => ({
        id: x.id,
        label: label.invoice(x),
        href: `/invoices/${x.id}`,
      }))
    }
    case "projects": {
      const page = await safe(() => api<ProjectPage>(`/v1/projects?${q}`))
      return (page?.items ?? []).map((x) => ({
        id: x.id,
        label: label.project(x),
        href: `/projects/${x.id}`,
      }))
    }
    case "tickets": {
      const page = await safe(() => api<TicketPage>(`/v1/tickets?${q}`))
      return (page?.items ?? []).map((x) => ({
        id: x.id,
        label: label.ticket(x),
        href: `/tickets/${x.id}`,
      }))
    }
    case "articles": {
      const page = await safe(() => api<ArticlePage>(`/v1/articles?${q}`))
      return (page?.items ?? []).map((x) => ({
        id: x.id,
        label: label.article(x),
      }))
    }
    default: {
      // Eigene Objekte (CRM-Tabellen) und Aufträge über die Auswahlliste des CRM.
      const list = await safe(() =>
        api<{ id: string; name: string }[]>(
          `/v1/crm/tables/${enc(object)}/choices?${q}`
        )
      )
      return (list ?? []).map((x) => ({ id: x.id, label: x.name }))
    }
  }
}

/** Lesbarer Name eines verknüpften Datensatzes. */
export async function recordLabel(
  object: string,
  id: string
): Promise<RecordChoice> {
  const path = (p: string) => `/v1/${p}/${enc(id)}`
  switch (object) {
    case "customers": {
      const x = await safe(() =>
        api<{ displayName: string }>(path("customers"))
      )
      return { id, label: x?.displayName ?? "Kunde", href: `/customers/${id}` }
    }
    case "quotes": {
      const x = await safe(() => api<Quote>(path("quotes")))
      return {
        id,
        label: x ? label.quote(x) : "Angebot",
        href: `/quotes/${id}`,
      }
    }
    case "invoices": {
      const x = await safe(() => api<Invoice>(path("invoices")))
      return {
        id,
        label: x ? label.invoice(x) : "Rechnung",
        href: `/invoices/${id}`,
      }
    }
    case "projects": {
      const x = await safe(() => api<Project>(path("projects")))
      return {
        id,
        label: x ? label.project(x) : "Projekt",
        href: `/projects/${id}`,
      }
    }
    case "tickets": {
      const x = await safe(() => api<Ticket>(path("tickets")))
      return {
        id,
        label: x ? label.ticket(x) : "Ticket",
        href: `/tickets/${id}`,
      }
    }
    case "articles": {
      const x = await safe(() => api<Article>(path("articles")))
      return { id, label: x ? label.article(x) : "Artikel" }
    }
    default: {
      const list = await safe(() =>
        api<{ id: string; name: string }[]>(
          `/v1/crm/tables/${enc(object)}/choices?limit=200`
        )
      )
      return { id, label: list?.find((x) => x.id === id)?.name ?? "Datensatz" }
    }
  }
}
