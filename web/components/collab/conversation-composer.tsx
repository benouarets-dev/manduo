"use client"

import { ArrowUpIcon, LockIcon, MessageSquareIcon } from "lucide-react"
import * as React from "react"
import { useFormStatus } from "react-dom"

import { ActionForm, useFormState } from "@/components/action-form"
import { CompactFileField } from "@/components/file-field"
import { IconTip } from "@/components/icon-tip"
import { IdempotencyKey } from "@/components/idempotency-key"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { FieldError } from "@/components/ui/field"
import { Spinner } from "@/components/ui/spinner"
import type { FormState } from "@/lib/form"
import { cn } from "@/lib/utils"

export function ConversationComposer({
  action,
  staff,
}: {
  action: (state: FormState, data: FormData) => Promise<FormState>
  staff: boolean
}) {
  const [internal, setInternal] = React.useState(false)
  const [revision, reset] = React.useReducer((revision) => revision + 1, 0)
  const sendLabel = internal ? "Notiz speichern" : "Nachricht senden"
  const visibilityToggle = staff ? (
    <Badge
      render={
        <button
          type="button"
          aria-pressed={internal}
          aria-label={
            internal
              ? "Aktuell: Interne Notiz. Klicken für Nachricht an Kunden"
              : "Aktuell: Nachricht an Kunden. Klicken für interne Notiz"
          }
          title={
            internal
              ? "Wechseln zu Nachricht an Kunden"
              : "Wechseln zu interner Notiz"
          }
        />
      }
      variant={internal ? "warning" : "default"}
      className={cn(
        "min-h-7 cursor-pointer border px-2.5 transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
        internal
          ? "border-kumo-warning/40 hover:border-kumo-warning/60"
          : "border-kumo-info/30 hover:border-kumo-info/50"
      )}
      onClick={() => setInternal((value) => !value)}
    >
      {internal ? (
        <>
          <LockIcon aria-hidden />
          Interne Notiz
        </>
      ) : (
        <>
          <MessageSquareIcon aria-hidden />
          Nachricht
        </>
      )}
    </Badge>
  ) : undefined
  return (
    <div className="shrink-0 bg-card px-3 pt-2 pb-3 sm:px-5 sm:pt-2 sm:pb-4">
      <ActionForm
        key={revision}
        action={action}
        submit={sendLabel}
        footer={false}
        onSuccess={reset}
        className="flex min-w-0 flex-col gap-2.5"
      >
        <IdempotencyKey />
        <input type="hidden" name="internal" value={internal ? "on" : ""} />
        <CompactFileField>
          {({ button, preview, dragging, dropProps }) => (
            <ComposerInput
              internal={internal}
              sendLabel={sendLabel}
              visibilityToggle={visibilityToggle}
              attachmentButton={button}
              attachmentPreview={preview}
              dragging={dragging}
              dropProps={dropProps}
            />
          )}
        </CompactFileField>
      </ActionForm>
    </div>
  )
}

function ComposerInput({
  internal,
  sendLabel,
  visibilityToggle,
  attachmentButton,
  attachmentPreview,
  dragging,
  dropProps,
}: {
  internal: boolean
  sendLabel: string
  visibilityToggle?: React.ReactNode
  attachmentButton?: React.ReactNode
  attachmentPreview?: React.ReactNode
  dragging?: boolean
  dropProps?: Pick<
    React.ComponentProps<"div">,
    "onDragEnter" | "onDragLeave" | "onDragOver" | "onDrop"
  >
}) {
  const { pending } = useFormStatus()
  const { errors } = useFormState()
  const [body, setBody] = React.useState("")
  const id = React.useId()
  return (
    <div
      {...dropProps}
      className={cn(
        "flex min-w-0 flex-col gap-2 rounded-[1.25rem] border border-transparent bg-zinc-100 p-2.5 transition-colors focus-within:border-ring/45 dark:bg-[#2c2c2c]",
        internal &&
          "border-kumo-warning/30 bg-kumo-warning-tint dark:bg-kumo-warning-tint",
        dragging && "border-kumo-info! bg-kumo-info-tint!"
      )}
    >
      {attachmentPreview}
      <textarea
        name="body"
        aria-label={internal ? "Interne Notiz" : "Nachricht"}
        aria-invalid={!!errors?.body}
        aria-describedby={errors?.body ? id : undefined}
        placeholder={
          internal ? "Interne Notiz schreiben …" : "Nachricht schreiben …"
        }
        rows={2}
        maxLength={10000}
        required
        value={body}
        onChange={(event) => setBody(event.target.value)}
        className="field-sizing-content max-h-48 min-h-12 w-full resize-none overflow-y-auto rounded-lg bg-transparent px-1 py-0.5 text-sm leading-relaxed text-foreground outline-none placeholder:text-muted-foreground"
      />
      {errors?.body && <FieldError id={id}>{errors.body}</FieldError>}
      <div className="flex flex-wrap items-center gap-2">
        {attachmentButton}
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
          {visibilityToggle}
          <IconTip label={sendLabel}>
            <Button
              type="submit"
              size="icon-sm"
              variant="ghost"
              aria-busy={pending}
              disabled={pending || !body.trim()}
              className="size-8 rounded-full bg-blue-700 text-white hover:bg-blue-600 hover:text-white disabled:opacity-50"
            >
              {pending ? <Spinner /> : <ArrowUpIcon aria-hidden />}
            </Button>
          </IconTip>
        </div>
      </div>
    </div>
  )
}
