"use client"

import * as React from "react"
import { useFormStatus } from "react-dom"
import { toast } from "sonner"

import { IconTip } from "@/components/icon-tip"
import { SecretValue } from "@/components/secret-value"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import type { FormState } from "@/lib/form"

type ButtonProps = React.ComponentProps<typeof Button>

const FormStateContext = React.createContext<FormState>({})

/** Feldfehler und Eingaben des letzten Absendens. */
export const useFormState = () => React.useContext(FormStateContext)

export function SubmitButton({
  children,
  pendingLabel,
  variant,
  size,
  icon,
}: {
  children: React.ReactNode
  pendingLabel?: string
  variant?: ButtonProps["variant"]
  size?: ButtonProps["size"]
  /** Icon-only button; `children` (a string) becomes its tooltip. */
  icon?: React.ReactNode
}) {
  const { pending } = useFormStatus()
  if (icon) {
    return (
      <IconTip label={String(children)}>
        <Button
          type="submit"
          disabled={pending}
          focusableWhenDisabled
          aria-busy={pending}
          aria-label={String(children)}
          variant="ghost"
          size="icon-sm"
        >
          {pending ? <Spinner /> : icon}
        </Button>
      </IconTip>
    )
  }
  return (
    <Button
      type="submit"
      disabled={pending}
      focusableWhenDisabled
      aria-busy={pending}
      variant={variant}
      size={size}
    >
      {pending && <Spinner />}
      {pending ? (pendingLabel ?? "Speichern …") : children}
    </Button>
  )
}

/** Submit button that asks first (actions that cannot be undone). */
function ConfirmButton({
  children,
  confirm,
  form,
  variant,
  size,
  icon,
  confirmVariant = "destructive",
}: {
  confirmVariant?: ButtonProps["variant"]
  children: React.ReactNode
  confirm: string
  form: React.RefObject<HTMLFormElement | null>
  variant?: ButtonProps["variant"]
  size?: ButtonProps["size"]
  icon?: React.ReactNode
}) {
  const { pending } = useFormStatus()
  const [open, setOpen] = React.useState(false)
  const trigger = icon ? (
    <IconTip label={String(children)}>
      <AlertDialogTrigger
        render={
          <Button
            type="button"
            disabled={pending}
            focusableWhenDisabled
            variant="ghost"
            size="icon-sm"
          />
        }
      >
        {pending ? <Spinner /> : icon}
      </AlertDialogTrigger>
    </IconTip>
  ) : (
    <AlertDialogTrigger
      render={
        <Button
          type="button"
          disabled={pending}
          focusableWhenDisabled
          variant={variant}
          size={size}
        />
      }
    >
      {pending && <Spinner />}
      {children}
    </AlertDialogTrigger>
  )
  return (
    <AlertDialog open={open} onOpenChange={setOpen}>
      {trigger}
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Wirklich fortfahren?</AlertDialogTitle>
          <AlertDialogDescription>{confirm}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Abbrechen</AlertDialogCancel>
          <AlertDialogAction
            variant={confirmVariant}
            onClick={() => {
              setOpen(false)
              form.current?.requestSubmit()
            }}
          >
            {children}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

/**
 * Formular mit Server Action: Ladezustand, Fehler des letzten Absendens und Toast bei Erfolg.
 * Mit `confirm` wird vorher nachgefragt.
 */
export function ActionForm({
  action,
  children,
  submit,
  className,
  onSuccess,
  variant,
  size,
  icon,
  confirm,
  confirmVariant,
  onError,
  footer,
  success = "Gespeichert.",
  ...props
}: {
  action: (state: FormState, formData: FormData) => Promise<FormState>
  children?: React.ReactNode
  submit: React.ReactNode
  className?: string
  onSuccess?: () => void
  variant?: ButtonProps["variant"]
  size?: ButtonProps["size"]
  /** Reine Icon-Schaltfläche mit `submit` als Tooltip. */
  icon?: React.ReactNode
  confirm?: string
  confirmVariant?: ButtonProps["variant"]
  onError?: (state: FormState) => void
  /** Ersetzt die Schaltfläche zum Absenden. */
  footer?: React.ReactNode
  /** Meldung nach erfolgreichem Absenden. */
  success?: string
} & Pick<React.ComponentProps<"form">, "id" | "onSubmit" | "noValidate">) {
  const form = React.useRef<HTMLFormElement>(null)
  const keepFilesOnReset = React.useRef(false)
  const [state, formAction, submitting] = React.useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await action(previous, formData)
      keepFilesOnReset.current =
        !result.ok &&
        formData
          .getAll("file")
          .some((value) => value instanceof File && value.size > 0)
      if (result.ok && result.secret) {
        // Bleibt geöffnet, damit der Wert kopiert werden kann.
      } else if (result.ok) {
        toast.success(success)
        onSuccess?.()
      } else {
        onError?.(result)
      }
      return result
    },
    {}
  )
  // Pflichtfelder & Co. prüft der Browser; die Meldung erscheint wie ein Serverfehler am Feld
  // statt als flüchtige Sprechblase.
  const [clientErrors, setClientErrors] = React.useState<
    Record<string, string>
  >({})
  const firstInvalid = React.useRef<Element | null>(null)
  const value = React.useMemo(
    () =>
      Object.keys(clientErrors).length === 0
        ? state
        : { ...state, errors: { ...state.errors, ...clientErrors } },
    [state, clientErrors]
  )
  function clear(event: React.SyntheticEvent) {
    const name = (event.target as HTMLInputElement).name
    if (name && clientErrors[name]) {
      setClientErrors((all) => {
        const next = { ...all }
        delete next[name]
        return next
      })
    }
  }
  // Steht eine Fehlermeldung neben einem Feld, das sie nicht selbst verknüpft, wird
  // sie hier angebunden: Screenreader lesen sie dann beim Fokus des Felds vor.
  React.useEffect(() => {
    const root = form.current
    if (!root) return
    const linked: [HTMLElement, string | null, string | null][] = []
    for (const field of Object.keys(value.errors ?? {})) {
      const control: HTMLElement | null = root.querySelector(
        `[name="${CSS.escape(field)}"]:not([type="hidden"])`
      )
      if (!control || control.hasAttribute("aria-invalid")) continue
      let message: HTMLElement | null = null
      for (
        let scope: HTMLElement | null = control.parentElement, depth = 0;
        scope && scope !== root && depth < 3 && !message;
        scope = scope.parentElement, depth++
      ) {
        const found = scope.querySelectorAll<HTMLElement>(
          '[data-slot="field-error"]'
        )
        if (found.length === 1) message = found[0]
      }
      if (!message) continue
      message.id ||= `${control.id || field}-error`
      const describedBy = control.getAttribute("aria-describedby")
      linked.push([control, describedBy, message.id])
      control.setAttribute("aria-invalid", "true")
      control.setAttribute(
        "aria-describedby",
        [describedBy, message.id].filter(Boolean).join(" ")
      )
    }
    return () => {
      for (const [control, describedBy] of linked) {
        control.removeAttribute("aria-invalid")
        if (describedBy) control.setAttribute("aria-describedby", describedBy)
        else control.removeAttribute("aria-describedby")
      }
    }
  }, [value.errors])
  // Fehler, die nicht schon am Feld stehen, nennt die Meldung oben – mit der sichtbaren
  // Beschriftung statt des technischen Feldnamens.
  const [unshown, setUnshown] = React.useState<
    { field: string; label: string; message: string }[]
  >([])
  React.useEffect(() => {
    const root = form.current
    const errors = state.errors ?? {}
    setUnshown(
      Object.entries(errors).flatMap(([field, message]) => {
        const control = root?.querySelector<HTMLElement>(
          `[name="${CSS.escape(field)}"]`
        )
        const shown = root?.querySelector(
          `[id="${CSS.escape(field)}"][aria-invalid="true"], [name="${CSS.escape(field)}"][aria-invalid="true"]`
        )
        if (shown) return []
        const id = control?.id || field
        const label =
          root
            ?.querySelector(`label[for="${CSS.escape(id)}"]`)
            ?.textContent?.trim() ||
          control?.getAttribute("aria-label") ||
          field
        return [{ field, label, message }]
      })
    )
  }, [state.errors])
  return (
    <FormStateContext value={value}>
      <form
        {...props}
        ref={form}
        action={formAction}
        // Speichern-Knöpfe bleiben beim Absenden fokussierbar (kein Fokusverlust);
        // ein zweites Absenden per Enter wird hier abgefangen.
        onSubmit={(event) => {
          if (submitting) {
            event.preventDefault()
            return
          }
          props.onSubmit?.(event)
        }}
        onInvalidCapture={(event) => {
          const field = event.target as HTMLInputElement
          if (!field.name) return
          event.preventDefault()
          const message = field.validationMessage
          setClientErrors((all) =>
            all[field.name] === message
              ? all
              : { ...all, [field.name]: message }
          )
          // Den ersten ungültigen Eintrag eines Prüfdurchlaufs fokussieren; versteckte Felder
          // (z. B. von Auswahllisten) über ihr sichtbares Gegenstück mit gleicher ID.
          if (!firstInvalid.current) {
            firstInvalid.current = field
            queueMicrotask(() => {
              const target = firstInvalid.current as HTMLElement | null
              firstInvalid.current = null
              if (!target) return
              target.focus()
              if (document.activeElement !== target) {
                form.current
                  ?.querySelector<HTMLElement>(
                    `[id="${CSS.escape(field.name)}"]`
                  )
                  ?.focus()
              }
            })
          }
        }}
        onInputCapture={clear}
        onChangeCapture={clear}
        onResetCapture={(event) => {
          if (keepFilesOnReset.current) event.preventDefault()
          keepFilesOnReset.current = false
        }}
        className={className ?? "flex flex-col gap-4"}
      >
        {children}
        {footer ?? (
          <div>
            {confirm ? (
              <ConfirmButton
                confirm={confirm}
                confirmVariant={confirmVariant}
                form={form}
                variant={variant}
                size={size}
                icon={icon}
              >
                {submit}
              </ConfirmButton>
            ) : (
              <SubmitButton variant={variant} size={size} icon={icon}>
                {submit}
              </SubmitButton>
            )}
          </div>
        )}
        {state.error && (
          <Alert variant="destructive" role="alert">
            <AlertDescription>
              <div>{state.error}</div>
              {unshown.length > 0 && (
                <ul className="mt-1.5 list-disc space-y-0.5 pl-4 text-xs">
                  {unshown.map(({ field, label, message }) => (
                    <li key={field}>
                      <span className="font-medium">{label}:</span> {message}
                    </li>
                  ))}
                </ul>
              )}
            </AlertDescription>
          </Alert>
        )}
        {state.secret && (
          <Alert className="w-full">
            <AlertTitle>Wird nur einmal angezeigt</AlertTitle>
            <AlertDescription className="w-full min-w-0">
              <SecretValue value={state.secret} />
            </AlertDescription>
          </Alert>
        )}
      </form>
    </FormStateContext>
  )
}
