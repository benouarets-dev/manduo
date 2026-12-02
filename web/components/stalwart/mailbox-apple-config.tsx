"use client"

import { DownloadIcon, LockKeyholeIcon } from "lucide-react"
import { useState, useTransition } from "react"

import type { MailRowDialogControls } from "@/components/stalwart/mail-row-actions"
import { SecretValue } from "@/components/secret-value"
import { createMailboxPassword } from "@/components/stalwart/portal-mail-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { appleMailProfile } from "@/lib/apple-mail-profile"

export function MailboxAppleConfig({
  id,
  email,
  displayName,
  imapHost,
  smtpHost,
  handle,
  finalFocus,
}: Parameters<typeof appleMailProfile>[0] & MailRowDialogControls) {
  const [open, setOpen] = useState(false)
  const [secret, setSecret] = useState("")
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  const ready = Boolean(imapHost && smtpHost)

  function downloadProfile() {
    const profile = appleMailProfile({
      id,
      email,
      displayName,
      imapHost,
      smtpHost,
    })
    const url = URL.createObjectURL(
      new Blob([profile], { type: "application/x-apple-aspen-config" })
    )
    const link = document.createElement("a")
    link.href = url
    link.download = `manduo-${email}.mobileconfig`
    document.body.append(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  return (
    <Dialog
      handle={handle}
      open={open}
      onOpenChange={(value) => {
        if (pending) return
        setOpen(value)
        setError("")
        setSecret("")
      }}
    >
      <DialogContent finalFocus={finalFocus}>
        <DialogHeader>
          <DialogTitle>Apple Mail einrichten</DialogTitle>
          <DialogDescription>{email}</DialogDescription>
        </DialogHeader>
        {ready ? (
          <p className="text-sm text-muted-foreground">
            Öffne das Profil auf deinem iPhone, iPad oder Mac. Apple Mail
            fragt nach deinem Postfachpasswort oder einem App-Passwort.
          </p>
        ) : (
          <p className="text-sm text-muted-foreground">
            Die IMAP- und SMTP-Server müssen zuerst in der Stalwart-Integration
            hinterlegt werden.
          </p>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">{error}</p>
        )}
        {secret && (
          <div className="space-y-2 rounded-lg border bg-muted/40 p-3">
            <p className="text-sm font-medium">Neues App-Passwort · einmal sichtbar</p>
            <SecretValue value={secret} label="Neues App-Passwort für Apple Mail" />
          </div>
        )}
        {ready && (
          <DialogFooter>
            {secret ? (
              <Button onClick={downloadProfile}>
                <DownloadIcon aria-hidden />
                Profil herunterladen
              </Button>
            ) : (
              <>
                <Button
                  variant="outline"
                  disabled={pending}
                  onClick={downloadProfile}
                >
                  <DownloadIcon aria-hidden />
                  Ohne App-Passwort
                </Button>
                <Button
                  disabled={pending}
                  onClick={() => {
                    setError("")
                    start(async () => {
                      const result = await createMailboxPassword(id, "Apple Mail")
                      if (result.ok && result.data?.secret) {
                        setSecret(result.data.secret)
                      } else {
                        setError(result.ok ? "Das App-Passwort fehlt." : result.error)
                      }
                    })
                  }}
                >
                  <LockKeyholeIcon aria-hidden />
                  {pending ? "App-Passwort wird erstellt …" : "Mit App-Passwort"}
                </Button>
              </>
            )}
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}
