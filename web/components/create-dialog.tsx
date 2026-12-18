"use client"

import { useUnsavedGuard } from "@/components/unsaved-guard"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { CheckIcon, PlusIcon, XIcon } from "lucide-react"
import * as React from "react"
import { flushSync } from "react-dom"

import { ActionForm, SubmitButton } from "@/components/action-form"
import { IconTip } from "@/components/icon-tip"
import { InfoHint } from "@/components/info-hint"
import { Button } from "@/components/ui/button"
import type { FormState } from "@/lib/form"
import { cn } from "@/lib/utils"

/** Ein Abschnitt eines Formulars; mehrere Abschnitte werden zu einzelnen Seiten. */
export type FormSection = {
  value: string
  label: string
  content: React.ReactNode
}

/**
 * Schaltfläche, die ein Formular im Vollbild öffnet: links der Titel, in der Mitte das Formular,
 * rechts das Inhaltsverzeichnis. Jeder Abschnitt ist eine eigene Seite. Schließt nach Erfolg.
 */
export function CreateDialog({
  trigger,
  title,
  description,
  action,
  submit,
  children,
  sections,
  compact,
  icon,
  defaultOpen = false,
  saveAnywhere,
  outline,
  submitVariant,
  preview,
  open: controlledOpen,
  onOpenChange: controlledOnOpenChange,
  hideTrigger = false,
}: {
  submitVariant?: React.ComponentProps<typeof Button>["variant"]
  /** Zurückhaltende Schaltfläche in normaler Größe ohne Plus. */
  outline?: boolean
  /** Speichern auf jeder Seite, zum Bearbeiten vorhandener Daten. */
  saveAnywhere?: boolean
  defaultOpen?: boolean
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
  /** Small outline button without icon (in table rows). */
  compact?: boolean
  /** Icon-only button with `trigger` as tooltip (row actions). */
  icon?: React.ReactNode
  trigger: string
  title: string
  description?: string
  action: (state: FormState, formData: FormData) => Promise<FormState>
  submit: string
  /** Form fields of a form without sections. */
  children?: React.ReactNode
  /** Abschnitte eines längeren Formulars, je eine Seite. */
  sections?: FormSection[]
  /** Live-Dokumentvorschau neben dem Formular. */
  preview?: React.ReactNode
}) {
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(defaultOpen)
  const open = controlledOpen ?? uncontrolledOpen
  const setOpen = controlledOnOpenChange ?? setUncontrolledOpen
  const unsaved = useUnsavedGuard()
  return (
    <DialogPrimitive.Root open={open} onOpenChange={unsaved.guard(setOpen)}>
      {unsaved.prompt}
      {hideTrigger ? null : icon ? (
        <IconTip label={trigger}>
          <DialogPrimitive.Trigger
            render={<Button variant="ghost" size="icon-sm" />}
          >
            {icon}
          </DialogPrimitive.Trigger>
        </IconTip>
      ) : (
        <DialogPrimitive.Trigger
          render={
            <Button
              variant={compact || outline ? "outline" : "default"}
              size={compact ? "sm" : "default"}
              // Hauptaktion der Seite: per ⌥⇧N erreichbar (ShortcutHelp).
              data-shortcut={compact || outline ? undefined : "new"}
            />
          }
        >
          {!compact && !outline && <PlusIcon />}
          {trigger}
        </DialogPrimitive.Trigger>
      )}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Popup
          {...unsaved.track}
          data-slot="create-dialog"
          className="fixed inset-0 z-50 bg-background text-sm text-foreground outline-none data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0"
        >
          <FormPages
            title={title}
            description={description}
            sections={
              sections ?? [
                { value: "details", label: title, content: children },
              ]
            }
            action={action}
            submit={submit}
            submitVariant={submitVariant}
            saveAnywhere={saveAnywhere}
            preview={preview}
            onSuccess={() => setOpen(false)}
          />
          <DialogPrimitive.Close
            render={
              <Button
                variant="ghost"
                size="icon-sm"
                className="absolute top-4 right-4"
              />
            }
          >
            <XIcon />
            <span className="sr-only">Schließen</span>
          </DialogPrimitive.Close>
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

/** Alle Seiten bleiben gerendert: Eingaben ausgeblendeter Seiten werden mitgesendet. */
function FormPages({
  title,
  description,
  sections,
  action,
  submit,
  submitVariant,
  saveAnywhere,
  preview,
  onSuccess,
}: {
  submitVariant?: React.ComponentProps<typeof Button>["variant"]
  title: string
  description?: string
  sections: FormSection[]
  action: (state: FormState, formData: FormData) => Promise<FormState>
  submit: string
  saveAnywhere?: boolean
  preview?: React.ReactNode
  onSuccess: () => void
}) {
  const id = React.useId()
  const root = React.useRef<HTMLDivElement>(null)
  const [selected, setSelected] = React.useState(0)
  const last = sections.length - 1
  const page = Math.min(selected, last)
  const paged = last > 0

  const element = (index: number) =>
    document.getElementById(`${id}-${sections[index].value}`)

  function show(index: number) {
    flushSync(() => setSelected(index))
    root.current?.scrollTo({ top: 0 })
    element(index)?.querySelector("h3")?.focus()
  }

  /** Zeigt die erste ungültige Seite in [from, to) und meldet, ob alle gültig sind. */
  function check(from: number, to: number) {
    for (let index = from; index < to; index++) {
      const invalid = [
        ...(element(index)?.querySelectorAll<HTMLInputElement>(
          ":is(input, select, textarea):invalid"
        ) ?? []),
      ]
      if (invalid.length > 0) {
        if (index !== page) show(index)
        // Löst „invalid“ aus: Das Formular zeigt die Meldungen an den Feldern und fokussiert das erste.
        for (const field of invalid) field.checkValidity()
        return false
      }
    }
    return true
  }

  function go(index: number) {
    if (index !== page && (index < page || check(page, index))) show(index)
  }

  function onSubmit(event: React.FormEvent) {
    // Enter blättert weiter, abgesendet wird erst auf der letzten Seite.
    if (!saveAnywhere && page < last) {
      event.preventDefault()
      go(page + 1)
    } else if (!check(0, sections.length)) {
      event.preventDefault()
    }
  }

  function onError({ errors }: FormState) {
    const names = Object.keys(errors ?? {})
    const index = sections.findIndex((_, i) =>
      names.some((name) =>
        element(i)?.querySelector(`[name="${CSS.escape(name)}"]`)
      )
    )
    if (index >= 0 && index !== page) show(index)
  }

  const formCard = (
    <div className="rounded-xl border bg-card p-6 shadow-xs sm:p-7">
      {preview && paged && (
        <div className="mb-6 flex flex-wrap gap-1.5">
          {sections.map((section, index) => (
            <Button
              key={section.value}
              type="button"
              size="sm"
              variant={index === page ? "default" : "outline"}
              onClick={() => go(index)}
            >
              {index + 1}. {section.label}
            </Button>
          ))}
        </div>
      )}
      <ActionForm
        action={action}
        submit={submit}
        onSuccess={onSuccess}
        onError={onError}
        onSubmit={onSubmit}
        noValidate
        className="flex flex-col gap-6"
        footer={
          <div className="flex flex-wrap justify-between gap-2">
            {page > 0 ? (
              <Button
                type="button"
                variant="outline"
                onClick={() => go(page - 1)}
              >
                Zurück
              </Button>
            ) : (
              <span />
            )}
            <div className="flex gap-2">
              {saveAnywhere && page < last && (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => go(page + 1)}
                >
                  Weiter
                </Button>
              )}
              {saveAnywhere || page === last ? (
                <SubmitButton variant={submitVariant}>{submit}</SubmitButton>
              ) : (
                <Button type="submit">Weiter</Button>
              )}
            </div>
          </div>
        }
      >
        {sections.map((section, index) => (
          <section
            key={section.value}
            id={`${id}-${section.value}`}
            aria-labelledby={`${id}-${section.value}-title`}
            className={index === page ? "flex flex-col gap-4" : "hidden"}
          >
            <div
              className={cn(
                "mb-1 flex items-center gap-1.5",
                // Einseitig steht der Titel schon über der Karte; die Überschrift bleibt für Screenreader.
                !paged && !preview && "sr-only"
              )}
            >
              <h3
                id={`${id}-${section.value}-title`}
                tabIndex={-1}
                className="text-base font-semibold outline-none"
              >
                {section.label}
              </h3>
              {index === 0 && description && preview && (
                <>
                  <InfoHint title={title} content={description} />
                  <DialogPrimitive.Description className="sr-only">
                    {description}
                  </DialogPrimitive.Description>
                </>
              )}
            </div>
            {section.content}
          </section>
        ))}
      </ActionForm>
    </div>
  )

  if (preview) {
    return (
      <div ref={root} className="h-full overflow-y-auto">
        <div className="mx-auto grid min-h-full max-w-[96rem] grid-cols-1 lg:grid-cols-[minmax(0,34rem)_minmax(0,1fr)]">
          <main className="flex flex-col gap-4 px-4 pt-6 pb-16 sm:px-6 lg:px-8">
            <DialogPrimitive.Title className="pr-10 text-lg font-semibold">
              {title}
            </DialogPrimitive.Title>
            {formCard}
          </main>
          <aside className="border-t bg-muted/35 px-4 py-6 sm:px-6 lg:border-t-0 lg:border-l lg:px-6 lg:py-8">
            <div className="lg:sticky lg:top-6">{preview}</div>
          </aside>
        </div>
      </div>
    )
  }

  return (
    <SetupDialogLayout
      title={title}
      description={description}
      root={root}
      steps={sections.map(({ value, label }) => ({
        id: `${id}-${value}`,
        label,
      }))}
      page={page}
      onStepChange={go}
    >
      {formCard}
    </SetupDialogLayout>
  )
}

export function SetupDialogLayout({
  title,
  description,
  root,
  steps,
  page,
  onStepChange,
  children,
}: {
  title: string
  /** Erklärung zum Formular; erscheint als Info neben dem Titel. */
  description?: string
  root: React.RefObject<HTMLDivElement | null>
  steps: { id: string; label: string }[]
  page: number
  onStepChange: (page: number) => void
  children: React.ReactNode
}) {
  return (
    <div ref={root} className="h-full overflow-y-auto">
      <div className="relative mx-auto grid min-h-full max-w-6xl grid-cols-1 max-lg:content-start lg:grid-cols-[1fr_minmax(0,38rem)_1fr]">
        {/* Linke Spalte hält das Formular mittig. */}
        <div aria-hidden className="hidden lg:block" />
        <main className="relative px-4 pt-14 pb-10 sm:px-6 lg:pt-20 lg:pb-24">
          <div className="mb-6 flex items-center gap-2">
            <DialogPrimitive.Title className="text-2xl font-semibold tracking-tight">
              {title}
            </DialogPrimitive.Title>
            {description && (
              <>
                <InfoHint title={title} content={description} />
                <DialogPrimitive.Description className="sr-only">
                  {description}
                </DialogPrimitive.Description>
              </>
            )}
          </div>
          {steps.length > 1 && (
            <StepProgress
              steps={steps}
              page={page}
              className="mb-6 lg:hidden"
            />
          )}
          {children}
        </main>
        {steps.length > 1 && (
          <nav
            aria-label="Inhaltsverzeichnis"
            className="hidden px-8 pt-[8.25rem] lg:block"
          >
            <ol className="sticky top-24 space-y-1">
              {steps.map((step, index) => (
                <li key={step.id}>
                  <a
                    href={`#${step.id}`}
                    aria-current={index === page ? "step" : undefined}
                    onClick={(event) => {
                      event.preventDefault()
                      onStepChange(index)
                    }}
                    className="group flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-[current=step]:font-medium aria-[current=step]:text-foreground"
                  >
                    <span
                      aria-hidden
                      className={cn(
                        "flex size-5 shrink-0 items-center justify-center rounded-full border text-xs tabular-nums",
                        index < page &&
                          "border-foreground bg-foreground text-background",
                        index === page && "border-foreground text-foreground"
                      )}
                    >
                      {index < page ? (
                        <CheckIcon className="size-3" />
                      ) : (
                        index + 1
                      )}
                    </span>
                    {step.label}
                    {index < page && (
                      <span className="sr-only">(erledigt)</span>
                    )}
                  </a>
                </li>
              ))}
            </ol>
          </nav>
        )}
      </div>
    </div>
  )
}

/** Fortschritt eines mehrseitigen Formulars: „Schritt 2 von 4“ und ein Balken je Schritt. */
export function StepProgress({
  steps,
  page,
  className,
}: {
  steps: { id: string; label: string }[]
  page: number
  className?: string
}) {
  return (
    <div className={cn("flex flex-col gap-2", className)}>
      <p className="text-xs text-muted-foreground">
        Schritt <span className="tabular-nums">{page + 1}</span> von{" "}
        <span className="tabular-nums">{steps.length}</span>
        <span className="text-foreground"> · {steps[page]?.label}</span>
      </p>
      <div className="flex gap-1" aria-hidden>
        {steps.map((step, index) => (
          <span
            key={step.id}
            className={cn(
              "h-1 flex-1 rounded-full",
              index <= page ? "bg-foreground" : "bg-muted"
            )}
          />
        ))}
      </div>
    </div>
  )
}
