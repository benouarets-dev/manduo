"use client"

import { accept } from "./actions"
import { useInvitationToken } from "./accept-form"
import { ActionForm } from "@/components/action-form"
import { TextField } from "@/components/field"

export function DevAcceptForm() {
  const token = useInvitationToken()
  return (
    <ActionForm
      action={accept}
      submit="Einladung annehmen"
      onSuccess={() => window.location.replace("/")}
    >
      <input type="hidden" name="token" value={token} />
      <TextField
        name="subject"
        label="Entwicklungsidentität"
        hint="Frei wählbarer Name, zum Beispiel otto."
        maxLength={50}
        required
      />
    </ActionForm>
  )
}
