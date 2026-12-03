import { AppWindowIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { saveAnalyticsSite } from "@/components/analytics/actions"
import { MonitorBadge } from "@/components/analytics/website-monitor"
import { WebsiteRowMenu } from "@/components/analytics/website-row-menu"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { CheckboxField, TextField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import {
  api,
  type AnalyticsSite,
  type Me,
  type WebsiteMonitor,
} from "@/lib/api"
import { canManage, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Websites" }

/** Websites des Mandanten: Site-Key für das @manduo/sdk, Analytics und Cookie-Banner. */
export default async function Page() {
  const [me, sitesRes, monitorsRes] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: AnalyticsSite[] }>("/v1/analytics/sites"),
    optionalFeature(api<{ items: WebsiteMonitor[] }>("/v1/analytics/monitors")),
  ])
  const monitors = new Map((monitorsRes?.items ?? []).map((m) => [m.siteId, m]))
  const writable = canManage(me)
  const sites = sitesRes.items

  return (
    <>
      <PageHeader
        icon={AppWindowIcon}
        title="Websites"
        info="Jede Website erhält einen eigenen Site-Key für das @manduo/sdk. Darüber laufen Analytics, Funnels, Session Replays und das Cookie-Banner."
      >
        {writable && (
          <CreateDialog
            trigger="Website anlegen"
            title="Neue Website"
            action={saveAnalyticsSite.bind(null, null)}
            submit="Anlegen"
            sections={[
              {
                value: "website",
                label: "Website",
                content: (
                  <div className="grid gap-4 md:grid-cols-2">
                    <TextField
                      name="name"
                      label="Bezeichnung"
                      placeholder="z. B. Firmenwebsite"
                      maxLength={120}
                      required
                    />
                    <TextField
                      name="domain"
                      label="Domain"
                      placeholder="z. B. benouarets.digital"
                      maxLength={160}
                      required
                    />
                  </div>
                ),
              },
              {
                value: "privacy",
                label: "Datenschutz",
                content: (
                  <div className="grid gap-3">
                    <CheckboxField
                      name="cookielessDefault"
                      label="Cookieless-Standardmodus (anonymer Tages-Hash ohne Cookie)"
                      defaultChecked
                    />
                    <CheckboxField
                      name="respectDnt"
                      label="Do-Not-Track (DNT) des Browsers respektieren"
                      defaultChecked
                    />
                    <CheckboxField
                      name="bannerEnabled"
                      label="DSGVO-Cookie-Banner über @manduo/sdk ausspielen"
                      defaultChecked
                    />
                  </div>
                ),
              },
              {
                value: "replays",
                label: "Session Replays",
                content: (
                  <div className="grid gap-3">
                    <CheckboxField
                      name="replayEnabled"
                      label="Session Replays nach Einwilligung aufzeichnen"
                    />
                    <CheckboxField
                      name="replayMaskInputs"
                      label="Formular-Eingaben in Session Replays automatisch maskieren"
                      defaultChecked
                    />
                    <TextField
                      name="replaySampleRate"
                      label="Replay-Sample-Rate (%)"
                      type="number"
                      min={0}
                      max={100}
                      defaultValue="25"
                    />
                  </div>
                ),
              },
            ]}
          />
        )}
      </PageHeader>
      <DataTable
        columns={[
          "Website",
          "Erreichbarkeit",
          "Site-Key",
          "Datenschutz & Modi",
          "Banner",
          "",
        ]}
        empty="Noch keine Websites angelegt."
        rows={sites.map((s) => [
          <div key="n" className="flex flex-col">
            <Link
              href={`/websites/${encodeURIComponent(s.id)}/analytics`}
              className="font-medium text-kumo-link hover:underline"
            >
              {s.name}
            </Link>
            <span className="text-xs text-muted-foreground">{s.domain}</span>
          </div>,
          <MonitorBadge key="up" monitor={monitors.get(s.id)} />,
          <code key="k" className="font-mono text-xs">
            {s.siteKey}
          </code>,
          <div key="m" className="flex flex-wrap gap-1">
            {s.cookielessDefault && <Badge variant="outline">Cookieless</Badge>}
            {s.respectDnt && <Badge variant="outline">DNT</Badge>}
            {s.replayEnabled && (
              <Badge variant="secondary">Replay {s.replaySampleRate}%</Badge>
            )}
          </div>,
          <Link
            key="b"
            href={`/websites/${encodeURIComponent(s.id)}/cookies`}
            className="text-xs underline-offset-4 hover:underline"
          >
            {s.bannerEnabled ? `Aktiv (v${s.bannerVersion})` : "Aus"}
          </Link>,
          <div key="actions" className="flex justify-end">
            <WebsiteRowMenu
              id={s.id}
              name={s.name}
              canDelete={writable}
              monitor={monitors.get(s.id)}
            />
          </div>,
        ])}
      />
    </>
  )
}
