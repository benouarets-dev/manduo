import { ArrowLeftIcon, SearchIcon, Table2Icon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { RecordEditor } from "@/components/crm/record-editor"
import { DataTable } from "@/components/data-table"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api, type Me, type Schemas } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { listSearch, pageNumber, perPage } from "@/lib/paging"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "CRM-Tabelle" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/crm/[table]">) {
  const [{ table: key }, query, catalog, me] = await Promise.all([
    params,
    searchParams,
    api<Schemas["CRMCatalog"]>("/v1/crm"),
    api<Me>("/v1/me"),
  ])
  const table = catalog.tables.find((candidate) => candidate.key === key)
  if (!table) notFound()

  const search = listSearch(query)
  const filter = new URLSearchParams({
    limit: String(perPage),
    page: String(pageNumber(query)),
    search,
  })
  const records = await api<Schemas["CRMRecordPage"]>(
    `/v1/crm/tables/${key}/records?${filter}`
  )
  const write = canTrack(me)
  const showInvoices = me.role !== "support" && me.role !== "readonly"
  const visibleTable = showInvoices
    ? table
    : {
        ...table,
        fields: table.fields.filter(({ target }) => target !== "invoices"),
      }
  const canCreate =
    write &&
    (showInvoices ||
      !table.fields.some(
        ({ target, required }) => target === "invoices" && required
      ))
  const group = table.fields.find((field) => field.key === table.groupBy)
  const board = Boolean(group && query.view === "board")
  const tableHref = `/crm/${key}${search ? `?q=${encodeURIComponent(search)}` : ""}`
  const boardHref = `/crm/${key}?${new URLSearchParams({ view: "board", ...(search ? { q: search } : {}) })}`
  return (
    <>
      <PageHeader
        icon={Table2Icon}
        title={table.name}
        description={table.description}
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/crm" />}
        >
          <ArrowLeftIcon aria-hidden /> CRM
        </Button>
        {canCreate && <RecordEditor table={visibleTable} />}
      </PageHeader>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <form className="flex max-w-md gap-2">
          {board && <input type="hidden" name="view" value="board" />}
          <Input
            type="search"
            aria-label="Datensätze suchen"
            name="q"
            defaultValue={search}
            placeholder="Datensätze suchen …"
            maxLength={200}
          />
          <Button
            type="submit"
            size="icon"
            variant="outline"
            aria-label="Suchen"
          >
            <SearchIcon aria-hidden />
          </Button>
        </form>
        {group && (
          <nav className="flex gap-1" aria-label="Ansicht">
            <Button
              nativeButton={false}
              render={
                <Link
                  href={tableHref}
                  aria-current={board ? undefined : "page"}
                />
              }
              variant={board ? "ghost" : "outline"}
              size="sm"
            >
              Tabelle
            </Button>
            <Button
              nativeButton={false}
              render={
                <Link
                  href={boardHref}
                  aria-current={board ? "page" : undefined}
                />
              }
              variant={board ? "outline" : "ghost"}
              size="sm"
            >
              Board
            </Button>
          </nav>
        )}
      </div>
      {board && group ? (
        <div className="flex gap-3 overflow-x-auto pb-2">
          {[...(group.options ?? []), ...(group.required ? [] : [""])].map(
            (option) => {
              const matching = records.items.filter(
                (record) => (record.values[group.key] ?? "") === option
              )
              return (
                <section
                  key={option}
                  className="w-60 shrink-0 rounded-xl border bg-muted/30 p-3"
                >
                  <h2 className="mb-3 text-sm font-medium">
                    {option || "Ohne Zuordnung"}
                  </h2>
                  <ul className="space-y-2">
                    {matching.map((record) => (
                      <li
                        key={record.id}
                        className="rounded-lg border bg-card p-3 text-sm"
                      >
                        <div className="font-medium wrap-anywhere">
                          {record.name}
                        </div>
                        {write && (
                          <RecordEditor table={visibleTable} record={record} />
                        )}
                      </li>
                    ))}
                  </ul>
                  {matching.length === 0 && (
                    <p className="text-xs text-muted-foreground">
                      Keine Datensätze
                    </p>
                  )}
                </section>
              )
            }
          )}
        </div>
      ) : (
        <DataTable
          columns={[
            "Name",
            ...visibleTable.fields.map((field) => field.name),
            ...(write ? ["Aktionen"] : []),
          ]}
          rowKeys={records.items.map((record) => record.id)}
          empty={
            search
              ? "Keine Datensätze für diese Suche."
              : "Noch keine Datensätze in dieser Tabelle."
          }
          rows={records.items.map((record) => [
            <span key="name" className="font-medium">
              {record.name}
            </span>,
            ...visibleTable.fields.map((field) => {
              const relation = record.relations[field.key]
              if (relation) {
                const href = [
                  "customers",
                  "quotes",
                  "orders",
                  "invoices",
                ].includes(field.target ?? "")
                  ? `/${field.target}/${relation.id}`
                  : `/crm/${field.target}?q=${relation.id}`
                return (
                  <Link
                    key={field.key}
                    href={href}
                    className="underline-offset-4 hover:underline"
                  >
                    {relation.name}
                  </Link>
                )
              }
              const value = record.values[field.key]
              if (value == null) return "–"
              if (typeof value === "boolean") return value ? "Ja" : "Nein"
              if (typeof value === "number")
                return value.toLocaleString("de-DE", {
                  maximumFractionDigits: 12,
                })
              if (field.type === "date") return formatDate(value)
              return (
                <span
                  key={field.key}
                  className="block max-w-64 truncate"
                  title={value}
                >
                  {value}
                </span>
              )
            }),
            ...(write
              ? [
                  <RecordEditor
                    key="actions"
                    table={visibleTable}
                    record={record}
                  />,
                ]
              : []),
          ])}
        />
      )}
      <Pager total={records.total} />
    </>
  )
}
