"use client"

import { PlusIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { createDocuSealSubmission } from "./docuseal-actions"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import type { VersionPage } from "@/lib/api"

type SignerDraft = {
  id: number
  name: string
  email: string
  role: string
}

export function DocuSealCreateDialog({
  documentId,
  documentName,
  versions,
  docusealConnected = false,
  preferredProvider = "manduo",
  defaultLevel = "ses",
  defaultMessage = "",
  customerRole = "Auftraggeber",
  providerRole = "Auftragnehmer",
  fieldRoles = [],
}: {
  documentId: string
  documentName: string
  versions: VersionPage["items"]
  docusealConnected?: boolean
  preferredProvider?: "manduo" | "docuseal"
  defaultLevel?: "ses" | "aes" | "qes"
  defaultMessage?: string
  /** Rollen wie im Vertrag, damit Unterschrifts- und Ausfüllfelder zugeordnet werden. */
  customerRole?: string
  providerRole?: string
  /** Parteien aus dem Builder: je Partei ein Unterzeichner, damit die Felder ankommen. */
  fieldRoles?: string[]
}) {
  const [signers, setSigners] = useState<SignerDraft[]>(() =>
    (fieldRoles.length > 0 ? fieldRoles : [customerRole]).map((role, i) => ({
      id: i + 1,
      name: "",
      email: "",
      role,
    }))
  )
  const [nextId, setNextId] = useState(() => Math.max(fieldRoles.length, 1) + 1)
  const latestVersion = versions[0]?.version ?? 1

  const addSigner = () => {
    setSigners((prev) => [
      ...prev,
      {
        id: nextId,
        name: "",
        email: "",
        role:
          fieldRoles.length > 0
            ? (fieldRoles.find((r) => !prev.some((s) => s.role === r)) ??
              `Partei ${prev.length + 1}`)
            : prev.length === 1
              ? providerRole
              : `Unterzeichner ${prev.length + 1}`,
      },
    ])
    setNextId((n) => n + 1)
  }

  const updateSigner = (
    id: number,
    field: "name" | "email" | "role",
    value: string
  ) => {
    setSigners((prev) =>
      prev.map((s) => (s.id === id ? { ...s, [field]: value } : s))
    )
  }

  const removeSigner = (id: number) => {
    setSigners((prev) =>
      prev.length > 1 ? prev.filter((s) => s.id !== id) : prev
    )
  }

  return (
    <CreateDialog
      compact
      trigger="Zur Unterschrift senden"
      title="Elektronische Unterschrift anfordern"
      description="Startet eine Mehrparteien-Signaturanfrage aus einer festen PDF-Version – nativ in Manduo (ohne externe Verbindung) oder optional über DocuSeal. Nach Abschluss werden signiertes PDF und Audit-Protokoll automatisch archiviert."
      action={createDocuSealSubmission.bind(null, documentId)}
      submit="Anfrage starten"
    >
      <input
        type="hidden"
        name="signersJson"
        value={JSON.stringify(
          signers.map(({ name, email, role }) => ({ name, email, role }))
        )}
      />
      <SelectField
        name="provider"
        label="Signaturweg"
        defaultValue={
          docusealConnected && preferredProvider === "docuseal"
            ? "docuseal"
            : "manduo"
        }
      >
        <option value="manduo">
          Manduo nativ (ohne externe DocuSeal-Verbindung)
        </option>
        {docusealConnected && (
          <option value="docuseal">DocuSeal (verbundene Instanz)</option>
        )}
      </SelectField>
      <SelectField
        name="version"
        label="Feste Dokumentversion"
        defaultValue={String(latestVersion)}
      >
        {versions.map((v) => (
          <option key={v.version} value={v.version}>
            Version {v.version} · {v.filename}
          </option>
        ))}
      </SelectField>
      <TextField
        name="title"
        label="Titel der Anfrage"
        defaultValue={`${documentName} (Version ${latestVersion})`}
        maxLength={200}
      />
      <SelectField
        name="signatureLevel"
        label="Signaturstufe (eIDAS)"
        defaultValue={defaultLevel}
        hint="SES: formfreie Verträge/Abnahmen · AES: erhöhte Beweiskraft & Integritätsschutz · QES: gesetzliche Schriftform (§ 126a BGB, QTSP)."
      >
        <option value="ses">SES – Einfach</option>
        <option value="aes">AES – Fortgeschritten</option>
        <option value="qes">QES – Qualifiziert (§ 126a BGB)</option>
      </SelectField>
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between">
          <Label>Unterzeichnende Parteien</Label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={addSigner}
            disabled={signers.length >= 10}
          >
            <PlusIcon /> Partei hinzufügen
          </Button>
        </div>
        <div className="flex flex-col gap-2">
          {signers.map((signer, index) => (
            <div
              key={signer.id}
              className="grid grid-cols-1 gap-2 rounded-md border p-2.5 sm:grid-cols-[1fr_1fr_0.9fr_auto]"
            >
              <Input
                value={signer.name}
                onChange={(e) =>
                  updateSigner(signer.id, "name", e.target.value)
                }
                placeholder={`Name (${index + 1})`}
                aria-label={`Name Unterzeichner ${index + 1}`}
                required
              />
              <Input
                type="email"
                value={signer.email}
                onChange={(e) =>
                  updateSigner(signer.id, "email", e.target.value)
                }
                placeholder="name@beispiel.de"
                aria-label={`E-Mail Unterzeichner ${index + 1}`}
                required
              />
              <Input
                value={signer.role}
                onChange={(e) =>
                  updateSigner(signer.id, "role", e.target.value)
                }
                placeholder="Rolle"
                aria-label={`Rolle Unterzeichner ${index + 1}`}
              />
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                onClick={() => removeSigner(signer.id)}
                disabled={signers.length <= 1}
                aria-label={`Unterzeichner ${index + 1} entfernen`}
              >
                <Trash2Icon />
              </Button>
            </div>
          ))}
        </div>
      </div>
      <TextAreaField
        name="message"
        label="Nachricht (optional)"
        defaultValue={defaultMessage}
        placeholder="Bitte prüfen und elektronisch unterzeichnen."
        rows={2}
      />
      {docusealConnected && (
        <label className="flex items-center gap-2 text-sm">
          <Checkbox name="sendEmail" defaultChecked />
          <span>Einladungs-E-Mails bei DocuSeal direkt versenden</span>
        </label>
      )}
    </CreateDialog>
  )
}
