"use client"

import Link from "next/link"
import { useRouter } from "next/navigation"
import { useState, useTransition, type RefObject } from "react"
import { toast } from "sonner"

import {
  assignMailMarketplace,
  setPortalMailboxLicense,
} from "@/components/stalwart/portal-mail-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

export type MailboxLicenseMode = "license" | "revoke" | "addon"

export function MailboxLicenseDialog({
  id,
  email,
  current,
  licenses,
  addons,
  mode,
  onClose,
  finalFocus,
}: {
  id: string
  email: string
  current?: string
  licenses: { id: string; name: string }[]
  addons: { id: string; name: string }[]
  mode?: MailboxLicenseMode
  onClose: () => void
  finalFocus: RefObject<HTMLButtonElement | null>
}) {
  const router = useRouter()
  const [selected, setSelected] = useState("")
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  const options = mode === "addon" ? addons : licenses
  const title =
    mode === "addon"
      ? "Add-on hinzufügen"
      : mode === "revoke"
        ? "Lizenz entziehen"
        : current
          ? "Lizenz wechseln"
          : "Lizenz zuweisen"

  function close() {
    setSelected("")
    setError("")
    onClose()
  }

  return (
    <Dialog
      open={!!mode}
      onOpenChange={(value) => {
        if (!value && !pending) close()
      }}
    >
      <DialogContent finalFocus={finalFocus}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{email}</DialogDescription>
        </DialogHeader>
        {mode === "revoke" ? (
          <p className="text-sm text-muted-foreground">
            Das Postfach wird pausiert. Nachrichten bleiben erhalten. Die Lizenz
            wird wieder frei und das gebuchte Abonnement läuft weiter.
          </p>
        ) : options.length ? (
          <Select
            items={options.map(({ id, name }) => ({
              value: id,
              label: name,
            }))}
            value={selected || null}
            onValueChange={(value) => setSelected(value ?? "")}
          >
            <SelectTrigger
              aria-label={mode === "addon" ? "Add-on" : "Lizenz"}
              className="w-full"
            >
              <SelectValue placeholder="Gebuchtes Produkt auswählen" />
            </SelectTrigger>
            <SelectContent>
              {options.map(({ id, name }) => (
                <SelectItem key={id} value={id}>
                  {name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : (
          <p className="text-sm text-muted-foreground">
            {mode === "addon"
              ? "Es ist kein freies bezahltes Add-on verfügbar."
              : "Es ist keine freie freigegebene Postfachlizenz verfügbar."}
          </p>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          {mode !== "revoke" && !options.length ? (
            <Button nativeButton={false} render={<Link href="/marketplace" />}>
              Zum Marktplatz
            </Button>
          ) : (
            <Button
              variant={mode === "revoke" ? "destructive" : "default"}
              disabled={pending || (mode !== "revoke" && !selected)}
              onClick={() =>
                start(async () => {
                  setError("")
                  const result =
                    mode === "addon"
                      ? await assignMailMarketplace(selected, id)
                      : await setPortalMailboxLicense(
                          id,
                          mode === "revoke" ? null : selected
                        )
                  if (!result.ok) {
                    setError(result.error)
                    return
                  }
                  toast.success(
                    mode === "addon"
                      ? "Add-on zugewiesen. Das Speicherlimit wird aktualisiert."
                      : "Lizenzzuordnung gespeichert."
                  )
                  close()
                  router.refresh()
                })
              }
            >
              {title}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
