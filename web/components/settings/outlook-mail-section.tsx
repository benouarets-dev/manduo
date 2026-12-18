import { CheckCircle2Icon, InboxIcon, PlugIcon, Trash2Icon } from "lucide-react"

import { intervalLabel } from "./mail-intervals"
import { MailAccountMenu, MailSenderMenu } from "./mail-sender-menu"
import { OutlookMailboxPicker } from "./outlook-mailbox-picker"
import {
  connectOutlook,
  removeOutlookMailAccount,
  searchOutlookMailMailboxes,
  sendMailTest,
  setOutlookMailSender,
  type OutlookMailPurposeKey,
} from "./outlook-actions"
import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import { InfoHint } from "@/components/info-hint"
import {
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  OutlookMailAccount,
  OutlookMailOverview,
  OutlookMailSender,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

function Header({
  title,
  status,
  children,
}: {
  title: string
  status: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
      <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
        <span>{title}</span>
        {status}
      </AccordionTrigger>
      <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
        {children}
      </div>
    </div>
  )
}

function AccountStatus({ account }: { account?: OutlookMailAccount }) {
  if (!account) return <Badge variant="outline">Nicht verbunden</Badge>
  if (account.lastTestError) return <Badge variant="destructive">Fehler</Badge>
  return <Badge variant="success">Verbunden</Badge>
}

/** Test- und Eingangsstand als Badges; Fehler und Zeitpunkte stehen im Tooltip. */
function SenderStatus({ sender }: { sender: OutlookMailSender }) {
  return (
    <div className="flex flex-wrap items-center gap-1">
      {sender.lastTestError ? (
        <Badge variant="destructive" title={sender.lastTestError}>
          Fehler
        </Badge>
      ) : sender.lastTestedAt ? (
        <Badge
          variant="success"
          title={`Getestet ${formatDateTime(sender.lastTestedAt)}`}
        >
          Getestet
        </Badge>
      ) : (
        <Badge variant="outline">Ungetestet</Badge>
      )}
      {sender.syncInbox && (
        <Badge
          variant={sender.syncError ? "destructive" : "secondary"}
          title={`${intervalLabel(sender.syncIntervalMinutes)} · ${
            sender.syncError ||
            (sender.syncedAt
              ? `zuletzt ${formatDateTime(sender.syncedAt)}`
              : "wartet auf ersten Abgleich")
          }`}
        >
          Eingang
        </Badge>
      )}
    </div>
  )
}

function Connect({
  available,
  app,
}: {
  available: boolean
  app: "mail_shared" | "mail_personal"
}) {
  if (!available) {
    return (
      <Button size="sm" disabled>
        Verbinden
      </Button>
    )
  }
  return (
    <ActionForm
      action={connectOutlook.bind(null, app)}
      submit="Verbinden"
      size="sm"
    />
  )
}

/**
 * Outlook – Shared Mailboxes: Ein Admin meldet ein Dienstkonto an und weist jedem Bereich ein
 * Postfach zu, etwa buchhaltung@ für das Rechnungswesen.
 */
export function OutlookMailSharedItem({
  overview,
}: {
  overview: OutlookMailOverview
}) {
  const { shared, canManage } = overview
  const senders = new Map(overview.senders.map((s) => [s.purpose, s]))
  const fallback = senders.get("default")
  return (
    <AccordionItem value="outlook-mail-shared">
      <Header
        title="Outlook – Shared Mailboxes"
        status={<AccountStatus account={shared} />}
      >
        {!shared && canManage && (
          <Connect available={overview.sharedAvailable} app="mail_shared" />
        )}
        {shared && canManage && (
          <>
            <ActionForm
              action={sendMailTest.bind(null, { account: shared.id }, "")}
              submit={
                <>
                  <CheckCircle2Icon /> Verbindung testen
                </>
              }
              success="Verbindung in Ordnung."
              size="sm"
              variant="outline"
            />
            <ActionForm
              action={connectOutlook.bind(null, "mail_shared")}
              submit={
                <>
                  <PlugIcon /> Neu verbinden
                </>
              }
              size="sm"
              variant="outline"
            />
            <ActionForm
              action={removeOutlookMailAccount.bind(null, shared.id)}
              submit="Trennen"
              size="sm"
              variant="destructive"
              confirm="Dienstkonto abmelden? Alle Postfach-Zuordnungen der Bereiche werden entfernt. Zum Erneuern der Anmeldung „Neu verbinden“ verwenden."
            />
          </>
        )}
      </Header>
      <AccordionContent>
        <div className="flex w-full flex-col gap-4 px-2">
          <p className="text-sm text-muted-foreground">
            {shared ? (
              <>
                Angemeldet als{" "}
                <span className="font-medium text-foreground">
                  {shared.accountName || shared.accountEmail}
                </span>{" "}
                ({shared.accountEmail}). Das Konto braucht in Exchange „Senden
                als“ oder „Senden im Auftrag von“ für jedes Postfach unten, zum
                Mitlesen des Eingangs außerdem Lesezugriff.
              </>
            ) : (
              "Verbinde ein Dienstkonto mit Zugriff auf eure Shared Mailboxes. Danach bekommt jeder Bereich ein eigenes Absender-Postfach, etwa buchhaltung@ für das Rechnungswesen."
            )}
          </p>
          {shared?.lastTestError && (
            <p className="text-sm text-destructive">{shared.lastTestError}</p>
          )}
          {shared && (
            <DataTable
              columns={["Bereich", "Absender", "Status", ""]}
              empty="Keine Bereiche."
              rowKeys={overview.purposes.map((p) => p.key)}
              rows={overview.purposes.map((p) => {
                const key = p.key as OutlookMailPurposeKey
                const sender = senders.get(key)
                return [
                  <span key="purpose" className="flex items-center gap-1">
                    <span className="font-medium">{p.label}</span>
                    <InfoHint title={p.label} content={p.description} />
                  </span>,
                  sender ? (
                    <code key="sender" className="font-mono text-xs">
                      {sender.mailbox}
                    </code>
                  ) : (
                    <span
                      key="sender"
                      className="text-sm text-muted-foreground"
                    >
                      {key === "default"
                        ? "Nicht festgelegt"
                        : `Wie Allgemein${fallback ? ` (${fallback.mailbox})` : ""}`}
                    </span>
                  ),
                  sender ? (
                    <SenderStatus key="status" sender={sender} />
                  ) : (
                    <span key="status" />
                  ),
                  !canManage ? (
                    <span key="actions" />
                  ) : sender ? (
                    <div key="actions" className="flex justify-end">
                      <MailSenderMenu
                        purpose={key}
                        label={p.label}
                        mailbox={sender.mailbox}
                        name={sender.displayName}
                        signature={sender.signatureHtml}
                        syncInbox={sender.syncInbox}
                        syncInterval={sender.syncIntervalMinutes}
                      />
                    </div>
                  ) : (
                    <div key="actions" className="flex justify-end">
                      <OutlookMailboxPicker
                        title={`Postfach für „${p.label}“`}
                        trigger={
                          <>
                            <InboxIcon /> Zuweisen
                          </>
                        }
                        pickLabel="Zuweisen"
                        variant="ghost"
                        search={searchOutlookMailMailboxes}
                        pick={setOutlookMailSender.bind(null, key)}
                      />
                    </div>
                  ),
                ]
              })}
            />
          )}
        </div>
      </AccordionContent>
    </AccordionItem>
  )
}

/** Outlook – Persönliches Postfach: Jeder Mitarbeiter sendet aus dem eigenen Postfach. */
export function OutlookMailPersonalItem({
  overview,
}: {
  overview: OutlookMailOverview
}) {
  const { personal, canManage } = overview
  const others = overview.personalAccounts.filter((a) => a.id !== personal?.id)
  const accounts = [...(personal ? [personal] : []), ...others]
  return (
    <AccordionItem value="outlook-mail-personal">
      <Header
        title="Outlook – Persönliches Postfach"
        status={<AccountStatus account={personal} />}
      >
        {personal ? (
          <>
            <ActionForm
              action={sendMailTest.bind(null, { account: personal.id }, "")}
              submit={
                <>
                  <CheckCircle2Icon /> Verbindung testen
                </>
              }
              success="Testmail an dich gesendet."
              size="sm"
              variant="outline"
            />
            <ActionForm
              action={removeOutlookMailAccount.bind(null, personal.id)}
              submit="Trennen"
              size="sm"
              variant="destructive"
              confirm="Dein Postfach trennen? Manduo kann dann nicht mehr in deinem Namen senden."
            />
          </>
        ) : (
          <Connect available={overview.personalAvailable} app="mail_personal" />
        )}
      </Header>
      <AccordionContent>
        <div className="flex w-full flex-col gap-4 px-2">
          <p className="text-sm text-muted-foreground">
            Mit deinem eigenen Postfach sendest du E-Mails aus Manduo direkt in
            deinem Namen. Sie liegen danach unter „Gesendete Elemente“.
          </p>
          {personal?.lastTestError && (
            <p className="text-sm text-destructive">{personal.lastTestError}</p>
          )}
          {(canManage || personal) && (
            <DataTable
              columns={["Mitarbeiter", "Postfach", "Status", ""]}
              empty="Noch kein persönliches Postfach verbunden."
              rowKeys={accounts.map((a) => a.id)}
              rows={accounts.map((a) => [
                <span key="owner" className="font-medium">
                  {a.ownerName || a.accountName}
                </span>,
                <code key="mailbox" className="font-mono text-xs">
                  {a.accountEmail}
                </code>,
                <AccountStatus key="status" account={a} />,
                a.id === personal?.id ? (
                  <div key="actions" className="flex justify-end">
                    <MailAccountMenu
                      account={a.id}
                      email={a.accountEmail}
                      name={a.accountName}
                      signature={a.signatureHtml}
                    />
                  </div>
                ) : canManage ? (
                  <ActionForm
                    key="actions"
                    action={removeOutlookMailAccount.bind(null, a.id)}
                    submit="Trennen"
                    icon={<Trash2Icon />}
                    confirm={`Postfach von ${a.ownerName || a.accountEmail} trennen?`}
                  />
                ) : (
                  <span key="actions" />
                ),
              ])}
            />
          )}
        </div>
      </AccordionContent>
    </AccordionItem>
  )
}
