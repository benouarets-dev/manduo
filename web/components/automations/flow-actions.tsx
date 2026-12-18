"use client"

import { ConfirmAction } from "@/components/confirm-action"
import { KeyRoundIcon, PlayIcon, Trash2Icon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import type { Schemas } from "@/lib/api"

import {
  deleteAutomation,
  rotateAutomationCredentials,
  runAutomation,
  setAutomationActive,
} from "./actions"
import { CredentialsDialog, type Credentials } from "./flow-editor"

export function ActiveSwitch({
  flow,
  label = true,
}: {
  flow: Pick<Schemas["Automation"], "id" | "active" | "name">
  label?: boolean
}) {
  const [pending, startTransition] = useTransition()
  return (
    <label className="flex items-center gap-2 text-sm">
      <Switch
        checked={flow.active}
        disabled={pending}
        aria-label={`${flow.name} aktiv`}
        onCheckedChange={(active) =>
          startTransition(async () => {
            const result = await setAutomationActive(flow.id, active)
            if (!result.ok) toast.error(result.error)
            else toast.success(active ? "Flow aktiviert." : "Flow pausiert.")
          })
        }
      />
      {label && (flow.active ? "Aktiv" : "Pausiert")}
    </label>
  )
}

export function FlowActions({
  flow,
  apiOrigin,
  sample,
}: {
  flow: Schemas["Automation"]
  apiOrigin: string
  sample: string
}) {
  const id = useId()
  const router = useRouter()
  const [runOpen, setRunOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [input, setInput] = useState(sample)
  const [error, setError] = useState("")
  const [credentials, setCredentials] = useState<Credentials | null>(null)
  const [pending, startTransition] = useTransition()

  return (
    <>
      <ActiveSwitch flow={flow} />
      <Button variant="outline" onClick={() => setRunOpen(true)}>
        <PlayIcon aria-hidden /> Testlauf
      </Button>
      <ConfirmAction
        title="Zugangsdaten erneuern?"
        confirm="Ein neues Geheimnis wird erzeugt. Die bisherigen Zugangsdaten und eine bestehende Webhook-Adresse werden ungültig."
        confirmLabel="Neu erzeugen"
        pending={pending}
        onConfirm={() =>
          startTransition(async () => {
            const result = await rotateAutomationCredentials(flow.id)
            if (!result.ok) toast.error(result.error)
            else
              setCredentials({
                hookToken: result.data.hookToken,
                secret: result.data.secret,
              })
          })
        }
      >
        <KeyRoundIcon aria-hidden /> Zugangsdaten erneuern
      </ConfirmAction>
      <Button
        variant="ghost"
        size="icon"
        aria-label="Flow löschen"
        onClick={() => setDeleteOpen(true)}
      >
        <Trash2Icon aria-hidden />
      </Button>

      <Dialog open={runOpen} onOpenChange={(o) => !pending && setRunOpen(o)}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>Testlauf starten</DialogTitle>
            <DialogDescription>
              Startet den Flow sofort mit dieser Eingabe, auch wenn er pausiert
              ist. Aktionen werden wirklich ausgeführt.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor={`${id}-input`}>Eingabe als JSON</Label>
            <Textarea
              id={`${id}-input`}
              rows={10}
              value={input}
              spellCheck={false}
              className="font-mono text-xs"
              onChange={(e) => setInput(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">
              Die Felder stehen als <code>trigger.&lt;feld&gt;</code> und unter{" "}
              <code>trigger.data</code> bereit.
            </p>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button
              disabled={pending}
              onClick={() =>
                startTransition(async () => {
                  const result = await runAutomation(flow.id, input)
                  if (!result.ok) {
                    setError(result.error)
                    return
                  }
                  setError("")
                  setRunOpen(false)
                  toast.success(
                    "Lauf eingeplant. Das Ergebnis erscheint gleich unten."
                  )
                  setTimeout(() => router.refresh(), 2500)
                })
              }
            >
              <PlayIcon aria-hidden /> Starten
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={deleteOpen}
        onOpenChange={(o) => !pending && setDeleteOpen(o)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Flow löschen?</DialogTitle>
            <DialogDescription>
              „{flow.name}“ und alle Läufe werden endgültig gelöscht. Eine
              Webhook-Adresse ist danach nicht mehr erreichbar.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="destructive"
              disabled={pending}
              onClick={() =>
                startTransition(async () => {
                  const result = await deleteAutomation(flow.id)
                  if (!result.ok) {
                    toast.error(result.error)
                    return
                  }
                  toast.success("Flow gelöscht.")
                  router.replace("/automations")
                })
              }
            >
              Löschen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <CredentialsDialog
        credentials={credentials}
        apiOrigin={apiOrigin}
        onClose={() => setCredentials(null)}
      />
    </>
  )
}
