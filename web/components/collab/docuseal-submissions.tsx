import { NewTabHint } from "@/components/new-tab-hint"
import {
  DownloadIcon,
  ExternalLinkIcon,
  EyeIcon,
  FileCheck2Icon,
  FileSignatureIcon,
  PenToolIcon,
} from "lucide-react"

import { signNativeSubmission } from "./docuseal-actions"
import { LocationField } from "./location-field"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextField } from "@/components/field"
import { IconTip } from "@/components/icon-tip"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { DocuSealSubmission, SignatureField } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

const statusLabels: Record<
  DocuSealSubmission["status"],
  {
    label: string
    variant: "outline" | "default" | "success" | "destructive" | "warning"
  }
> = {
  pending: { label: "Ausstehend", variant: "outline" },
  partially_signed: { label: "Teilweise signiert", variant: "warning" },
  completed: { label: "Signiert", variant: "success" },
  declined: { label: "Abgelehnt", variant: "destructive" },
  expired: { label: "Abgelaufen", variant: "outline" },
}

const signerStatusLabels: Record<string, string> = {
  pending: "Offen",
  opened: "Geöffnet",
  completed: "Signiert",
  declined: "Abgelehnt",
}

export function DocuSealSubmissionsSection({
  documentId,
  submissions,
  portal = false,
  fields = [],
}: {
  documentId: string
  submissions: DocuSealSubmission[]
  portal?: boolean
  /** Felder des Dokuments; Ausfüllfelder (Text mit key) und Orte werden beim Signieren abgefragt. */
  fields?: SignatureField[]
}) {
  if (submissions.length === 0) return null

  const auditBase = `/documents/${encodeURIComponent(documentId)}/docuseal`
  const fileBase = `/documents/${encodeURIComponent(documentId)}/file`

  return (
    <div className="mt-6">
      <SettingsSection
        title="Elektronische Signaturen"
        description="Unterschriftsanfragen je fester Dokumentversion (Manduo nativ oder DocuSeal) mit archiviertem Ergebnis und Audit-Protokoll."
      >
        <DataTable
          columns={[
            "Anfrage",
            "Unterzeichnende",
            "Status",
            "Archivierung",
            "Datum",
            "",
          ]}
          empty="Keine Signaturanfragen vorhanden."
          rows={submissions.map((sub) => {
            const st = statusLabels[sub.status] ?? {
              label: sub.status,
              variant: "outline" as const,
            }
            const canNativeSign =
              sub.provider === "manduo" &&
              (sub.status === "pending" || sub.status === "partially_signed")
            const pendingSigners = sub.signers.filter(
              (s) => s.status !== "completed" && s.status !== "declined"
            )
            // Je Platzhalter ein Eingabefeld; die API prüft, welche die gewählte Person ausfüllt.
            const signerRoles = sub.signers.map((s) => s.role.toLowerCase())
            const keyOf = (f: SignatureField) => f.key || f.id
            const fillFields = fields.filter(
              (f, i, all) =>
                ((f.type === "text" && f.key) || f.type === "location") &&
                all.findIndex((o) => keyOf(o) === keyOf(f)) === i &&
                (pendingSigners.some(
                  (s) => s.role.toLowerCase() === f.role.toLowerCase()
                ) ||
                  !signerRoles.includes(f.role.toLowerCase()))
            )
            return [
              <div key="t" className="flex flex-col gap-0.5">
                <span className="inline-flex items-center gap-1.5 font-medium">
                  <FileSignatureIcon
                    aria-hidden
                    className="size-3.5 text-muted-foreground"
                  />
                  {sub.title}
                </span>
                <span className="text-xs text-muted-foreground">
                  {sub.provider === "docuseal" ? "DocuSeal" : "Manduo nativ"} ·
                  Ausgangsversion v{sub.documentVersion} ·{" "}
                  {sub.signatureLevel.toUpperCase()} · SHA-256{" "}
                  <code className="font-mono">
                    {sub.documentSha256.slice(0, 12)}
                  </code>
                </span>
              </div>,
              <div key="s" className="flex flex-col gap-1">
                {sub.signers.map((signer, idx) => (
                  <div
                    key={`${signer.email}-${idx}`}
                    className="flex flex-wrap items-center gap-1.5 text-xs"
                  >
                    <span className="font-medium">{signer.name}</span>
                    {signer.role && (
                      <span className="text-muted-foreground">
                        ({signer.role})
                      </span>
                    )}
                    <Badge
                      variant={
                        signer.status === "completed"
                          ? "success"
                          : signer.status === "declined"
                            ? "destructive"
                            : "outline"
                      }
                    >
                      {signerStatusLabels[signer.status] ?? signer.status}
                    </Badge>
                    {signer.embedUrl &&
                      signer.status !== "completed" &&
                      signer.status !== "declined" && (
                        <a
                          href={signer.embedUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-0.5 text-link hover:underline"
                        >
                          Signatur öffnen
                          <ExternalLinkIcon aria-hidden className="size-3" />
                          <NewTabHint />
                        </a>
                      )}
                  </div>
                ))}
              </div>,
              <Badge key="st" variant={st.variant}>
                {st.label}
              </Badge>,
              <div key="arch" className="flex flex-wrap items-center gap-1.5">
                {sub.signedDocumentVersion ? (
                  <a
                    href={`${fileBase}?version=${sub.signedDocumentVersion}`}
                    download
                    className="inline-flex items-center gap-1 text-xs font-medium text-link hover:underline"
                  >
                    <FileCheck2Icon className="size-3.5" />
                    Signierte v{sub.signedDocumentVersion}
                  </a>
                ) : (
                  <span className="text-xs text-muted-foreground">–</span>
                )}
              </div>,
              <span key="d" className="text-xs text-muted-foreground">
                {formatDateTime(sub.completedAt ?? sub.createdAt)}
              </span>,
              <div key="act" className="flex justify-end gap-1">
                {canNativeSign && (
                  <CreateDialog
                    icon={<PenToolIcon />}
                    trigger="Nativ signieren oder ablehnen"
                    title={sub.title}
                    description="Verbindliche elektronische Signatur direkt in Manduo mit SHA-256-Siegel und Audit-Protokoll."
                    action={signNativeSubmission.bind(null, sub.id, portal)}
                    submit="Bestätigen"
                  >
                    {/* Im Portal unterschreibt jeder nur den eigenen Platz; die Verwaltung kann vor Ort
                        für eine Partei erfassen (wird im Nachweis vermerkt). */}
                    {!portal && pendingSigners.length > 0 && (
                      <SelectField
                        name="signerEmail"
                        label="Unterzeichnende Partei (vor Ort erfasst, wird vermerkt)"
                        defaultValue={pendingSigners[0]?.email ?? ""}
                      >
                        {pendingSigners.map((s) => (
                          <option key={s.email} value={s.email}>
                            {s.name} ({s.role || s.email})
                          </option>
                        ))}
                      </SelectField>
                    )}
                    <TextField
                      name="signerName"
                      label="Vollständiger Name"
                      defaultValue={pendingSigners[0]?.name ?? ""}
                      required
                    />
                    {fillFields.map((f) => {
                      const label =
                        pendingSigners.length > 1
                          ? `${f.label} (${f.role})`
                          : f.label
                      return f.type === "location" ? (
                        <LocationField
                          key={keyOf(f)}
                          name={`value.${keyOf(f)}`}
                          label={label}
                          portal={portal}
                          required={f.required}
                        />
                      ) : (
                        <TextField
                          key={keyOf(f)}
                          name={`value.${keyOf(f)}`}
                          label={label}
                          maxLength={500}
                        />
                      )
                    })}
                    <SelectField
                      name="decision"
                      label="Entscheidung"
                      defaultValue="accept"
                    >
                      <option value="accept">Verbindlich unterzeichnen</option>
                      <option value="decline">Ablehnen / Abbrechen</option>
                    </SelectField>
                  </CreateDialog>
                )}
                {sub.hasAuditLog && (
                  <>
                    <IconTip label="Audit-Protokoll ansehen (neuer Tab)">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        nativeButton={false}
                        render={
                          <a
                            href={`${auditBase}/${encodeURIComponent(sub.id)}/audit-log?inline=1`}
                            target="_blank"
                            rel="noreferrer"
                          />
                        }
                      >
                        <EyeIcon />
                      </Button>
                    </IconTip>
                    <IconTip label="Audit-Protokoll PDF herunterladen">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        nativeButton={false}
                        render={
                          <a
                            href={`${auditBase}/${encodeURIComponent(sub.id)}/audit-log`}
                            download
                          />
                        }
                      >
                        <DownloadIcon />
                      </Button>
                    </IconTip>
                  </>
                )}
              </div>,
            ]
          })}
        />
      </SettingsSection>
    </div>
  )
}
