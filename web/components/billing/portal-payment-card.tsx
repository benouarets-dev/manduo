import { CreditCardIcon } from "lucide-react"

import { ActionForm, SubmitButton } from "@/components/action-form"
import { LegalMarkdown } from "@/components/legal/legal-markdown"
import { CardSetupFields } from "@/components/billing/portal-card-setup-fields"
import {
  beginPortalCard,
  confirmPortalCard,
  removePortalCard,
} from "@/components/billing/portal-card-actions"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Alert, AlertDescription } from "@/components/ui/alert"
import type { PortalCardMethods } from "@/lib/api"

const cardBrands: Record<string, string> = {
  amex: "American Express",
  americanexpress: "American Express",
  dinersclub: "Diners Club",
  diners: "Diners Club",
  discover: "Discover",
  jcb: "JCB",
  mastercard: "Mastercard",
  unionpay: "UnionPay",
  visa: "Visa",
}

export function PortalPaymentCard({
  methods,
  canManage,
  confirmation,
  confirmationId,
}: {
  methods: PortalCardMethods
  canManage: boolean
  confirmation?: string
  confirmationId?: string
}) {
  if (methods.providers.length === 0 || (!canManage && !methods.card))
    return null
  const brand = methods.card?.brand.trim()
  const cardLabel = [
    (brand &&
      (cardBrands[brand.toLowerCase().replace(/[ _-]/g, "")] ||
        (brand.toLowerCase() === "unknown" ? "" : brand))) ||
      "Kredit- oder Debitkarte",
    methods.card?.lastFour && `···· ${methods.card.lastFour}`,
  ]
    .filter(Boolean)
    .join(" ")

  const { card, providers, legal } = methods
  const setupFields =
    legal.terms && legal.revision ? (
      <>
        <input type="hidden" name="legalRevision" value={legal.revision} />
        <CardSetupFields
          methods={{ card, providers }}
          privacy={
            legal.privacyNotice ? (
              <LegalMarkdown text={legal.privacyNotice} />
            ) : undefined
          }
          terms={<LegalMarkdown text={legal.terms} />}
        />
      </>
    ) : null

  return (
    <section className="space-y-4 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center gap-2">
        <CreditCardIcon aria-hidden className="size-4 text-muted-foreground" />
        <h2 className="text-sm font-semibold">
          Karte für wiederkehrende Zahlungen
        </h2>
        {methods.card && <Badge variant="success">Aktiv</Badge>}
      </div>
      {confirmation === "confirmed" &&
        methods.card?.id === confirmationId &&
        Boolean(confirmationId) && (
          <p role="status" className="text-sm text-muted-foreground">
            Die Zahlungsmethode wurde bestätigt.
          </p>
        )}
      {confirmation === "fehler" &&
        canManage &&
        Boolean(confirmationId) &&
        confirmationId === methods.pendingId && (
          <Alert variant="destructive">
            <AlertDescription>
              Der aktuelle Einrichtungsversuch konnte noch nicht bestätigt
              werden.
            </AlertDescription>
          </Alert>
        )}
      {methods.card && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3 text-sm">
          <div>
            <p className="font-medium">{cardLabel}</p>
          </div>
          {canManage && (
            <ActionForm
              action={removePortalCard}
              submit="Karte entfernen"
              confirm="Karte entfernen? Noch nicht gestartete automatische Zahlungen werden gestoppt."
              variant="outline"
              size="sm"
            />
          )}
        </div>
      )}
      {canManage && !setupFields && (
        <Alert>
          <AlertDescription>
            Für neue Karten fehlen noch die Geschäftsbedingungen des
            Unternehmens.
          </AlertDescription>
        </Alert>
      )}
      {canManage &&
        setupFields &&
        (methods.card ? (
          <AlertDialog>
            <AlertDialogTrigger render={<Button type="button" />}>
              Karte wechseln
            </AlertDialogTrigger>
            <AlertDialogContent className="max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-y-auto data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
              <AlertDialogHeader>
                <AlertDialogTitle>Karte wirklich wechseln?</AlertDialogTitle>
                <AlertDialogDescription>
                  „{cardLabel}“ bleibt aktiv, bis du die neue Karte beim
                  Zahlungsanbieter bestätigt hast.
                </AlertDialogDescription>
              </AlertDialogHeader>
              <ActionForm
                action={beginPortalCard}
                submit="Karte wechseln und weiter"
                footer={
                  <AlertDialogFooter>
                    <AlertDialogCancel>Abbrechen</AlertDialogCancel>
                    <SubmitButton>Karte wechseln und weiter</SubmitButton>
                  </AlertDialogFooter>
                }
              >
                <input
                  type="hidden"
                  name="replaceCardId"
                  value={methods.card.id}
                />
                {setupFields}
              </ActionForm>
            </AlertDialogContent>
          </AlertDialog>
        ) : (
          <ActionForm
            action={beginPortalCard}
            submit="Karte einrichten"
            className="space-y-3 text-sm"
          >
            {setupFields}
          </ActionForm>
        ))}
      {canManage && methods.pendingId && (
        <div className="space-y-2 border-t pt-3">
          <p className="text-sm text-muted-foreground">
            Die Bestätigung des Zahlungsanbieters steht noch aus.
          </p>
          <ActionForm
            action={confirmPortalCard.bind(null, methods.pendingId)}
            submit="Einrichtung prüfen"
            variant="outline"
            size="sm"
          />
        </div>
      )}
    </section>
  )
}
