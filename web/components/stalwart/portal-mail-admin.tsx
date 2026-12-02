"use client"

import { PlusIcon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useState, useTransition } from "react"

import type { MailRowDialogControls } from "@/components/stalwart/mail-row-actions"
import { SecretValue } from "@/components/secret-value"
import {
  createPortalMailbox,
  resetPortalMailboxPassword,
} from "@/components/stalwart/portal-mail-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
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
import type { Schemas, StalwartDomain } from "@/lib/api"

function NewPassword({
  credentials,
}: {
  credentials: Schemas["PortalMailboxCredential"]
}) {
  return (
    <div className="space-y-3 rounded-lg border bg-muted/30 p-4">
      <p className="text-sm font-medium">{credentials.email}</p>
      <p className="text-sm text-muted-foreground">
        Kopiere das Hauptpasswort jetzt. Nach dem Schließen wird es nicht erneut
        angezeigt.
      </p>
      <SecretValue label="Neues Hauptpasswort" value={credentials.secret} />
    </div>
  )
}

export function PortalMailboxCreate({
  domains,
  available,
  subscriptionId,
}: {
  domains: StalwartDomain[]
  available: number
  subscriptionId?: string
}) {
  const router = useRouter()
  const domainOptions = domains.filter((domain) => domain.status === "active")
  const [open, setOpen] = useState(false)
  const [domainId, setDomainId] = useState("")
  const [localPart, setLocalPart] = useState("")
  const [displayName, setDisplayName] = useState("")
  const [credentials, setCredentials] =
    useState<Schemas["PortalMailboxCredential"]>()
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  const hasLicense = available > 0

  function changeOpen(value: boolean) {
    if (pending) return
    setOpen(value)
    setCredentials(undefined)
    setError("")
    setLocalPart("")
    setDisplayName("")
    setDomainId(domainOptions.length === 1 ? domainOptions[0].id : "")
    if (!value && credentials) router.refresh()
  }

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogTrigger
        render={
          <Button
            variant={subscriptionId ? "outline" : "default"}
            size={subscriptionId ? "sm" : "default"}
          />
        }
      >
        <PlusIcon aria-hidden /> Postfach anlegen
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {credentials ? "Postfach angelegt" : "Neues Postfach"}
          </DialogTitle>
          <DialogDescription>
            {credentials
              ? "Eine Lizenz ist diesem Postfach zugewiesen."
              : hasLicense
                ? available === 1
                  ? "Eine Postfachlizenz ist frei."
                  : `${available} Postfachlizenzen sind frei.`
                : "Für die Anlage wird eine freie Postfachlizenz benötigt."}
          </DialogDescription>
        </DialogHeader>
        {credentials ? (
          <>
            <NewPassword credentials={credentials} />
            <DialogFooter>
              <Button onClick={() => changeOpen(false)}>Fertig</Button>
            </DialogFooter>
          </>
        ) : !hasLicense ? (
          <>
            <p className="text-sm text-muted-foreground">
              Aktuell ist keine Postfachlizenz verfügbar. Prüfe deine Lizenzen
              oder buche ein Postfachpaket im Marktplatz.
            </p>
            <DialogFooter>
              <Button
                variant="outline"
                nativeButton={false}
                render={
                  <Link href="/licenses" onClick={() => changeOpen(false)} />
                }
              >
                Lizenzen ansehen
              </Button>
              <Button nativeButton={false} render={<Link href="/marketplace" />}>
                Zum Marktplatz
              </Button>
            </DialogFooter>
          </>
        ) : domainOptions.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Dem Kundenkonto ist noch keine aktive E-Mail-Domain zugeordnet.
          </p>
        ) : (
          <form
            className="space-y-4"
            onSubmit={(event) => {
              event.preventDefault()
              if (!domainId || !localPart.trim() || pending) return
              start(async () => {
                setError("")
                const result = await createPortalMailbox({
                  domainId,
                  subscriptionId,
                  localPart,
                  displayName,
                })
                if (result.ok) setCredentials(result.data)
                else setError(result.error)
              })
            }}
          >
            <div className="space-y-2">
              <Label htmlFor="mailbox-domain">Domain</Label>
              <Select
                value={domainId}
                onValueChange={(value) => setDomainId(value ?? "")}
              >
                <SelectTrigger id="mailbox-domain" className="w-full">
                  <SelectValue placeholder="Domain auswählen" />
                </SelectTrigger>
                <SelectContent>
                  {domainOptions.map((domain) => (
                    <SelectItem key={domain.id} value={domain.id}>
                      {domain.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="mailbox-local-part">Name vor dem @</Label>
              <Input
                id="mailbox-local-part"
                value={localPart}
                autoCapitalize="none"
                spellCheck={false}
                maxLength={64}
                required
                onChange={(event) => setLocalPart(event.target.value)}
                placeholder="z. B. team"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="mailbox-display-name">
                Anzeigename (optional)
              </Label>
              <Input
                id="mailbox-display-name"
                value={displayName}
                maxLength={120}
                onChange={(event) => setDisplayName(event.target.value)}
              />
            </div>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                disabled={pending}
                onClick={() => changeOpen(false)}
              >
                Abbrechen
              </Button>
              <Button
                type="submit"
                disabled={pending || !domainId || !localPart.trim()}
              >
                {pending ? "Postfach wird angelegt …" : "Postfach anlegen"}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function PortalMailboxReset({
  id,
  email,
  handle,
  finalFocus,
}: {
  id: string
  email: string
} & MailRowDialogControls) {
  const [open, setOpen] = useState(false)
  const [credentials, setCredentials] =
    useState<Schemas["PortalMailboxCredential"]>()
  const [error, setError] = useState("")
  const [pending, start] = useTransition()

  function changeOpen(value: boolean) {
    if (pending) return
    setOpen(value)
    setCredentials(undefined)
    setError("")
  }

  return (
    <Dialog handle={handle} open={open} onOpenChange={changeOpen}>
      <DialogContent finalFocus={finalFocus}>
        <DialogHeader>
          <DialogTitle>
            {credentials
              ? "Hauptpasswort zurückgesetzt"
              : "Hauptpasswort zurücksetzen"}
          </DialogTitle>
          <DialogDescription>{email}</DialogDescription>
        </DialogHeader>
        {credentials ? (
          <>
            <NewPassword credentials={credentials} />
            <DialogFooter>
              <Button onClick={() => changeOpen(false)}>Fertig</Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <p className="text-sm text-muted-foreground">
              Stalwart ersetzt das bisherige Hauptpasswort. Verbundene
              OAuth-Apps müssen sich erneut anmelden. Gib das neue Passwort über
              einen sicheren Kanal an die Person mit Zugriff auf das Postfach
              weiter.
            </p>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <DialogFooter>
              <Button
                variant="outline"
                disabled={pending}
                onClick={() => changeOpen(false)}
              >
                Abbrechen
              </Button>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() =>
                  start(async () => {
                    setError("")
                    const result = await resetPortalMailboxPassword(id)
                    if (result.ok) setCredentials(result.data)
                    else setError(result.error)
                  })
                }
              >
                Passwort zurücksetzen
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
