"use client"

import { FileIcon, FileSignatureIcon, LockIcon } from "lucide-react"
import { createContext, useContext, useId, useState } from "react"

import { SelectField } from "@/components/field"
import type { Document } from "@/lib/api"

/** Schritte „Signatur“ und „Freigabe“ liegen auf getrennten Seiten und teilen sich die Wahl. */
const SignableContext = createContext<
  [boolean, (signable: boolean) => void] | null
>(null)

export function SignableProvider({
  document,
  children,
}: {
  document?: Document
  children: React.ReactNode
}) {
  const state = useState(Boolean(document?.signable))
  return (
    <SignableContext.Provider value={state}>
      {children}
    </SignableContext.Provider>
  )
}

function useSignable() {
  const state = useContext(SignableContext)
  if (!state) throw new Error("SignableProvider fehlt")
  return state
}

const modes = [
  {
    value: false,
    icon: FileIcon,
    title: "Normales Dokument",
    description:
      "Wird abgelegt und, wenn gewünscht, im Portal für den Kunden freigegeben.",
  },
  {
    value: true,
    icon: FileSignatureIcon,
    title: "Zum Signieren",
    description:
      "Du platzierst Signaturfelder und forderst Unterschriften an. Bleibt bis zur Signaturanfrage intern.",
  },
] as const

export function SignableModeField() {
  const [signable, setSignable] = useSignable()
  const name = useId()
  return (
    <fieldset className="grid gap-3 sm:grid-cols-2">
      <legend className="sr-only">Art des Dokuments</legend>
      {signable && <input type="hidden" name="signable" value="on" />}
      {modes.map(({ value, icon: Icon, title, description }) => (
        <label
          key={title}
          className="group relative flex cursor-pointer flex-col gap-3 rounded-xl border bg-card p-4 transition-colors hover:bg-muted/40 has-checked:border-primary has-checked:bg-primary/5 has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
        >
          <input
            type="radio"
            name={name}
            checked={signable === value}
            onChange={() => setSignable(value)}
            className="peer sr-only"
          />
          <span
            aria-hidden
            className="absolute top-6 right-6 size-4 rounded-full border-2 border-input group-has-checked:border-[5px] group-has-checked:border-primary"
          />
          <span className="flex size-9 items-center justify-center rounded-lg bg-muted text-muted-foreground group-has-checked:bg-primary group-has-checked:text-primary-foreground">
            <Icon className="size-4.5" aria-hidden />
          </span>
          <span className="flex flex-col gap-1">
            <span className="font-medium">{title}</span>
            <span className="text-xs leading-relaxed text-muted-foreground">
              {description}
            </span>
          </span>
        </label>
      ))}
    </fieldset>
  )
}

export function VisibilityField({ document }: { document?: Document }) {
  const [signable] = useSignable()
  const [visibility, setVisibility] = useState<string>(
    document?.signable ? "internal" : (document?.visibility ?? "internal")
  )

  if (signable) {
    return (
      <div className="flex items-start gap-3 rounded-xl border bg-muted/30 p-4 text-sm">
        <input type="hidden" name="visibility" value="internal" />
        <LockIcon
          className="mt-0.5 size-4 shrink-0 text-muted-foreground"
          aria-hidden
        />
        <span className="flex flex-col gap-1">
          <span className="font-medium">Intern bis zur Signaturanfrage</span>
          <span className="text-xs leading-relaxed text-muted-foreground">
            Dokumente zum Signieren sehen freigabeberechtigte Kontakte im Portal
            erst mit einer aktiven Signaturanfrage und danach als
            unterschriebene Version.
          </span>
        </span>
      </div>
    )
  }

  return (
    <SelectField
      name="visibility"
      label="Sichtbarkeit"
      value={visibility}
      onValueChange={(value) => setVisibility(value)}
    >
      <option value="internal">Nur intern</option>
      <option value="customer">Auch für den Kunden</option>
      {document?.visibility === "contacts" && (
        <option value="contacts">Ausgewählte Kontakte</option>
      )}
    </SelectField>
  )
}
