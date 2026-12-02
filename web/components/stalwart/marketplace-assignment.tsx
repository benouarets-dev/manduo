"use client"

import { UserRoundPlusIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useId, useState, useTransition } from "react"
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
  DialogTrigger,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { StalwartMailbox } from "@/lib/api"

export type AssignmentChoice = {
  id: string
  label: string
  kind: "mailbox" | "storage_addon"
}

export function MarketplaceAssignment({
  choices,
  packageName,
  mailboxes,
}: {
  choices: AssignmentChoice[]
  packageName: string
  mailboxes: Pick<StalwartMailbox, "id" | "email">[]
}) {
  const router = useRouter()
  const labelId = useId()
  const bookingId = useId()
  const [open, setOpen] = useState(false)
  const [choiceId, setChoiceId] = useState("")
  const [selected, setSelected] = useState("")
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  const choice = choices.find(({ id }) => id === choiceId)
  const bookingItems = choices.map(({ id, label }) => ({ value: id, label }))
  const mailboxItems = mailboxes.map(({ id, email }) => ({
    value: id,
    label: email,
  }))

  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (pending) return
        setOpen(value)
        setChoiceId(choices.length === 1 ? choices[0].id : "")
        setSelected(mailboxes.length === 1 ? mailboxes[0].id : "")
        setError("")
      }}
    >
      <DialogTrigger render={<Button disabled={!choices.length} />}>
        <UserRoundPlusIcon aria-hidden /> Lizenz zuweisen
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Lizenz zuweisen</DialogTitle>
          <DialogDescription>{packageName}</DialogDescription>
        </DialogHeader>
        {choices.length > 1 && (
          <div className="space-y-2">
            <Label htmlFor={bookingId}>Tarif</Label>
            <Select
              items={bookingItems}
              value={choiceId || null}
              onValueChange={(value) => setChoiceId(value ?? "")}
            >
              <SelectTrigger id={bookingId} className="w-full">
                <SelectValue placeholder="Tarif auswählen" />
              </SelectTrigger>
              <SelectContent>
                {bookingItems.map(({ value, label }) => (
                  <SelectItem key={value} value={value}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )}
        {mailboxes.length > 0 ? (
          <div className="space-y-2">
            <Label htmlFor={labelId}>Postfach</Label>
            <Select
              items={mailboxItems}
              value={selected || null}
              onValueChange={(value) => setSelected(value ?? "")}
            >
              <SelectTrigger id={labelId} className="w-full">
                <SelectValue placeholder="Postfach auswählen" />
              </SelectTrigger>
              <SelectContent>
                {mailboxes.map((mailbox) => (
                  <SelectItem key={mailbox.id} value={mailbox.id}>
                    {mailbox.email}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">
            Für diese Lizenz ist kein geeignetes Postfach verfügbar.
          </p>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button
            disabled={pending || !selected || !choice}
            onClick={() =>
              start(async () => {
                setError("")
                if (!choice) return
                const result =
                  choice.kind === "mailbox"
                    ? await setPortalMailboxLicense(selected, choice.id)
                    : await assignMailMarketplace(choice.id, selected)
                if (!result.ok) {
                  setError(result.error)
                  return
                }
                setOpen(false)
                toast.success("Paket zugewiesen.")
                router.refresh()
              })
            }
          >
            Zuweisung bestätigen
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
