"use client"

import { useState, type ReactNode } from "react"

import { CheckboxField, SelectField } from "@/components/field"
import type { PortalCardMethods } from "@/lib/api"
import { NewTabHint } from "@/components/new-tab-hint"

const providers = {
  stripe: { name: "Stripe", privacyUrl: "https://stripe.com/privacy" },
  mollie: {
    name: "Mollie",
    privacyUrl: "https://www.mollie.com/legal/privacy",
  },
}

export function CardSetupFields({
  methods,
  privacy,
  terms,
}: {
  methods: Pick<PortalCardMethods, "providers" | "card">
  privacy?: ReactNode
  terms: ReactNode
}) {
  const [provider, setProvider] = useState(
    methods.card?.provider ?? methods.providers[0]
  )
  const { name, privacyUrl } = providers[provider]

  return (
    <div className="space-y-3 text-sm">
      {methods.providers.length > 1 ? (
        <SelectField
          name="provider"
          label="Zahlungsanbieter"
          value={provider}
          onValueChange={(value) => {
            const selected = value
            if (selected === "stripe" || selected === "mollie")
              setProvider(selected)
          }}
          className="max-w-xs"
        >
          {methods.providers.map((option) => (
            <option key={option} value={option}>
              {providers[option].name}
            </option>
          ))}
        </SelectField>
      ) : (
        <input type="hidden" name="provider" value={provider} />
      )}
      <div className="rounded-lg border bg-muted/30 p-3">
        <p className="font-medium">Datenschutzhinweis zur Karteneinrichtung</p>
        <p className="mt-1 text-muted-foreground">
          Zur Einrichtung und Abwicklung der Kartenzahlung erhält {name} deinen
          Kundennamen und die Angaben zum Zahlungsvorgang. Deine Kartendaten
          gibst du direkt bei {name} ein.
        </p>
        <a
          href={privacyUrl}
          target="_blank"
          rel="noreferrer"
          className="mt-1 inline-block underline underline-offset-2"
        >
          Datenschutz bei {name}
          <NewTabHint />
        </a>
        {privacy && (
          <details className="mt-2">
            <summary className="cursor-pointer font-medium">
              Datenschutzerklärung lesen
            </summary>
            {privacy}
          </details>
        )}
      </div>
      <details className="rounded-lg border bg-muted/30 p-3">
        <summary className="cursor-pointer font-medium">
          Geschäftsbedingungen lesen
        </summary>
        {terms}
      </details>
      <CheckboxField
        key={provider}
        name="privacyAcknowledged"
        label="Ich habe den Datenschutzhinweis zur Kenntnis genommen."
      />
      <CheckboxField
        name="termsAccepted"
        label="Ich akzeptiere die Geschäftsbedingungen."
      />
      <CheckboxField
        name="consent"
        label="Ich erlaube, künftige Abonnementrechnungen zum jeweiligen Fälligkeitstermin automatisch mit dieser Karte zu bezahlen."
      />
    </div>
  )
}
