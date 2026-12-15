"use client"

import {
  CalendarDaysIcon,
  MailIcon,
  MessageSquareIcon,
  PhoneIcon,
  SearchIcon,
} from "lucide-react"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import {
  saveCustomerNote,
  searchCustomerContacts,
} from "@/components/customers/crm-actions"
import { OptionSelect } from "@/components/option-select"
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
import { Textarea } from "@/components/ui/textarea"
import type { ContactPage, CustomerAnalytics, Schemas } from "@/lib/api"

type Entry = CustomerAnalytics["timeline"][number]

export const contactTypes = {
  note: { label: "Notiz", filter: "Notizen", icon: MessageSquareIcon },
  call: { label: "Telefonat", filter: "Telefonate", icon: PhoneIcon },
  email: { label: "E-Mail", filter: "E-Mails", icon: MailIcon },
  meeting: { label: "Termin", filter: "Termine", icon: CalendarDaysIcon },
} as const

type ContactKind = keyof typeof contactTypes

function asLocalDateTime(date: Date) {
  const localDate = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return localDate.toISOString().slice(0, 16)
}

export function ContactEntryDialog({
  customerId,
  entry,
  contacts,
  close,
  saved,
}: {
  customerId: string
  entry?: Entry
  contacts: ContactPage
  close: () => void
  saved: (kind: ContactKind) => void
}) {
  const id = useId()
  const [kind, setKind] = useState((entry?.kind ?? "note") as ContactKind)
  const [date] = useState(() =>
    asLocalDateTime(new Date(entry?.createdAt ?? Date.now()))
  )
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")

  async function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving) return
    const form = new FormData(event.currentTarget)
    const date = String(form.get("date") ?? "")
    const input: Schemas["CustomerNoteInput"] = {
      kind,
      body: String(form.get("body") ?? ""),
      subject: String(form.get("subject") ?? ""),
      contactId: String(form.get("contact") ?? "") || null,
      occurredAt: date ? new Date(date).toISOString() : null,
    }
    setSaving(true)
    setError("")
    try {
      const result = await saveCustomerNote(
        customerId,
        entry?.noteId ?? null,
        input
      )
      if (!result.ok) {
        setError(result.error || "Eintrag konnte nicht gespeichert werden.")
        return
      }
      toast.success("Verlaufseintrag gespeichert.")
      saved(kind)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !saving) close()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {entry ? "Verlaufseintrag bearbeiten" : "Verlaufseintrag erfassen"}
          </DialogTitle>
        </DialogHeader>
        <form className="space-y-4" onSubmit={save}>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor={`${id}-kind`}>Kontaktart</Label>
              <OptionSelect
                id={`${id}-kind`}
                value={kind}
                onValueChange={(value) => setKind(value as ContactKind)}
              >
                {Object.entries(contactTypes).map(([key, { label }]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </OptionSelect>
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${id}-date`}>Zeitpunkt</Label>
              <Input
                id={`${id}-date`}
                name="date"
                type="datetime-local"
                required={kind !== "note"}
                defaultValue={date}
              />
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${id}-subject`}>Betreff</Label>
            <Input
              id={`${id}-subject`}
              name="subject"
              required={kind !== "note"}
              maxLength={200}
              defaultValue={entry?.subject}
            />
          </div>
          {(contacts.total > 0 || entry?.contactId) && (
            <ContactPersonField
              customerId={customerId}
              contacts={contacts}
              entry={entry}
            />
          )}
          <div className="space-y-2">
            <Label htmlFor={`${id}-body`}>Beschreibung</Label>
            <Textarea
              id={`${id}-body`}
              name="body"
              rows={4}
              maxLength={5000}
              required
              defaultValue={entry?.summary}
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
              disabled={saving}
              onClick={close}
            >
              Abbrechen
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "Speichere …" : "Speichern"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function ContactPersonField({
  customerId,
  contacts,
  entry,
}: {
  customerId: string
  contacts: ContactPage
  entry?: Entry
}) {
  const id = useId()
  const [selected, setSelected] = useState(entry?.contactId ?? "")
  const [search, setSearch] = useState("")
  const [pending, startTransition] = useTransition()
  const [results, setResults] = useState(contacts.items)
  const options = new Map(
    [...contacts.items, ...results].map((person) => [
      person.id,
      `${person.firstName} ${person.lastName}`,
    ])
  )
  if (entry?.contactId && !options.has(entry.contactId)) {
    options.set(entry.contactId, entry.contactName ?? "Ansprechpartner")
  }
  const visible = new Set(results.map((person) => person.id))
  if (selected) visible.add(selected)

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>Ansprechpartner</Label>
      {contacts.total > contacts.items.length && (
        <div className="flex items-center gap-2">
          <Input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            maxLength={200}
            aria-label="Ansprechpartner suchen"
            placeholder="Ansprechpartner suchen …"
          />
          <Button
            type="button"
            size="icon"
            variant="outline"
            disabled={pending}
            aria-label="Suchen"
            onClick={() =>
              startTransition(async () => {
                const result = await searchCustomerContacts(customerId, search)
                if (result.error) {
                  toast.error(result.error)
                  return
                }
                setResults((previous) => [
                  ...previous.filter(
                    (person) =>
                      person.id === selected &&
                      !result.items.some(({ id }) => id === selected)
                  ),
                  ...result.items,
                ])
              })
            }
          >
            <SearchIcon aria-hidden />
          </Button>
        </div>
      )}
      <OptionSelect
        id={id}
        name="contact"
        disabled={pending}
        value={selected}
        onValueChange={setSelected}
      >
        <option value="">Keine Zuordnung</option>
        {[...options]
          .filter(([value]) => visible.has(value))
          .map(([value, name]) => (
            <option key={value} value={value}>
              {name}
            </option>
          ))}
      </OptionSelect>
    </div>
  )
}
