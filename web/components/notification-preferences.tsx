"use client"

import * as React from "react"
import { toast } from "sonner"

import {
  listNotificationPreferences,
  saveNotificationPreferences,
  type NotificationPreference,
} from "./notification-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"

const categories: Record<string, { label: string; hint: string }> = {
  billing: {
    label: "Rechnungen & Zahlungen",
    hint: "Zahlungseingang, überfällige Rechnungen, fällige Zahlungen und Skonto",
  },
  sales: {
    label: "Angebote & Aufträge",
    hint: "Freigaben, angenommene und abgelehnte Angebote",
  },
  contracts: {
    label: "Verträge",
    hint: "Kündigungsfristen, Verlängerungen, Signaturen",
  },
  tickets: { label: "Tickets", hint: "Neue Tickets aus E-Mails" },
  mail: {
    label: "E-Mail & Postfächer",
    hint: "Postfach fast voll, Abgleich fehlgeschlagen",
  },
  print: {
    label: "Druckservice",
    hint: "Neue Aufträge, Gateway offline, Verbrauchsmaterial",
  },
  websites: {
    label: "Websites",
    hint: "Website nicht erreichbar, SSL-Zertifikat läuft ab",
  },
  requests: {
    label: "Anfragen & Termine",
    hint: "Formular-Eingänge, Buchungen",
  },
  system: { label: "System", hint: "Alles Übrige" },
}

export function NotificationPreferencesDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [items, setItems] = React.useState<NotificationPreference[] | null>(
    null
  )
  const [saving, setSaving] = React.useState(false)

  // Der Dialog wird von außen geöffnet; dann einmal laden.
  const loaded = React.useRef(false)
  React.useEffect(() => {
    if (!open) {
      loaded.current = false
      return
    }
    if (loaded.current) return
    loaded.current = true
    void listNotificationPreferences().then((res) => {
      if (res) setItems(res)
      else toast.error("Die Einstellungen konnten nicht geladen werden.")
    })
  }, [open])

  function update(category: string, patch: Partial<NotificationPreference>) {
    setItems(
      (list) =>
        list?.map((p) => (p.category === category ? { ...p, ...patch } : p)) ??
        null
    )
  }

  async function save() {
    if (!items) return
    setSaving(true)
    const res = await saveNotificationPreferences(items)
    setSaving(false)
    if (res.error) {
      toast.error(res.error)
      return
    }
    toast.success("Einstellungen gespeichert.")
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Benachrichtigungen einstellen</DialogTitle>
          <DialogDescription>
            Wähle je Bereich, ob Meldungen in der Glocke erscheinen und ob du
            sie zusätzlich per E-Mail bekommst. E-Mails gehen über das
            allgemeine Outlook-Postfach raus.
          </DialogDescription>
        </DialogHeader>
        {items === null ? (
          <div className="flex justify-center py-8">
            <Spinner />
          </div>
        ) : (
          <div className="overflow-hidden rounded-lg border">
            <div className="grid grid-cols-[1fr_4.5rem_4.5rem] items-center border-b bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground">
              <span>Bereich</span>
              <span className="text-center">Glocke</span>
              <span className="text-center">E-Mail</span>
            </div>
            {items.map((p) => {
              const meta = categories[p.category] ?? {
                label: p.category,
                hint: "",
              }
              return (
                <div
                  key={p.category}
                  className="grid grid-cols-[1fr_4.5rem_4.5rem] items-center border-b px-3 py-2.5 last:border-b-0"
                >
                  <span className="min-w-0">
                    <span className="block text-sm font-medium">
                      {meta.label}
                    </span>
                    <span className="block truncate text-xs text-muted-foreground">
                      {meta.hint}
                    </span>
                  </span>
                  <span className="flex justify-center">
                    <Switch
                      checked={p.inApp}
                      onCheckedChange={(v) =>
                        update(p.category, { inApp: v === true })
                      }
                      aria-label={`${meta.label} in der Glocke`}
                    />
                  </span>
                  <span className="flex justify-center">
                    <Switch
                      checked={p.email}
                      onCheckedChange={(v) =>
                        update(p.category, { email: v === true })
                      }
                      aria-label={`${meta.label} per E-Mail`}
                    />
                  </span>
                </div>
              )
            })}
          </div>
        )}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Abbrechen
          </Button>
          <Button onClick={save} disabled={saving || items === null}>
            {saving && <Spinner />} Speichern
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
