import { InboxIcon } from "lucide-react"
import type { Metadata } from "next"

import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import {
  MailDirection,
  MailSubjectButton,
  MailTicketLink,
} from "@/components/mail/mail-log"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { api, type MailMessagePage, type TicketPage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { listSearch, pageQuery } from "@/lib/paging"

export const metadata: Metadata = { title: "E-Mail-Protokoll" }

export default async function Page({ searchParams }: PageProps<"/mail-log">) {
  const query = await searchParams
  const [mails, tickets] = await Promise.all([
    api<MailMessagePage>(
      `/v1/mail-messages?${pageQuery(query, "mailMessages")}`
    ),
    api<TicketPage>("/v1/tickets?limit=200"),
  ])
  const ticketOptions = tickets.items.map((t) => ({
    value: t.id,
    label: `${t.number} · ${t.subject}${t.customer ? ` (${t.customer})` : ""}`,
  }))
  const filtered =
    Boolean(listSearch(query)) ||
    ["direction", "status", "assignment"].some((name) => query[name])

  return (
    <>
      <PageHeader
        icon={InboxIcon}
        title="E-Mail-Protokoll"
        info="Alle E-Mails, die Manduo über Outlook gesendet oder aus den Postfächern mitgelesen hat. Antworten ordnet Manduo über Message-IDs, Unterhaltung und Ticketnummer im Betreff selbst Tickets zu; alle übrigen lassen sich hier zuordnen."
      />
      <ListView>
        <ListToolbar list="mailMessages" />
        <DataTable
          columns={["Zeitpunkt", "", "Von", "Betreff", "Ticket"]}
          empty={
            filtered
              ? "Keine passenden E-Mails gefunden."
              : "Noch keine E-Mails protokolliert. Sobald Manduo über Outlook sendet oder einen Eingang mitliest, erscheinen sie hier."
          }
          rowKeys={mails.items.map((m) => m.id)}
          rows={mails.items.map((m) => [
            <span key="at" className="text-sm whitespace-nowrap">
              {formatDateTime(m.occurredAt)}
            </span>,
            <MailDirection key="dir" mail={m} />,
            <span key="who" className="block max-w-64 truncate text-sm">
              {m.direction === "incoming"
                ? m.fromName || m.fromAddress
                : m.sentBy || m.fromName || m.mailbox}
            </span>,
            <MailSubjectButton
              key="subject"
              mail={m}
              tickets={ticketOptions}
            />,
            <MailTicketLink key="ticket" mail={m} />,
          ])}
        />
        <Pager total={mails.total} />
      </ListView>
    </>
  )
}
