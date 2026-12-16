"use client"

import { BracesIcon, SaveIcon, WorkflowIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useId, useMemo, useState, useTransition } from "react"
import { toast } from "sonner"

import { InfoHint } from "@/components/info-hint"
import { OptionSelect } from "@/components/option-select"
import { SecretValue } from "@/components/secret-value"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import type { Schemas } from "@/lib/api"

import { saveAutomation } from "./actions"
import { ConditionEditor } from "./condition-editor"
import {
  flatSteps,
  stepIDs,
  triggerLabels,
  type Catalog,
  type Definition,
} from "./model"
import { StepList } from "./step-list"

export type Credentials = { hookToken?: string; secret?: string }

export function hookURL(apiOrigin: string, token: string) {
  return `${apiOrigin.replace(/\/$/, "")}/v1/automation-hooks/${token}`
}

export function CredentialsDialog({
  credentials,
  apiOrigin,
  onClose,
}: {
  credentials: Credentials | null
  apiOrigin: string
  onClose: () => void
}) {
  return (
    <Dialog open={!!credentials} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Zugangsdaten des Flows</DialogTitle>
          <DialogDescription>
            Diese Werte werden nur jetzt angezeigt. Bewahre sie sicher auf.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          {credentials?.hookToken && (
            <div className="space-y-1">
              <p className="text-sm font-medium">Webhook-Adresse</p>
              <SecretValue
                label="Webhook-Adresse"
                value={hookURL(apiOrigin, credentials.hookToken)}
              />
              <p className="text-xs text-muted-foreground">
                Externe Systeme wie n8n senden JSON per POST an diese Adresse.
                Der Body steht im Flow als <code>trigger.body</code> bereit.
              </p>
            </div>
          )}
          {credentials?.secret && (
            <div className="space-y-1">
              <p className="text-sm font-medium">Signatur-Geheimnis</p>
              <SecretValue
                label="Signatur-Geheimnis"
                value={credentials.secret}
              />
              <p className="text-xs text-muted-foreground">
                HTTP-Schritte signieren ausgehende Anfragen damit im Header{" "}
                <code>X-Manduo-Signature</code>. Mit „Signatur verlangen“ prüft
                Manduo denselben Header bei eingehenden Webhooks.
              </p>
            </div>
          )}
        </div>
        <DialogFooter>
          <Button onClick={onClose}>Gespeichert</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

const timezones = ["Europe/Berlin", "Europe/Vienna", "Europe/Zurich", "UTC"]

export function FlowEditor({
  flow,
  initial,
  catalog,
  apiOrigin,
}: {
  flow: Schemas["Automation"] | null
  initial: { name: string; description: string; definition: Definition }
  catalog: Catalog
  apiOrigin: string
}) {
  const id = useId()
  const router = useRouter()
  const [name, setName] = useState(initial.name)
  const [description, setDescription] = useState(initial.description)
  const [definition, setDefinition] = useState<Definition>(initial.definition)
  const [requireSignature, setRequireSignature] = useState(
    flow?.requireSignature ?? false
  )
  const [json, setJSON] = useState("")
  const [tab, setTab] = useState("editor")
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState("")
  const [credentials, setCredentials] = useState<Credentials | null>(null)
  const [pending, startTransition] = useTransition()

  const taken = useMemo(() => stepIDs(definition.steps), [definition.steps])
  const trigger = definition.trigger
  const eventSpec = catalog.events.find((e) => e.name === trigger.event)
  const eventGroups = useMemo(() => {
    const groups = new Map<string, Catalog["events"]>()
    for (const e of catalog.events) {
      const g = e.group || "Weitere"
      groups.set(g, [...(groups.get(g) ?? []), e])
    }
    return [...groups.entries()]
  }, [catalog.events])
  const stepErrors = Object.fromEntries(
    Object.entries(errors)
      .filter(([k]) => k.startsWith("definition.steps"))
      .map(([k, v]) => [k.replace(/^definition\./, ""), v])
  )

  function setTrigger(next: Partial<Definition["trigger"]>) {
    setDefinition((d) => ({ ...d, trigger: { ...d.trigger, ...next } }))
  }

  function switchTab(next: string) {
    if (next === "json") {
      setJSON(JSON.stringify(definition, null, 2))
    } else if (tab === "json") {
      try {
        const parsed = JSON.parse(json) as Definition
        if (!parsed?.trigger || !Array.isArray(parsed.steps)) {
          throw new Error("shape")
        }
        setDefinition(parsed)
      } catch {
        toast.error(
          "Das JSON ist ungültig. Korrigiere es oder verwirf die Änderung."
        )
        return
      }
    }
    setTab(next)
  }

  function save() {
    let def = definition
    if (tab === "json") {
      try {
        def = JSON.parse(json) as Definition
      } catch {
        setError("Das JSON ist ungültig.")
        return
      }
    }
    startTransition(async () => {
      const result = await saveAutomation(flow?.id ?? null, {
        name,
        description,
        definition: def,
        requireSignature,
        version: flow?.version,
      })
      if (!result.ok) {
        setError(result.error)
        setErrors(result.errors ?? {})
        return
      }
      setError("")
      setErrors({})
      toast.success("Flow gespeichert.")
      const { hookToken, secret } = result.data
      if (hookToken || secret) setCredentials({ hookToken, secret })
      if (!flow) router.replace(`/automations/${result.data.flow.id}`)
      else router.refresh()
    })
  }

  const fields = [
    ...(eventSpec?.fields ?? []).map((f) => `trigger.${f.key}`),
    ...(trigger.type === "webhook"
      ? ["trigger.body", "trigger.headers", "trigger.query"]
      : []),
    ...(trigger.type === "manual" ? ["trigger.data"] : []),
    ...(trigger.type === "schedule" ? ["trigger.scheduledAt"] : []),
    ...flatSteps(definition.steps).map((s) => `steps.${s.id}`),
    "vars.<name>",
    "run.id",
    "now",
  ]

  return (
    <form
      className="space-y-6"
      onSubmit={(event) => {
        event.preventDefault()
        save()
      }}
    >
      <section className="grid gap-4 md:grid-cols-2">
        <div className="space-y-1">
          <Label htmlFor={`${id}-name`}>Name</Label>
          <Input
            id={`${id}-name`}
            value={name}
            maxLength={120}
            required
            disabled={pending}
            aria-invalid={!!errors.name}
            onChange={(e) => setName(e.target.value)}
          />
          {errors.name && (
            <p className="text-xs text-destructive">{errors.name}</p>
          )}
        </div>
        <div className="space-y-1">
          <Label htmlFor={`${id}-description`}>Beschreibung</Label>
          <Input
            id={`${id}-description`}
            value={description}
            maxLength={1000}
            disabled={pending}
            onChange={(e) => setDescription(e.target.value)}
          />
        </div>
      </section>

      <Tabs value={tab} onValueChange={(v) => switchTab(String(v))}>
        <TabsList>
          <TabsTrigger value="editor">
            <WorkflowIcon aria-hidden /> Editor
          </TabsTrigger>
          <TabsTrigger value="json">
            <BracesIcon aria-hidden /> JSON
          </TabsTrigger>
        </TabsList>

        <TabsContent value="editor" className="space-y-6 pt-4">
          <section className="space-y-3 rounded-lg border p-4">
            <h2 className="text-sm font-semibold">Auslöser</h2>
            <div className="grid gap-3 md:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor={`${id}-trigger`}>Startet bei</Label>
                <OptionSelect
                  id={`${id}-trigger`}
                  value={trigger.type}
                  disabled={pending}
                  onValueChange={(type) =>
                    setDefinition((d) => ({
                      ...d,
                      trigger: {
                        type: type as Definition["trigger"]["type"],
                        filter: d.trigger.filter,
                        ...(type === "event"
                          ? { event: catalog.events[0]?.name }
                          : {}),
                        ...(type === "schedule"
                          ? {
                              schedule: "0 8 * * 1-5",
                              timezone: "Europe/Berlin",
                            }
                          : {}),
                      },
                    }))
                  }
                >
                  {catalog.triggers.map((t) => (
                    <option key={t} value={t}>
                      {triggerLabels[t as Definition["trigger"]["type"]] ?? t}
                    </option>
                  ))}
                </OptionSelect>
              </div>

              {trigger.type === "event" && (
                <div className="space-y-1">
                  <Label htmlFor={`${id}-event`}>Ereignis</Label>
                  <OptionSelect
                    id={`${id}-event`}
                    value={trigger.event ?? ""}
                    disabled={pending}
                    onValueChange={(event) => setTrigger({ event })}
                  >
                    {eventGroups.flatMap(([group, events]) =>
                      events.map((e) => (
                        <option key={e.name} value={e.name}>
                          {group} · {e.label}
                        </option>
                      ))
                    )}
                  </OptionSelect>
                  {errors["definition.trigger.event"] && (
                    <p className="text-xs text-destructive">
                      {errors["definition.trigger.event"]}
                    </p>
                  )}
                </div>
              )}

              {trigger.type === "schedule" && (
                <>
                  <div className="space-y-1">
                    <Label htmlFor={`${id}-schedule`} className="gap-1">
                      Zeitplan
                      <InfoHint content="Cron mit fünf Feldern (Minute Stunde Tag Monat Wochentag), etwa „0 8 * * 1-5“ für werktags 8 Uhr. Kurzformen: @hourly, @daily, @weekly, @monthly, @every 15m." />
                    </Label>
                    <Input
                      id={`${id}-schedule`}
                      className="font-mono text-xs"
                      value={trigger.schedule ?? ""}
                      disabled={pending}
                      aria-invalid={!!errors["definition.trigger.schedule"]}
                      onChange={(e) => setTrigger({ schedule: e.target.value })}
                    />
                    {errors["definition.trigger.schedule"] && (
                      <p className="text-xs text-destructive">
                        {errors["definition.trigger.schedule"]}
                      </p>
                    )}
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor={`${id}-tz`}>Zeitzone</Label>
                    <OptionSelect
                      id={`${id}-tz`}
                      value={trigger.timezone ?? "UTC"}
                      disabled={pending}
                      onValueChange={(timezone) => setTrigger({ timezone })}
                    >
                      {timezones.map((tz) => (
                        <option key={tz} value={tz}>
                          {tz}
                        </option>
                      ))}
                    </OptionSelect>
                  </div>
                </>
              )}

              {trigger.type === "webhook" && (
                <div className="space-y-2 md:col-span-2">
                  <p className="text-sm text-muted-foreground">
                    {flow?.hookTokenPrefix
                      ? `Adresse: ${apiOrigin.replace(/\/$/, "")}/v1/automation-hooks/${flow.hookTokenPrefix}…`
                      : "Die Adresse wird beim Speichern erzeugt und einmal angezeigt."}
                  </p>
                  <label className="flex items-center gap-2 text-sm">
                    <Switch
                      checked={requireSignature}
                      disabled={pending}
                      onCheckedChange={setRequireSignature}
                    />
                    Signatur verlangen (<code>X-Manduo-Signature</code>)
                  </label>
                </div>
              )}

              {trigger.type === "manual" && (
                <p className="text-sm text-muted-foreground md:col-span-2">
                  Starte den Flow über „Testlauf“, per API (
                  <code>POST /v1/automations/&#123;id&#125;/run</code>) oder aus
                  n8n. Die Eingabe steht als <code>trigger.data</code> bereit.
                </p>
              )}
            </div>

            <div className="space-y-2 pt-2">
              <p className="text-sm font-medium">Nur starten, wenn</p>
              <ConditionEditor
                value={trigger.filter}
                operators={catalog.operators}
                disabled={pending}
                onChange={(filter) => setTrigger({ filter })}
              />
            </div>
          </section>

          <section className="space-y-3">
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold">Schritte</h2>
              <InfoHint
                content={`Werte dürfen Ausdrücke wie {{ trigger.objectId }} enthalten. Filter: ${catalog.filters.join(", ")}, etwa {{ vars.name | default: "unbekannt" }}.`}
              />
            </div>
            <StepList
              steps={definition.steps}
              path="steps"
              ctx={{ catalog, errors: stepErrors, disabled: pending, taken }}
              onChange={(steps) => setDefinition((d) => ({ ...d, steps }))}
            />
          </section>

          <section className="rounded-lg bg-muted/40 p-3 text-xs text-muted-foreground">
            <p className="mb-1 font-medium text-foreground">Verfügbare Werte</p>
            <p className="flex flex-wrap gap-x-3 gap-y-1 font-mono">
              {fields.map((f) => (
                <span key={f}>{`{{ ${f} }}`}</span>
              ))}
            </p>
          </section>
        </TabsContent>

        <TabsContent value="json" className="space-y-2 pt-4">
          <Label htmlFor={`${id}-json`}>Definition</Label>
          <Textarea
            id={`${id}-json`}
            value={json}
            rows={24}
            spellCheck={false}
            disabled={pending}
            className="font-mono text-xs"
            onChange={(e) => setJSON(e.target.value)}
          />
          <p className="text-xs text-muted-foreground">
            Dasselbe Format nutzt die API und die eingebettete Engine{" "}
            <code>api/pkg/flows</code>. Zum Teilen exportieren oder Vorlagen
            einfügen.
          </p>
        </TabsContent>
      </Tabs>

      {error && (
        <div role="alert" className="space-y-1 text-sm text-destructive">
          <p>{error}</p>
          {Object.entries(errors)
            .filter(
              ([k]) =>
                !k.startsWith("definition.steps") &&
                ![
                  "name",
                  "definition.trigger.event",
                  "definition.trigger.schedule",
                ].includes(k)
            )
            .map(([k, v]) => (
              <p key={k}>
                <code>{k}</code>: {v}
              </p>
            ))}
        </div>
      )}

      <div className="flex justify-end gap-2">
        <Button type="submit" disabled={pending || !name.trim()}>
          <SaveIcon aria-hidden /> {pending ? "Speichere …" : "Speichern"}
        </Button>
      </div>

      <CredentialsDialog
        credentials={credentials}
        apiOrigin={apiOrigin}
        onClose={() => setCredentials(null)}
      />
    </form>
  )
}
