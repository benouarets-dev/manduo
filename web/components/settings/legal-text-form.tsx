import { ActionForm } from "@/components/action-form"
import { TextAreaField } from "@/components/field"
import type { FormState } from "@/lib/form"

export function LegalTextForm({
  action,
  name,
  id,
  label,
  content,
  submit,
  required,
  hint,
}: {
  action: (state: FormState, form: FormData) => Promise<FormState>
  name: string
  id?: string
  label: string
  content: string
  submit: string
  required?: boolean
  hint?: string
}) {
  return (
    <ActionForm
      action={action}
      submit={submit}
      className="space-y-4 rounded-xl border bg-card p-4"
    >
      <TextAreaField
        name={name}
        id={id}
        label={label}
        defaultValue={content}
        className="min-h-56 font-mono"
        maxLength={20000}
        required={required}
        hint={hint}
      />
      <p className="text-xs text-muted-foreground">
        Markdown unterstützt Überschriften (<code>## Titel</code>), Fettdruck (
        <code>**Text**</code>), Listen (<code>- Punkt</code>) und Links (
        <code>[Titel](https://…)</code>).
      </p>
    </ActionForm>
  )
}
