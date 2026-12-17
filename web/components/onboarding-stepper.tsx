"use client"

import { ArrowRightIcon, CheckIcon } from "lucide-react"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import {
  dismissOnboarding,
  type OnboardingState,
} from "@/components/onboarding-actions"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

/**
 * „Manduo einrichten“: die Erste-Schritte-Liste als Stepper oben auf der Übersicht. Der nächste
 * offene Schritt steht vorn mit Erklärung und einem Knopf, der direkt an die richtige Stelle führt.
 * Verschwindet, sobald alles erledigt oder ausgeblendet ist.
 */
export function OnboardingStepper({
  state,
  canDismiss,
}: {
  state: OnboardingState
  canDismiss: boolean
}) {
  if (state.dismissed || state.completedCount >= state.totalCount) return null
  const current = state.steps.findIndex((step) => !step.done)
  const next = state.steps[current]
  return (
    <section
      aria-labelledby="onboarding-heading"
      className="overflow-hidden rounded-xl border bg-card"
    >
      <header className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
        <div>
          <h2 id="onboarding-heading" className="text-sm font-semibold">
            Manduo einrichten
          </h2>
          <p className="text-xs text-muted-foreground">
            <span className="tabular-nums">{state.completedCount}</span> von{" "}
            <span className="tabular-nums">{state.totalCount}</span> Schritten
            erledigt · Danach kannst du direkt Angebote und Rechnungen
            schreiben.
          </p>
        </div>
        {canDismiss && (
          <ActionForm
            action={dismissOnboarding}
            submit="Ausblenden"
            variant="ghost"
            size="sm"
          />
        )}
      </header>
      <div className="grid gap-0 px-5 pt-4 pb-5 md:grid-cols-[minmax(0,19rem)_1fr] md:gap-8">
        <ol className="flex flex-col gap-0.5" aria-label="Schritte">
          {state.steps.map((step, index) => (
            <li key={step.id}>
              <Link
                href={step.href}
                aria-current={index === current ? "step" : undefined}
                className={cn(
                  "flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm transition-colors hover:bg-accent",
                  step.done
                    ? "text-muted-foreground"
                    : index === current
                      ? "bg-accent font-medium text-foreground"
                      : "text-foreground"
                )}
              >
                <span
                  aria-hidden
                  className={cn(
                    "flex size-5 shrink-0 items-center justify-center rounded-full border text-[11px] tabular-nums",
                    step.done &&
                      "border-foreground bg-foreground text-background",
                    index === current && "border-foreground"
                  )}
                >
                  {step.done ? <CheckIcon className="size-3" /> : index + 1}
                </span>
                <span className={cn("truncate", step.done && "line-through")}>
                  {step.title}
                </span>
                {step.done && <span className="sr-only">(erledigt)</span>}
              </Link>
            </li>
          ))}
        </ol>
        {next && (
          <div className="mt-4 flex flex-col items-start gap-3 border-t pt-4 md:mt-0 md:border-t-0 md:border-l md:pt-1 md:pl-8">
            <p className="text-xs text-muted-foreground">
              Nächster Schritt · {current + 1} von {state.totalCount}
            </p>
            <h3 className="text-lg font-semibold tracking-tight">
              {next.title}
            </h3>
            <p className="max-w-prose text-sm text-muted-foreground">
              {next.description}
            </p>
            <Button nativeButton={false} render={<Link href={next.href} />}>
              Jetzt erledigen
              <ArrowRightIcon aria-hidden />
            </Button>
          </div>
        )}
      </div>
    </section>
  )
}
