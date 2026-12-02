"use client"

import { Trash2Icon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useState, useTransition } from "react"
import { toast } from "sonner"

import { IconTip } from "@/components/icon-tip"
import type { MailRowDialogControls } from "@/components/stalwart/mail-row-actions"
import { MailStorageCheckout } from "@/components/stalwart/mail-storage-checkout"
import {
  confirmStorage,
  createMailboxPassword,
  previewStorage,
  readMailboxPasswords,
  rejectStorage,
  revokeMailboxPassword,
} from "@/components/stalwart/portal-mail-actions"
import { Badge } from "@/components/ui/badge"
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
import type { Schemas } from "@/lib/api"

export function MailboxPasswords({
  id,
  email,
  handle,
  finalFocus,
}: { id: string; email: string } & MailRowDialogControls) {
  const [open, setOpen] = useState(false)
  const [passwords, setPasswords] = useState<Schemas["MailboxAppPassword"][]>(
    []
  )
  const [description, setDescription] = useState("")
  const [secret, setSecret] = useState("")
  const [revoke, setRevoke] = useState<Schemas["MailboxAppPassword"]>()
  const [error, setError] = useState("")
  const [pending, start] = useTransition()

  return (
    <Dialog
      handle={handle}
      open={open}
      onOpenChange={(value) => {
        if (pending) return
        setOpen(value)
        setSecret("")
        setRevoke(undefined)
        setDescription("")
        setError("")
        if (value)
          start(async () => {
            const result = await readMailboxPasswords(id)
            if (result.ok) setPasswords(result.data?.items ?? [])
            else setError(result.error)
          })
      }}
    >
      <DialogContent finalFocus={finalFocus}>
        <DialogHeader>
          <DialogTitle>App-Passwörter</DialogTitle>
          <DialogDescription>{email}</DialogDescription>
        </DialogHeader>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        {secret && (
          <div className="space-y-2 rounded-lg border bg-muted/40 p-3">
            <Label htmlFor="new-mail-secret">
              Neues App-Passwort · einmal sichtbar
            </Label>
            <Input
              id="new-mail-secret"
              className="font-mono"
              value={secret}
              readOnly
              autoComplete="off"
            />
            <Button
              size="sm"
              variant="outline"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(secret)
                  toast.success("App-Passwort kopiert.")
                } catch {
                  toast.error(
                    "Kopieren fehlgeschlagen. Markiere das Passwort im Feld."
                  )
                }
              }}
            >
              Kopieren
            </Button>
          </div>
        )}
        {passwords.length > 0 && (
          <ul className="divide-y rounded-lg border px-3">
            {passwords.map((password) => (
              <li
                key={password.id}
                className="flex items-center justify-between gap-2 py-2 text-sm"
              >
                {password.description || "App-Passwort"}
                <IconTip label="App-Passwort widerrufen">
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    aria-label={`${password.description} widerrufen`}
                    disabled={pending}
                    onClick={() => setRevoke(password)}
                  >
                    <Trash2Icon aria-hidden />
                  </Button>
                </IconTip>
              </li>
            ))}
          </ul>
        )}
        {revoke ? (
          <div
            className="space-y-3"
            role="group"
            aria-label="Widerruf bestätigen"
          >
            <p className="text-sm">
              „{revoke.description}“ widerrufen? Das verbundene Gerät verliert
              den Zugang.
            </p>
            <DialogFooter>
              <Button variant="outline" onClick={() => setRevoke(undefined)}>
                Zurück
              </Button>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() =>
                  start(async () => {
                    setError("")
                    const result = await revokeMailboxPassword(id, revoke.id)
                    if (!result.ok) {
                      setError(result.error)
                      return
                    }
                    setPasswords((items) =>
                      items.filter((item) => item.id !== revoke.id)
                    )
                    setSecret("")
                    setRevoke(undefined)
                  })
                }
              >
                Widerrufen
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form
            className="space-y-3"
            onSubmit={(event) => {
              event.preventDefault()
              start(async () => {
                setError("")
                const result = await createMailboxPassword(id, description)
                if (!result.ok) {
                  setError(result.error)
                  return
                }
                if (result.data) {
                  const { id, description, secret } = result.data
                  setPasswords((items) => [...items, { id, description }])
                  setSecret(secret)
                  setDescription("")
                }
              })
            }}
          >
            <Label htmlFor="mail-app-description">Gerät oder App</Label>
            <Input
              id="mail-app-description"
              value={description}
              maxLength={80}
              required
              onChange={(event) => setDescription(event.target.value)}
            />
            <DialogFooter>
              <Button type="submit" disabled={pending || !description.trim()}>
                App-Passwort erstellen
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

const labels: Record<Schemas["MailboxStorageOrder"]["status"], string> = {
  requested: "Zur Freigabe",
  payment: "Zahlung ausstehend",
  available: "Zuweisbar",
  assigned: "Zuweisung ausstehend",
  applying: "Wird freigeschaltet",
  active: "Aktiv",
  rejected: "Abgelehnt",
  revoking: "Wird beendet",
  ended: "Beendet",
}

export function StorageOrders({
  storage,
  canSeeBilling,
}: {
  storage: Schemas["PortalMailStorage"]
  canSeeBilling: boolean
}) {
  if (!storage.orders.length) return null
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-medium">Speicherbuchungen</h2>
      <ul className="divide-y rounded-lg border bg-card">
        {storage.orders.map((order) => (
          <li
            key={order.id}
            className="flex flex-wrap items-center justify-between gap-3 p-3"
          >
            <div className="text-sm">
              <p className="font-medium">
                {order.packageName || "Speichererweiterung"}
              </p>
              <p className="text-muted-foreground">{order.mailboxEmail}</p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Badge
                variant={order.status === "active" ? "default" : "secondary"}
              >
                {labels[order.status]}
              </Badge>
              {canSeeBilling && order.invoiceId && (
                <Link
                  href="/billing/invoices?origin=subscription"
                  className="text-sm text-primary hover:underline"
                >
                  Abonnementrechnungen
                </Link>
              )}
              {storage.canApprove && order.status === "requested" && (
                <StorageCheckout order={order} canSeeBilling={canSeeBilling} />
              )}
            </div>
          </li>
        ))}
      </ul>
    </section>
  )
}

function StorageCheckout({
  order,
  canSeeBilling,
}: {
  order: Schemas["MailboxStorageOrder"]
  canSeeBilling: boolean
}) {
  const router = useRouter()
  const [quote, setQuote] = useState<Schemas["MailboxStorageQuote"]>()
  const [error, setError] = useState("")
  const [rejecting, setRejecting] = useState(false)
  const [open, setOpen] = useState(false)
  const [pending, start] = useTransition()
  function load() {
    start(async () => {
      setQuote(undefined)
      setError("")
      const result = await previewStorage(order.id)
      if (result.ok) setQuote(result.data)
      else setError(result.error)
    })
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (pending) return
        setRejecting(false)
        if (!value) {
          setOpen(false)
          return
        }
        setOpen(true)
        load()
      }}
    >
      <DialogTrigger render={<Button size="sm" variant="outline" />}>
        Zum Checkout
      </DialogTrigger>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Speicherpaket bestellen</DialogTitle>
          <DialogDescription>{order.mailboxEmail}</DialogDescription>
        </DialogHeader>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        {rejecting ? (
          <p className="text-sm">Diese Speicheranfrage ablehnen?</p>
        ) : (
          quote && (
            <MailStorageCheckout
              email={order.mailboxEmail}
              quote={quote}
              canSeeBilling={canSeeBilling}
            />
          )
        )}
        <DialogFooter>
          {rejecting ? (
            <>
              <Button
                variant="outline"
                disabled={pending}
                onClick={() => setRejecting(false)}
              >
                Zurück
              </Button>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() =>
                  start(async () => {
                    const result = await rejectStorage(order.id)
                    if (!result.ok) {
                      setError(result.error)
                      return
                    }
                    setOpen(false)
                    router.refresh()
                  })
                }
              >
                Anfrage ablehnen
              </Button>
            </>
          ) : (
            <>
              <Button
                variant="ghost"
                disabled={pending}
                onClick={() => setRejecting(true)}
              >
                Ablehnen
              </Button>
              {error && (
                <Button variant="outline" disabled={pending} onClick={load}>
                  Neu laden
                </Button>
              )}
              <Button
                disabled={!quote || quote.payment === "missing" || pending}
                onClick={() => {
                  if (!quote) return
                  start(async () => {
                    setError("")
                    const result = await confirmStorage(order.id, quote)
                    if (!result.ok) {
                      setError(result.error)
                      setQuote(undefined)
                      return
                    }
                    setOpen(false)
                    toast.success("Speicherpaket bestellt.")
                    router.refresh()
                  })
                }}
              >
                Zahlungspflichtig bestellen
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
