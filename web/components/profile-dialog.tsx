"use client"

import { ActionForm } from "@/components/action-form"
import { TextField } from "@/components/field"
import { updateProfile } from "@/components/profile-actions"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

export type Profile = {
  name: string
  email: string
  phone: string
  jobTitle: string
}

/** Eigene Angaben; Telefon und Position füllen auch die Platzhalter der E-Mail-Signaturen. */
export function ProfileDialog({
  profile,
  open,
  onOpenChange,
}: {
  profile: Profile
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Profil bearbeiten</DialogTitle>
          <DialogDescription>
            Name und Kontaktdaten erscheinen in Dokumenten, Signaturen und
            Benachrichtigungen. Die Anmeldung selbst bleibt unverändert.
          </DialogDescription>
        </DialogHeader>
        <ActionForm
          action={updateProfile}
          submit="Speichern"
          onSuccess={() => onOpenChange(false)}
        >
          <TextField
            name="displayName"
            label="Name"
            autoComplete="name"
            defaultValue={profile.name}
            maxLength={120}
            required
          />
          <TextField
            name="email"
            label="E-Mail"
            autoComplete="email"
            type="email"
            defaultValue={profile.email}
            required
          />
          <TextField
            name="phone"
            label="Telefon"
            autoComplete="tel"
            type="tel"
            defaultValue={profile.phone}
            maxLength={50}
          />
          <TextField
            name="jobTitle"
            label="Position"
            defaultValue={profile.jobTitle}
            maxLength={100}
          />
        </ActionForm>
      </DialogContent>
    </Dialog>
  )
}
