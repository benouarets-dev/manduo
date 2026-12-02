import { CheckCircle2Icon, FileSignatureIcon, XCircleIcon } from "lucide-react"

import {
  createSignatureRequest,
  signSignatureRequest,
  type SignatureRequestItem,
} from "./signature-actions"
import { CreateDialog } from "@/components/create-dialog"
import { TextAreaField, TextField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { formatDateTime } from "@/lib/dates"

const statusConfig = {
  pending: ["Ausstehend", "warning"],
  signed: ["Unterschrieben", "success"],
  declined: ["Abgelehnt", "destructive"],
} as const

export function SignaturesSection({
  customerId,
  scopeType,
  scopeId,
  items,
  canRequest,
  canSign,
}: {
  customerId: string
  scopeType: "document" | "project" | "quote"
  scopeId: string
  items: SignatureRequestItem[]
  canRequest: boolean
  canSign: boolean
}) {
  return (
    <SettingsSection
      title="Abnahmen & Signaturen"
      description="Digitale Abnahmeprotokolle und Vertragsunterschriften mit unveränderlichem SHA-256-Prüfprotokoll."
      action={
        canRequest && (
          <CreateDialog
            compact
            trigger="Abnahme anfordern"
            title="Neues Abnahmeprotokoll"
            action={createSignatureRequest.bind(
              null,
              customerId,
              scopeType,
              scopeId
            )}
            submit="Anfordern"
          >
            <TextField
              name="title"
              label="Titel"
              placeholder="z. B. Abnahmeprotokoll Go-Live"
              maxLength={200}
              required
            />
            <TextAreaField
              name="description"
              label="Abnahmetext / Leistungsbeschreibung"
              placeholder="Beschreibe den abzunehmenden Leistungsumfang …"
              maxLength={4000}
            />
          </CreateDialog>
        )
      }
    >
      {items.length === 0 ? (
        <p className="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          Noch keine Abnahmeprotokolle vorhanden.
        </p>
      ) : (
        <ul className="flex flex-col gap-3">
          {items.map((item) => {
            const [label, variant] = statusConfig[item.status]
            return (
              <li
                key={item.id}
                className="flex flex-col gap-3 rounded-xl border bg-card p-4"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <FileSignatureIcon
                      aria-hidden
                      className="size-4 shrink-0 text-muted-foreground"
                    />
                    <span className="font-medium">{item.title}</span>
                  </div>
                  <Badge variant={variant}>{label}</Badge>
                </div>
                {item.description && (
                  <p className="text-sm whitespace-pre-wrap text-muted-foreground">
                    {item.description}
                  </p>
                )}
                {item.status !== "pending" && item.signedAt && (
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
                    <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                      {item.status === "signed" ? (
                        <CheckCircle2Icon
                          aria-hidden
                          className="size-3.5 text-kumo-success"
                        />
                      ) : (
                        <XCircleIcon
                          aria-hidden
                          className="size-3.5 text-kumo-danger"
                        />
                      )}
                      {item.signerName}
                      {item.signerEmail ? ` (${item.signerEmail})` : ""}
                    </span>
                    <span className="tabular-nums">
                      {formatDateTime(item.signedAt)}
                    </span>
                    {item.signatureHash && (
                      <code className="font-mono text-[11px]">
                        SHA-256: {item.signatureHash.slice(0, 16)}…
                      </code>
                    )}
                  </div>
                )}
                {item.status === "pending" && canSign && (
                  <div className="flex flex-wrap items-center gap-2 pt-1">
                    <CreateDialog
                      compact
                      trigger="Unterschreiben"
                      title={item.title}
                      description="Mit deiner Unterschrift bestätigst du die verbindliche Abnahme. Zeitstempel und Dokument-Hash werden unveränderlich protokolliert."
                      action={signSignatureRequest.bind(null, item.id, true)}
                      submit="Verbindlich unterschreiben"
                    >
                      <TextField
                        name="signerName"
                        label="Vollständiger Name"
                        placeholder="Vor- und Nachname"
                        maxLength={150}
                        required
                      />
                    </CreateDialog>
                    <CreateDialog
                      compact
                      outline
                      trigger="Ablehnen"
                      title={`${item.title} ablehnen`}
                      action={signSignatureRequest.bind(null, item.id, false)}
                      submit="Ablehnung protokollieren"
                    >
                      <TextField
                        name="signerName"
                        label="Vollständiger Name"
                        placeholder="Vor- und Nachname"
                        maxLength={150}
                        required
                      />
                    </CreateDialog>
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </SettingsSection>
  )
}
