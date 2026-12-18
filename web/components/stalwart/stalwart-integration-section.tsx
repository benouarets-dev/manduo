"use client"

import { FieldScope } from "@/components/ui/field-scope"
import { CheckCircle2Icon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { ActionForm } from "@/components/action-form"
import { secretField } from "@/components/field"
import { RequiredMark } from "@/components/required-mark"
import { SettingsCard, SettingsRow } from "@/components/settings-list"
import {
  disconnectStalwart,
  saveStalwartConfig,
  testStalwartConnection,
} from "@/components/stalwart/actions"
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { StalwartConfig } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

export function StalwartIntegrationSection({
  config,
}: {
  config: StalwartConfig
}) {
  const router = useRouter()
  const [configOpen, setConfigOpen] = React.useState(false)
  const [baseUrl, setBaseUrl] = React.useState(config.baseUrl || "")
  const [authMode, setAuthMode] = React.useState<"bearer" | "basic">(
    config.authMode === "basic" ? "basic" : "bearer"
  )
  const [username, setUsername] = React.useState(config.username || "admin")
  const [secret, setSecret] = React.useState("")
  const [defaultDomain, setDefaultDomain] = React.useState(
    config.defaultDomain || ""
  )
  const [webmailUrl, setWebmailUrl] = React.useState(config.webmailUrl || "")
  const [imapHost, setImapHost] = React.useState(config.imapHost || "")
  const [smtpHost, setSmtpHost] = React.useState(config.smtpHost || "")
  const [savingCfg, setSavingCfg] = React.useState(false)
  const [testing, setTesting] = React.useState(false)

  async function handleSaveConfig(e: React.FormEvent) {
    e.preventDefault()
    setSavingCfg(true)
    try {
      const res = await saveStalwartConfig({
        baseUrl: baseUrl.trim(),
        authMode,
        username: username.trim(),
        secret: secret.trim(),
        defaultDomain: defaultDomain.trim(),
        webmailUrl: webmailUrl.trim(),
        imapHost: imapHost.trim(),
        smtpHost: smtpHost.trim(),
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      setSecret("")
      setConfigOpen(false)
      toast.success("Stalwart-Konfiguration gespeichert.")
      router.refresh()
    } finally {
      setSavingCfg(false)
    }
  }

  async function handleTest() {
    setTesting(true)
    try {
      const res = await testStalwartConnection()
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      if (res.result.ok) {
        toast.success(res.result.message)
      } else {
        toast.error(res.result.message)
      }
      router.refresh()
    } finally {
      setTesting(false)
    }
  }

  function openSettings() {
    setBaseUrl(config.baseUrl)
    setAuthMode(config.authMode === "basic" ? "basic" : "bearer")
    setUsername(config.username || "admin")
    setSecret("")
    setDefaultDomain(config.defaultDomain)
    setWebmailUrl(config.webmailUrl)
    setImapHost(config.imapHost)
    setSmtpHost(config.smtpHost)
    setConfigOpen(true)
  }

  const hasError = Boolean(config.lastError || config.lastSyncError)
  return (
    <>
      <Accordion defaultValue={[]} multiple={false}>
        <AccordionItem value="stalwart">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 pr-2 pb-2 sm:flex-nowrap sm:pb-0">
            <AccordionTrigger className="gap-3 px-2 text-base font-semibold">
              <span>Stalwart</span>
              <Badge
                variant={
                  !config.connected
                    ? "outline"
                    : hasError
                      ? "destructive"
                      : "success"
                }
              >
                {!config.connected
                  ? "Nicht verbunden"
                  : hasError
                    ? "Fehler"
                    : "Verbunden"}
              </Badge>
            </AccordionTrigger>
            <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:pl-9 sm:ml-auto sm:justify-end">
              {config.connected && (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={testing}
                  onClick={handleTest}
                >
                  <CheckCircle2Icon aria-hidden />
                  {testing ? "Verbindung wird geprüft …" : "Verbindung testen"}
                </Button>
              )}
              <Button
                type="button"
                size="sm"
                variant={config.connected ? "outline" : "default"}
                onClick={openSettings}
              >
                {config.connected ? "Einstellungen" : "Verbinden"}
              </Button>
              {config.connected && (
                <ActionForm
                  action={disconnectStalwart}
                  submit="Trennen"
                  size="sm"
                  variant="destructive"
                  confirm="Stalwart trennen? Der automatische Abgleich von Domains und Postfächern wird beendet."
                />
              )}
            </div>
          </div>
          <AccordionContent>
            <div className="flex flex-col gap-3 px-2">
              {hasError && (
                <Alert variant="destructive">
                  <AlertTitle>Stalwart meldet einen Fehler</AlertTitle>
                  <AlertDescription>
                    {config.lastError && <p>{config.lastError}</p>}
                    {config.lastSyncError && <p>{config.lastSyncError}</p>}
                  </AlertDescription>
                </Alert>
              )}
              <SettingsCard>
                <SettingsRow label="Server-URL">
                  {config.baseUrl || "–"}
                </SettingsRow>
                <SettingsRow label="Letzter Verbindungstest">
                  {config.lastTestedAt
                    ? formatDateTime(config.lastTestedAt)
                    : "–"}
                </SettingsRow>
                <SettingsRow label="Letzter erfolgreicher Abgleich">
                  {config.lastSyncedAt
                    ? formatDateTime(config.lastSyncedAt)
                    : "–"}
                </SettingsRow>
                <SettingsRow label="Automatischer Abgleich">
                  {config.connected ? "Alle 15 Minuten" : "Inaktiv"}
                </SettingsRow>
              </SettingsCard>
            </div>
          </AccordionContent>
        </AccordionItem>
      </Accordion>

      <Dialog open={configOpen} onOpenChange={setConfigOpen}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {config.connected
                ? "Stalwart-Einstellungen"
                : "Stalwart verbinden"}
            </DialogTitle>
          </DialogHeader>
          <form onSubmit={handleSaveConfig} className="space-y-4">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <FieldScope className="space-y-1.5">
                <Label>Server-URL *</Label>
                <Input
                  required
                  value={baseUrl}
                  onChange={(e) => setBaseUrl(e.target.value)}
                  placeholder="https://mail.deinedomain.de:8080"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Authentifizierung</Label>
                <Select
                  value={authMode}
                  onValueChange={(v) =>
                    v && setAuthMode(v as "bearer" | "basic")
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="bearer">API-Token (Bearer)</SelectItem>
                    <SelectItem value="basic">
                      Admin-Benutzer &amp; Passwort (Basic)
                    </SelectItem>
                  </SelectContent>
                </Select>
              </FieldScope>
            </div>

            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {authMode === "basic" && (
                <FieldScope className="space-y-1.5">
                  <Label>Benutzername</Label>
                  <Input
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="admin"
                  />
                </FieldScope>
              )}
              <FieldScope className="space-y-1.5">
                <Label>
                  {authMode === "basic" ? "Passwort" : "API-Token"}{" "}
                  {config.hasSecret ? (
                    "(hinterlegt – leer lassen zum Beibehalten)"
                  ) : (
                    <RequiredMark />
                  )}
                </Label>
                <Input
                  type="password"
                  {...secretField}
                  required={!config.hasSecret}
                  value={secret}
                  onChange={(e) => setSecret(e.target.value)}
                  placeholder={
                    config.hasSecret ? "••••••••••••" : "Geheimnis eingeben"
                  }
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Standard-Domain (optional)</Label>
                <Input
                  value={defaultDomain}
                  onChange={(e) => setDefaultDomain(e.target.value)}
                  placeholder="kunde.de"
                />
              </FieldScope>
            </div>

            <div className="grid grid-cols-1 gap-4 pt-2 md:grid-cols-3">
              <FieldScope className="space-y-1.5">
                <Label>Webmail-URL (für Kundenportal)</Label>
                <Input
                  value={webmailUrl}
                  onChange={(e) => setWebmailUrl(e.target.value)}
                  placeholder="https://webmail.deinedomain.de"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>IMAP-Host (Anzeige im Portal)</Label>
                <Input
                  value={imapHost}
                  onChange={(e) => setImapHost(e.target.value)}
                  placeholder="mail.deinedomain.de (Port 993 SSL)"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>SMTP-Host (Anzeige im Portal)</Label>
                <Input
                  value={smtpHost}
                  onChange={(e) => setSmtpHost(e.target.value)}
                  placeholder="mail.deinedomain.de (Port 465 SSL)"
                />
              </FieldScope>
            </div>

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setConfigOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={savingCfg}>
                {savingCfg ? "Speichere…" : "Verbindung speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
