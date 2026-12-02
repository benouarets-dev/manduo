import Link from "next/link"
import { CheckIcon, RocketIcon } from "lucide-react"
import type { Metadata } from "next"

import { signupTenant } from "./actions"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextField } from "@/components/field"
import { ManduoLogo } from "@/components/manduo-brand"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { publicApi, type SaaSPlan } from "@/lib/api"
import { formatCents } from "@/lib/money"

export const metadata: Metadata = { title: "Mandant registrieren" }

export default async function Page() {
  const plans = await publicApi<{ items: SaaSPlan[] }>("/v1/plans")
    .then((res) => res.items)
    .catch(() => [] as SaaSPlan[])

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-6 py-4">
          <Link href="/" aria-label="Manduo Startseite">
            <ManduoLogo className="h-6 w-auto" />
          </Link>
          <nav aria-label="Öffentliche Navigation" className="flex items-center gap-4 text-sm">
            <Link href="/status" className="text-muted-foreground hover:text-foreground">
              Status
            </Link>
            <Link href="/help" className="text-muted-foreground hover:text-foreground">
              Hilfe
            </Link>
            <Link href="/legal" className="text-muted-foreground hover:text-foreground">
              Rechtliches
            </Link>
            <Button variant="outline" size="sm" nativeButton={false} render={<Link href="/overview" />}>
              Anmelden
            </Button>
          </nav>
        </div>
      </header>

      <main id="main-content" className="mx-auto flex max-w-5xl flex-col gap-10 px-6 py-12">
        <div className="flex flex-col gap-3">
          <Badge variant="secondary" className="w-fit">
            <RocketIcon aria-hidden className="size-3.5" />
            14 Tage kostenlos testen · Ohne manuelle Einrichtung
          </Badge>
          <h1 className="text-3xl font-semibold tracking-tight">
            Neuen Manduo-Mandanten starten
          </h1>
          <p className="max-w-2xl text-muted-foreground">
            Lege dein eigenes Kundenportal mit GoBD-konformer Abrechnung,
            XRechnung/ZUGFeRD, Dokumenten- und Signaturverwaltung sofort selbst an.
          </p>
        </div>

        {plans.length > 0 && (
          <section aria-label="Tarife" className="grid gap-4 md:grid-cols-3">
            {plans.map((plan) => (
              <div
                key={plan.code}
                className="flex flex-col justify-between gap-4 rounded-xl border bg-card p-6"
              >
                <div className="flex flex-col gap-2">
                  <div className="flex items-center justify-between">
                    <h2 className="text-lg font-semibold">{plan.name}</h2>
                    {plan.code === "pro" && <Badge variant="secondary">Empfohlen</Badge>}
                  </div>
                  <p className="text-2xl font-semibold tabular-nums">
                    {formatCents(plan.monthlyPriceCents)}
                    <span className="text-sm font-normal text-muted-foreground">
                      {" "}
                      / Monat netto
                    </span>
                  </p>
                  <p className="text-sm text-muted-foreground">{plan.description}</p>
                </div>
                <ul className="flex flex-col gap-1.5 text-sm text-muted-foreground">
                  <li className="flex items-center gap-2">
                    <CheckIcon aria-hidden className="size-4 text-foreground" />
                    {plan.maxCustomers < 0
                      ? "Unbegrenzte Kunden"
                      : `Bis zu ${plan.maxCustomers} Kunden`}
                  </li>
                  <li className="flex items-center gap-2">
                    <CheckIcon aria-hidden className="size-4 text-foreground" />
                    {plan.maxMembers < 0
                      ? "Unbegrenzte Teammitglieder"
                      : `Bis zu ${plan.maxMembers} Teammitglieder`}
                  </li>
                  <li className="flex items-center gap-2">
                    <CheckIcon aria-hidden className="size-4 text-foreground" />
                    {Math.round(plan.maxStorageMb / 1024)} GB Dokumentenspeicher
                  </li>
                  <li className="flex items-center gap-2">
                    <CheckIcon aria-hidden className="size-4 text-foreground" />
                    {plan.customDomainsAllowed
                      ? "Eigene Portal-Domain & Integrationen"
                      : "Manduo-Subdomain (<slug>.manduo.app)"}
                  </li>
                </ul>
              </div>
            ))}
          </section>
        )}

        <section
          aria-label="Registrierungsformular"
          className="rounded-xl border bg-card p-6 md:p-8"
        >
          <h2 className="mb-4 text-xl font-semibold">Mandant anlegen</h2>
          <ActionForm action={signupTenant} submit="Kostenlose Testphase starten">
            <div className="grid gap-4 md:grid-cols-2">
              <TextField
                name="name"
                label="Unternehmensname"
                placeholder="z. B. Muster GmbH"
                maxLength={120}
                required
              />
              <TextField
                name="slug"
                label="Portal-Subdomain"
                placeholder="z. B. muster-gmbh"
                hint="Erreichbar unter <subdomain>.manduo.app (Kleinbuchstaben, Ziffern, Bindestriche)."
                maxLength={63}
                required
              />
              <TextField
                name="displayName"
                label="Dein Name"
                placeholder="z. B. Max Muster"
              />
              <TextField
                name="email"
                label="Geschäftliche E-Mail"
                type="email"
                placeholder="max@muster-gmbh.de"
              />
              <SelectField name="planCode" label="Gewünschter Tarif nach Testphase" defaultValue="pro">
                <option value="starter">Starter (29,00 €/Monat netto)</option>
                <option value="pro">Pro (79,00 €/Monat netto)</option>
                <option value="enterprise">Enterprise (199,00 €/Monat netto)</option>
              </SelectField>
            </div>
          </ActionForm>
        </section>
      </main>
    </div>
  )
}
