import { CheckCircle2Icon, Trash2Icon } from "lucide-react"

import { OutlookMailboxPicker } from "./outlook-mailbox-picker"
import {
  connectOutlook,
  disconnectOutlookApp,
  testOutlookShared,
  removeOutlookCalendar,
  testOutlookCalendar,
} from "./outlook-actions"
import { ActionForm } from "@/components/action-form"
import { DataTable } from "@/components/data-table"
import {
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { OutlookCalendar, OutlookOverview } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

function CalendarStatus({ calendar }: { calendar: OutlookCalendar }) {
  if (calendar.lastError) return <Badge variant="destructive">Fehler</Badge>
  return <Badge variant="success">Verbunden</Badge>
}

function CalendarRowActions({ calendar }: { calendar: OutlookCalendar }) {
  return (
    <>
      <ActionForm
        action={testOutlookCalendar.bind(null, calendar.id)}
        submit="Kalender prüfen"
        icon={<CheckCircle2Icon />}
      />
      <ActionForm
        action={removeOutlookCalendar.bind(null, calendar.id)}
        submit="Trennen"
        icon={<Trash2Icon />}
        confirm={`„${calendar.displayName}“ trennen? Terminarten mit diesem Kalender gleichen danach nicht mehr mit Outlook ab.`}
      />
    </>
  )
}

function calendarRows(calendars: OutlookCalendar[], owner: boolean) {
  return calendars.map((c) => [
    <div key="name">
      <div className="font-medium">{c.displayName}</div>
      {owner && c.ownerName && (
        <div className="text-xs text-muted-foreground">{c.ownerName}</div>
      )}
    </div>,
    <code key="mailbox" className="font-mono text-xs">
      {c.mailbox}
    </code>,
    <div key="status" className="flex flex-col items-start gap-1">
      <CalendarStatus calendar={c} />
      {c.lastError && (
        <span className="max-w-80 text-xs text-destructive">{c.lastError}</span>
      )}
    </div>,
    c.lastCheckedAt ? formatDateTime(c.lastCheckedAt) : "–",
    <CalendarRowActions key="actions" calendar={c} />,
  ])
}

/** Verbinden-Knopf: Anmeldung bei Microsoft. Gruppenkalender verbindet nur ein Admin. */
function ConnectButton({
  overview,
  app,
}: {
  overview: OutlookOverview
  app: "shared" | "personal"
}) {
  if (
    !overview.apps[app].available ||
    (app === "shared" && !overview.canManage)
  ) {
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

/** Outlook – Gruppenkalender: Ein Admin verbindet Outlook einmal und wählt Shared Mailboxes aus. */
export function OutlookSharedItem({ overview }: { overview: OutlookOverview }) {
  const { canManage } = overview
  const app = overview.apps.shared
  const shared = overview.calendars.filter((c) => c.kind === "shared")
  return (
    <AccordionItem value="outlook-shared">
      <Header
        title="Outlook – Gruppenkalender"
        status={
          app.configured ? (
            <Badge variant={app.lastTestError ? "destructive" : "success"}>
              {app.lastTestError ? "Fehler" : "Verbunden"}
            </Badge>
          ) : (
            <Badge variant="outline">Nicht verbunden</Badge>
          )
        }
      >
        {!app.configured && <ConnectButton overview={overview} app="shared" />}
        {app.configured && canManage && (
          <>
            <ActionForm
              action={testOutlookShared}
              submit={
                <>
                  <CheckCircle2Icon /> Verbindung testen
                </>
              }
              size="sm"
              variant="outline"
            />
            <OutlookMailboxPicker />
            <ActionForm
              action={disconnectOutlookApp.bind(null, "shared")}
              submit="Trennen"
              size="sm"
              variant="destructive"
              confirm="Dienstkonto abmelden? Alle Gruppenkalender werden entfernt. Bestehende Outlook-Termine bleiben erhalten."
            />
          </>
        )}
      </Header>
      <AccordionContent>
        <div className="flex w-full flex-col gap-4 px-2">
          {app.configured && (
            <p className="text-sm text-muted-foreground">
              Angemeldet als{" "}
              <span className="font-medium text-foreground">
                {app.accountName || app.accountEmail}
              </span>{" "}
              ({app.accountEmail})
            </p>
          )}
          {app.lastTestError && (
            <p className="text-sm text-destructive">{app.lastTestError}</p>
          )}
          <DataTable
            columns={["Kalender", "Postfach", "Status", "Zuletzt geprüft", ""]}
            empty={
              app.configured
                ? "Noch kein Gruppenkalender ausgewählt."
                : "Outlook ist noch nicht verbunden."
            }
            rowKeys={shared.map((c) => c.id)}
            rows={calendarRows(shared, false)}
          />
        </div>
      </AccordionContent>
    </AccordionItem>
  )
}

/** Outlook – Persönlicher Kalender: Jeder Mitarbeiter verbindet sein eigenes Postfach. */
export function OutlookPersonalItem({
  overview,
}: {
  overview: OutlookOverview
}) {
  const { personal, canManage } = overview
  const others = overview.calendars.filter(
    (c) => c.kind === "personal" && c.id !== personal?.id
  )
  return (
    <AccordionItem value="outlook-personal">
      <Header
        title="Outlook – Persönlicher Kalender"
        status={
          personal ? (
            <CalendarStatus calendar={personal} />
          ) : (
            <Badge variant="outline">Nicht verbunden</Badge>
          )
        }
      >
        {personal ? (
          <>
            <ActionForm
              action={testOutlookCalendar.bind(null, personal.id)}
              submit={
                <>
                  <CheckCircle2Icon /> Verbindung testen
                </>
              }
              size="sm"
              variant="outline"
            />
            <ActionForm
              action={removeOutlookCalendar.bind(null, personal.id)}
              submit="Trennen"
              size="sm"
              variant="destructive"
              confirm="Deinen Outlook-Kalender trennen? Terminarten mit diesem Kalender gleichen danach nicht mehr mit Outlook ab."
            />
          </>
        ) : (
          <ConnectButton overview={overview} app="personal" />
        )}
      </Header>
      <AccordionContent>
        <div className="flex w-full flex-col gap-4 px-2">
          <DataTable
            columns={[
              "Mitarbeiter",
              "Postfach",
              "Status",
              "Zuletzt geprüft",
              "",
            ]}
            empty="Noch kein persönlicher Kalender verbunden."
            rowKeys={[
              ...(personal ? [personal.id] : []),
              ...(canManage ? others.map((c) => c.id) : []),
            ]}
            rows={calendarRows(
              [...(personal ? [personal] : []), ...(canManage ? others : [])],
              true
            )}
          />
          {canManage &&
            overview.calendars.some((c) => c.kind === "personal") && (
              <div className="flex justify-end">
                <ActionForm
                  action={disconnectOutlookApp.bind(null, "personal")}
                  submit="Alle persönlichen Kalender trennen"
                  size="sm"
                  variant="outline"
                  confirm="Die persönlichen Outlook-Kalender aller Mitarbeiter trennen? Bestehende Outlook-Termine bleiben erhalten."
                />
              </div>
            )}
        </div>
      </AccordionContent>
    </AccordionItem>
  )
}
