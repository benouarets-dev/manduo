"use client"

import {
  ArrowRightIcon,
  CheckCircle2Icon,
  CircleIcon,
  RocketIcon,
  XIcon,
} from "lucide-react"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import {
  dismissOnboarding,
  type OnboardingState,
} from "@/components/onboarding-actions"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"

/** Knopf im Seitenkopf der Übersicht; die Schritte öffnen sich rechts. */
export function OnboardingButton({
  state,
  canDismiss,
}: {
  state: OnboardingState
  canDismiss: boolean
}) {
  if (state.dismissed || state.completedCount >= state.totalCount) {
    return null
  }
  return (
    <Sheet>
      <SheetTrigger render={<Button type="button" variant="outline" />}>
        <RocketIcon aria-hidden />
        Erste Schritte
        <span className="rounded-full bg-muted px-1.5 text-xs text-muted-foreground tabular-nums">
          {state.completedCount}/{state.totalCount}
        </span>
      </SheetTrigger>
      <SheetContent
        side="right"
        showCloseButton={false}
        className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-md"
      >
        <SheetHeader className="gap-3 border-b px-6 pt-5 pr-14 pb-5">
          <SheetTitle>Erste Schritte</SheetTitle>
          <SheetDescription>
            Richte Portal, Abrechnung und erste Kunden Schritt für Schritt ein.
          </SheetDescription>
          <div className="flex flex-col gap-1.5">
            <p className="text-xs text-muted-foreground">
              {state.completedCount} von {state.totalCount} Schritten erledigt
            </p>
            <div
              className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
              role="progressbar"
              aria-label="Fortschritt"
              aria-valuenow={state.percent}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div
                className="h-full bg-primary transition-all"
                style={{ width: `${state.percent}%` }}
              />
            </div>
          </div>
        </SheetHeader>
        <SheetClose
          aria-label="Erste Schritte schließen"
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="absolute top-4 right-4"
            />
          }
        >
          <XIcon aria-hidden />
        </SheetClose>
        <ol className="min-h-0 flex-1 overflow-y-auto px-3 py-3">
          {state.steps.map((step) => (
            <li key={step.id}>
              <Link
                href={step.href}
                className="group flex items-start gap-3 rounded-lg px-3 py-3 transition-colors hover:bg-muted/60"
              >
                {step.done ? (
                  <CheckCircle2Icon
                    className="mt-0.5 size-4 shrink-0 text-foreground dark:text-muted-foreground"
                    aria-hidden
                  />
                ) : (
                  <CircleIcon
                    className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                    aria-hidden
                  />
                )}
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span
                    className={
                      step.done
                        ? "text-sm text-muted-foreground line-through"
                        : "text-sm font-medium group-hover:underline"
                    }
                  >
                    {step.title}
                  </span>
                  <span className="text-xs leading-relaxed text-muted-foreground">
                    {step.description}
                  </span>
                </span>
                {!step.done && (
                  <ArrowRightIcon
                    className="mt-0.5 size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5"
                    aria-hidden
                  />
                )}
              </Link>
            </li>
          ))}
        </ol>
        {canDismiss && (
          <SheetFooter className="border-t px-6 py-4">
            <ActionForm
              action={dismissOnboarding}
              submit="Erste Schritte ausblenden"
              variant="ghost"
              size="sm"
            />
          </SheetFooter>
        )}
      </SheetContent>
    </Sheet>
  )
}
