"use client"

/**
 * Kumo (Cloudflare's design system) components for Server Components. Compound components such as
 * `Table.Header` cannot be accessed on a client reference from the server, so they are exported
 * one by one here.
 */
import { Empty } from "@cloudflare/kumo/components/empty"
import { Table } from "@cloudflare/kumo/components/table"

export const KumoTable = Table
export const KumoTableHeader = Table.Header
export const KumoTableBody = Table.Body
export const KumoTableRow = Table.Row
export const KumoTableHead = Table.Head
export const KumoTableCell = Table.Cell
export const KumoEmpty = Empty
