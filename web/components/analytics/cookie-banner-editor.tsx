"use client"

import { CookieIcon, ShieldCheckIcon } from "lucide-react"
import * as React from "react"

import { ActionForm } from "@/components/action-form"
import { saveAnalyticsSite } from "@/components/analytics/actions"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { Badge } from "@/components/ui/badge"
import type { AnalyticsSite } from "@/lib/api"

export function CookieBannerEditor({
  site,
  writable,
}: {
  site: AnalyticsSite
  writable: boolean
}) {
  const [title, setTitle] = React.useState(site.bannerConfig.title)
  const [description, setDescription] = React.useState(
    site.bannerConfig.description
  )
  const [privacyUrl, setPrivacyUrl] = React.useState(
    site.bannerConfig.privacyUrl
  )
  const [acceptAllLabel, setAcceptAllLabel] = React.useState(
    site.bannerConfig.acceptAllLabel
  )
  const [rejectAllLabel, setRejectAllLabel] = React.useState(
    site.bannerConfig.rejectAllLabel
  )
  const [saveLabel, setSaveLabel] = React.useState(site.bannerConfig.saveLabel)
  const [position, setPosition] = React.useState(site.bannerConfig.position)
  const [bannerEnabled, setBannerEnabled] = React.useState(site.bannerEnabled)
  const [replayEnabled, setReplayEnabled] = React.useState(site.replayEnabled)
  const [previewAnalytics, setPreviewAnalytics] = React.useState(true)
  const [previewReplay, setPreviewReplay] = React.useState(false)
  const [previewMarketing, setPreviewMarketing] = React.useState(false)

  const positionClass =
    position === "bottom-left"
      ? "items-end justify-start"
      : position === "bottom-bar"
        ? "items-end justify-center"
        : "items-end justify-end"

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,460px)]">
      <div className="rounded-xl border bg-card p-5">
        <ActionForm
          action={saveAnalyticsSite.bind(null, site.id)}
          submit={
            writable ? "Cookie-Banner & Datenschutz speichern" : undefined
          }
        >
          <input type="hidden" name="name" value={site.name} />
          <input type="hidden" name="domain" value={site.domain} />
          <input
            type="hidden"
            name="replaySampleRate"
            value={String(site.replaySampleRate)}
          />

          <div className="grid gap-4 md:grid-cols-2">
            <TextField
              name="bannerTitle"
              label="Banner-Überschrift"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              disabled={!writable}
            />
            <TextField
              name="privacyUrl"
              label="Link zur Datenschutzerklärung"
              value={privacyUrl}
              onChange={(e) => setPrivacyUrl(e.target.value)}
              disabled={!writable}
            />
            <TextField
              name="acceptAllLabel"
              label="Button „Alle akzeptieren“"
              value={acceptAllLabel}
              onChange={(e) => setAcceptAllLabel(e.target.value)}
              disabled={!writable}
            />
            <TextField
              name="rejectAllLabel"
              label="Button „Nur notwendige“"
              value={rejectAllLabel}
              onChange={(e) => setRejectAllLabel(e.target.value)}
              disabled={!writable}
            />
            <TextField
              name="saveLabel"
              label="Button „Auswahl speichern“"
              value={saveLabel}
              onChange={(e) => setSaveLabel(e.target.value)}
              disabled={!writable}
            />
            <SelectField
              name="position"
              label="Position auf der Website"
              value={position}
              onValueChange={(value) =>
                setPosition(value as AnalyticsSite["bannerConfig"]["position"])
              }
              disabled={!writable}
            >
              <option value="bottom-right">Unten rechts (schwebend)</option>
              <option value="bottom-left">Unten links (schwebend)</option>
              <option value="bottom-bar">Volle Leiste am unteren Rand</option>
            </SelectField>
          </div>

          <TextAreaField
            name="bannerDescription"
            label="Hinweistext im Cookie-Banner"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            disabled={!writable}
          />

          <div className="grid gap-2.5 border-t pt-4 text-sm sm:grid-cols-2">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                name="bannerEnabled"
                checked={bannerEnabled}
                onChange={(e) => setBannerEnabled(e.target.checked)}
                disabled={!writable}
              />
              <span>Cookie-Banner über @manduo/sdk ausspielen</span>
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                name="cookielessDefault"
                defaultChecked={site.cookielessDefault}
                disabled={!writable}
              />
              <span>Cookieless-Standardmodus (ohne Cookie)</span>
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                name="respectDnt"
                defaultChecked={site.respectDnt}
                disabled={!writable}
              />
              <span>Do-Not-Track (DNT) des Browsers respektieren</span>
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                name="replayEnabled"
                checked={replayEnabled}
                onChange={(e) => setReplayEnabled(e.target.checked)}
                disabled={!writable}
              />
              <span>Kategorie „Session Replays“ im Banner anbieten</span>
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                name="replayMaskInputs"
                defaultChecked={site.replayMaskInputs}
                disabled={!writable}
              />
              <span>Alle Formular-Eingaben in Replays maskieren</span>
            </label>
          </div>
        </ActionForm>
      </div>

      {/* Live-Cookie-Banner-Vorschau */}
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span className="flex items-center gap-1.5 font-medium">
            <CookieIcon aria-hidden className="size-3.5" />
            Live-Vorschau (Banner v{site.bannerVersion})
          </span>
          <Badge variant={bannerEnabled ? "success" : "outline"}>
            {bannerEnabled ? "Aktiv" : "Deaktiviert"}
          </Badge>
        </div>

        <div
          className={`relative flex min-h-[420px] flex-col overflow-hidden rounded-xl border bg-gradient-to-br from-muted/30 via-background to-muted/60 p-4 ${positionClass}`}
        >
          {/* Angedeutete Website im Hintergrund */}
          <div
            aria-hidden
            className="pointer-events-none absolute inset-x-4 top-4 space-y-2.5 opacity-35"
          >
            <div className="flex items-center justify-between">
              <div className="h-3 w-24 rounded bg-muted-foreground/30" />
              <div className="flex gap-2">
                <div className="h-2.5 w-10 rounded bg-muted-foreground/25" />
                <div className="h-2.5 w-10 rounded bg-muted-foreground/25" />
                <div className="h-2.5 w-10 rounded bg-muted-foreground/25" />
              </div>
            </div>
            <div className="h-8 w-3/4 rounded bg-muted-foreground/20" />
            <div className="h-3 w-1/2 rounded bg-muted-foreground/15" />
          </div>

          {bannerEnabled ? (
            <div
              className={`relative z-10 mt-auto rounded-xl border bg-card p-4 text-xs shadow-lg ${
                position === "bottom-bar" ? "w-full" : "w-full max-w-[360px]"
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <h4 className="text-sm font-semibold">
                  {title || "Datenschutz & Cookies"}
                </h4>
                <ShieldCheckIcon
                  aria-hidden
                  className="size-4 shrink-0 text-primary"
                />
              </div>
              <p className="mt-1.5 leading-relaxed text-muted-foreground">
                {description || "Datenschutzhinweis …"}
              </p>

              <div className="mt-3 space-y-1.5 rounded-lg border bg-muted/30 p-2.5">
                <label className="flex items-center justify-between gap-2">
                  <span className="font-medium">Technisch notwendig</span>
                  <input type="checkbox" checked disabled />
                </label>
                <label className="flex cursor-pointer items-center justify-between gap-2">
                  <span>Anonyme Statistik (Analytics)</span>
                  <input
                    type="checkbox"
                    checked={previewAnalytics}
                    onChange={(e) => setPreviewAnalytics(e.target.checked)}
                  />
                </label>
                {replayEnabled && (
                  <label className="flex cursor-pointer items-center justify-between gap-2">
                    <span>Session Replays (maskiert)</span>
                    <input
                      type="checkbox"
                      checked={previewReplay}
                      onChange={(e) => setPreviewReplay(e.target.checked)}
                    />
                  </label>
                )}
                <label className="flex cursor-pointer items-center justify-between gap-2">
                  <span>Marketing</span>
                  <input
                    type="checkbox"
                    checked={previewMarketing}
                    onChange={(e) => setPreviewMarketing(e.target.checked)}
                  />
                </label>
              </div>

              <div className="mt-3 flex flex-wrap items-center gap-1.5">
                <span className="inline-flex rounded-md bg-primary px-2.5 py-1.5 text-[11px] font-medium text-primary-foreground">
                  {acceptAllLabel || "Alle akzeptieren"}
                </span>
                <span className="inline-flex rounded-md border bg-background px-2.5 py-1.5 text-[11px] font-medium">
                  {rejectAllLabel || "Nur notwendige"}
                </span>
                <span className="inline-flex rounded-md border bg-muted px-2.5 py-1.5 text-[11px] font-medium">
                  {saveLabel || "Auswahl speichern"}
                </span>
              </div>

              {privacyUrl && (
                <p className="mt-2 text-[11px] text-muted-foreground underline">
                  Datenschutzerklärung ({privacyUrl})
                </p>
              )}
            </div>
          ) : (
            <div className="relative z-10 m-auto rounded-lg border border-dashed bg-card/80 p-4 text-center text-xs text-muted-foreground">
              Cookie-Banner ist deaktiviert. Es wird nur
              cookieless-Basisstatistik ohne Banner erfasst.
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
