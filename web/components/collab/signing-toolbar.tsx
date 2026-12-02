"use client"

import {
  ChevronDownIcon,
  DownloadIcon,
  EyeIcon,
  HistoryIcon,
  SaveIcon,
  SettingsIcon,
  SignatureIcon,
  UploadIcon,
  UserPlusIcon,
  XIcon,
} from "lucide-react"
import { useState } from "react"

import { uploadVersion } from "./actions"
import {
  createDocuSealSubmission,
  saveSigningPreferences,
  selfSignDocument,
} from "./docuseal-actions"
import { LocationField } from "./location-field"
import { useSignatureFields } from "./signature-builder"
import { VersionHistoryDialog } from "./version-history-dialog"
import { ActionForm, SubmitButton } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextField } from "@/components/field"
import { FileField } from "@/components/file-field"
import { InfoHint } from "@/components/info-hint"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import type { Document, SignatureField, SigningPreferences } from "@/lib/api"

type Dialogs = "send" | "self" | "preferences" | "versions" | "upload" | null

/** Parteien in der Reihenfolge, in der sie im Builder auftauchen. */
function rolesOf(fields: SignatureField[]) {
  const roles = [...new Set(fields.map((f) => f.role))]
  return roles.length > 0 ? roles : ["Partei 1"]
}

/** Felder, die eine Partei beim Signieren eingibt: Orte und Ausfüllfelder aus Verträgen. */
function askedFields(fields: SignatureField[], role: string) {
  const key = (f: SignatureField) => f.key || f.id
  return fields.filter(
    (f, i, all) =>
      f.role === role &&
      ((f.type === "text" && f.key) || f.type === "location") &&
      all.findIndex((o) => key(o) === key(f)) === i
  )
}

/**
 * Aktionen im Seitenkopf eines Dokuments zum Signieren, angelehnt an DocuSeal: selbst
 * unterschreiben, an Empfänger senden und speichern samt weiterer Aktionen.
 */
export function SigningToolbar({
  document,
  me,
  preferences,
  docusealConnected,
  preferredProvider,
  defaultLevel,
  defaultMessage,
}: {
  document: Document
  me: { name: string; email: string }
  preferences: SigningPreferences
  docusealConnected: boolean
  preferredProvider: "manduo" | "docuseal"
  defaultLevel: "ses" | "aes" | "qes"
  defaultMessage: string
}) {
  const { fields, dirty, saving, save } = useSignatureFields()
  const [dialog, setDialog] = useState<Dialogs>(null)
  const close = () => setDialog(null)
  const roles = rolesOf(fields)
  const fileUrl = `/documents/${encodeURIComponent(document.id)}/file`

  async function saveAndPreview() {
    // Fenster sofort öffnen, sonst blockiert der Browser es nach dem Speichern.
    const preview = window.open("", "_blank")
    if (await save()) {
      if (preview) preview.location.href = `${fileUrl}?inline=1`
    } else {
      preview?.close()
    }
  }

  return (
    <>
      <Button variant="ghost" onClick={() => setDialog("self")}>
        <SignatureIcon aria-hidden />
        Selbst unterschreiben
      </Button>
      <Button variant="outline" onClick={() => setDialog("send")}>
        <UserPlusIcon aria-hidden />
        Senden
      </Button>
      <ButtonGroup aria-label="Speichern und weitere Aktionen">
        <Button onClick={save} disabled={saving}>
          {saving ? <Spinner /> : <SaveIcon aria-hidden />}
          {dirty ? "Speichern" : "Gespeichert"}
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                size="icon"
                className="w-8 border-l! border-primary-foreground/20"
                aria-label="Weitere Aktionen"
              />
            }
          >
            <ChevronDownIcon aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-56">
            <DropdownMenuItem onClick={saveAndPreview}>
              <EyeIcon aria-hidden /> Speichern und Vorschau
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setDialog("preferences")}>
              <SettingsIcon aria-hidden /> Voreinstellungen
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setDialog("versions")}>
              <HistoryIcon aria-hidden /> Revisionen
            </DropdownMenuItem>
            <DropdownMenuLinkItem render={<a href={fileUrl} download />}>
              <DownloadIcon aria-hidden /> Download
            </DropdownMenuLinkItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => setDialog("upload")}>
              <UploadIcon aria-hidden /> Neue Version hochladen
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>

      <SendDialog
        open={dialog === "send"}
        onClose={close}
        document={document}
        roles={roles}
        preferences={preferences}
        dirty={dirty}
        saving={saving}
        onSave={save}
        docusealConnected={docusealConnected}
        preferredProvider={preferredProvider}
        defaultLevel={defaultLevel}
        defaultMessage={defaultMessage}
      />
      <SelfSignDialog
        open={dialog === "self"}
        onClose={close}
        document={document}
        roles={roles}
        fields={fields}
        me={me}
        dirty={dirty}
      />
      <PreferencesDialog
        open={dialog === "preferences"}
        onClose={close}
        documentId={document.id}
        roles={roles}
        preferences={preferences}
      />
      <VersionHistoryDialog
        document={document}
        open={dialog === "versions"}
        onOpenChange={(open) => !open && close()}
      />
      <CreateDialog
        hideTrigger
        open={dialog === "upload"}
        onOpenChange={(open) => setDialog(open ? "upload" : null)}
        trigger="Neue Version hochladen"
        title={`Neue Version für „${document.name}“`}
        description="Die neue Datei wird als nächste Version gespeichert. Alle früheren Versionen bleiben abrufbar."
        action={uploadVersion.bind(null, document.id)}
        submit="Version hochladen"
      >
        <FileField required />
      </CreateDialog>
    </>
  )
}

function NeedsCustomer() {
  return (
    <Alert>
      <AlertDescription>
        Zum Unterschreiben muss das Dokument einem Kunden zugeordnet sein. Das
        geht über „Bearbeiten“ in der Dokumentliste.
      </AlertDescription>
    </Alert>
  )
}

function UnsavedFields({
  saving,
  onSave,
}: {
  saving: boolean
  onSave: () => void
}) {
  return (
    <Alert>
      <AlertDescription className="flex items-center justify-between gap-3">
        Es gibt ungespeicherte Felder. Gesendet wird der gespeicherte Stand.
        <Button size="sm" variant="outline" onClick={onSave} disabled={saving}>
          {saving && <Spinner />}
          Jetzt speichern
        </Button>
      </AlertDescription>
    </Alert>
  )
}

type Recipient = { id: number; role: string; name: string; email: string }

function SendDialog({
  open,
  onClose,
  document,
  roles,
  preferences,
  dirty,
  saving,
  onSave,
  docusealConnected,
  preferredProvider,
  defaultLevel,
  defaultMessage,
}: {
  open: boolean
  onClose: () => void
  document: Document
  roles: string[]
  preferences: SigningPreferences
  dirty: boolean
  saving: boolean
  onSave: () => void
  docusealConnected: boolean
  preferredProvider: "manduo" | "docuseal"
  defaultLevel: "ses" | "aes" | "qes"
  defaultMessage: string
}) {
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Empfänger hinzufügen</DialogTitle>
          <DialogDescription>
            Je Partei eine Person, die „{document.name}“ unterschreibt.
          </DialogDescription>
        </DialogHeader>
        {open && (
          <SendForm
            document={document}
            roles={roles}
            preferences={preferences}
            dirty={dirty}
            saving={saving}
            onSave={onSave}
            onSent={onClose}
            docusealConnected={docusealConnected}
            preferredProvider={preferredProvider}
            defaultLevel={defaultLevel}
            defaultMessage={defaultMessage}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function SendForm({
  document,
  roles,
  preferences,
  dirty,
  saving,
  onSave,
  onSent,
  docusealConnected,
  preferredProvider,
  defaultLevel,
  defaultMessage,
}: {
  document: Document
  roles: string[]
  preferences: SigningPreferences
  dirty: boolean
  saving: boolean
  onSave: () => void
  onSent: () => void
  docusealConnected: boolean
  preferredProvider: "manduo" | "docuseal"
  defaultLevel: "ses" | "aes" | "qes"
  defaultMessage: string
}) {
  const [recipients, setRecipients] = useState<Recipient[]>(() =>
    roles.map((role, i) => {
      const preset = preferences.recipients.find((r) => r.role === role)
      return {
        id: i,
        role,
        name: preset?.name ?? "",
        email: preset?.email ?? "",
      }
    })
  )
  const [editMessage, setEditMessage] = useState(false)
  const nextId = Math.max(0, ...recipients.map((r) => r.id)) + 1
  const hasCustomer = Boolean(document.customerId)

  const change = (id: number, patch: Partial<Recipient>) =>
    setRecipients((prev) =>
      prev.map((r) => (r.id === id ? { ...r, ...patch } : r))
    )

  return (
    <ActionForm
      action={createDocuSealSubmission.bind(null, document.id)}
      submit="Senden"
      onSuccess={onSent}
      className="flex flex-col gap-4"
      footer={
        <div className="[&>button]:w-full [&>button]:justify-center">
          <SubmitButton pendingLabel="Wird gesendet …">Senden</SubmitButton>
        </div>
      }
    >
      {!hasCustomer && <NeedsCustomer />}
      {dirty && <UnsavedFields saving={saving} onSave={onSave} />}
      <input
        type="hidden"
        name="signersJson"
        value={JSON.stringify(
          recipients.map(({ role, name, email }) => ({ role, name, email }))
        )}
      />
      <input type="hidden" name="version" value="0" />
      <div className="flex flex-col gap-3">
        {recipients.map((r, index) => (
          <fieldset key={r.id} className="flex flex-col gap-1.5">
            <legend className="mb-1.5 flex w-full items-center justify-between text-sm font-medium">
              {roles.includes(r.role) ? (
                r.role
              ) : (
                <Input
                  aria-label={`Partei ${index + 1}`}
                  value={r.role}
                  maxLength={60}
                  className="h-7 w-48"
                  onChange={(e) => change(r.id, { role: e.target.value })}
                />
              )}
              {!roles.includes(r.role) && (
                <Button
                  variant="ghost"
                  size="icon-xs"
                  aria-label={`${r.role} entfernen`}
                  onClick={() =>
                    setRecipients((prev) => prev.filter((o) => o.id !== r.id))
                  }
                >
                  <XIcon />
                </Button>
              )}
            </legend>
            <div className="grid gap-2 sm:grid-cols-2">
              <Input
                aria-label={`Name ${r.role}`}
                placeholder="Name"
                value={r.name}
                maxLength={150}
                required
                onChange={(e) => change(r.id, { name: e.target.value })}
              />
              <Input
                type="email"
                aria-label={`E-Mail ${r.role}`}
                placeholder="E-Mail"
                value={r.email}
                required
                onChange={(e) => change(r.id, { email: e.target.value })}
              />
            </div>
          </fieldset>
        ))}
      </div>
      <Button
        variant="outline"
        className="w-full border-dashed text-muted-foreground"
        disabled={recipients.length >= 10}
        onClick={() =>
          setRecipients((prev) => [
            ...prev,
            {
              id: nextId,
              role: `Partei ${prev.length + 1}`,
              name: "",
              email: "",
            },
          ])
        }
      >
        <UserPlusIcon aria-hidden />
        Neu hinzufügen
      </Button>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <label className="flex cursor-pointer items-center gap-2 text-sm">
          <Checkbox name="ordered" defaultChecked={preferences.ordered} />
          Reihenfolge beibehalten
          <InfoHint
            title="Reihenfolge beibehalten"
            content="Die Parteien unterschreiben nacheinander in der angezeigten Reihenfolge. Die nächste Partei kann erst unterschreiben, wenn die vorherige fertig ist."
          />
        </label>
        <Button
          variant="link"
          size="sm"
          className="px-0"
          onClick={() => setEditMessage((v) => !v)}
          aria-expanded={editMessage}
        >
          Nachricht bearbeiten
        </Button>
      </div>
      <div className={editMessage ? "flex flex-col gap-3" : "hidden"}>
        <TextField name="title" label="Titel" placeholder={document.name} />
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Nachricht an die Empfänger
          <Textarea
            name="message"
            rows={4}
            maxLength={2000}
            defaultValue={defaultMessage}
          />
        </label>
        <div className="grid gap-3 sm:grid-cols-2">
          {docusealConnected && (
            <SelectField
              name="provider"
              label="Anbieter"
              defaultValue={preferredProvider}
            >
              <option value="manduo">Manduo</option>
              <option value="docuseal">DocuSeal</option>
            </SelectField>
          )}
          <SelectField
            name="signatureLevel"
            label="Signaturniveau"
            defaultValue={defaultLevel}
          >
            <option value="ses">Einfach (SES)</option>
            <option value="aes">Fortgeschritten (AES)</option>
            <option value="qes">Qualifiziert (QES)</option>
          </SelectField>
        </div>
      </div>
    </ActionForm>
  )
}

function SelfSignDialog({
  open,
  onClose,
  document,
  roles,
  fields,
  me,
  dirty,
}: {
  open: boolean
  onClose: () => void
  document: Document
  roles: string[]
  fields: SignatureField[]
  me: { name: string; email: string }
  dirty: boolean
}) {
  const [role, setRole] = useState(roles[0])
  const hasCustomer = Boolean(document.customerId)
  const current = roles.includes(role) ? role : roles[0]
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Selbst unterschreiben</DialogTitle>
          <DialogDescription>
            Du unterschreibst „{document.name}“ als einzige Partei. Manduo
            archiviert danach die signierte Fassung mit Nachweis.
          </DialogDescription>
        </DialogHeader>
        {open && (
          <ActionForm
            action={selfSignDocument.bind(null, document.id)}
            submit="Unterschreiben"
            onSuccess={onClose}
            className="flex flex-col gap-4"
            footer={
              <div className="[&>button]:w-full [&>button]:justify-center">
                <SubmitButton pendingLabel="Wird unterschrieben …">
                  Verbindlich unterschreiben
                </SubmitButton>
              </div>
            }
          >
            {!hasCustomer && <NeedsCustomer />}
            {dirty && (
              <Alert>
                <AlertDescription>
                  Ungespeicherte Felder werden nicht berücksichtigt.
                </AlertDescription>
              </Alert>
            )}
            {roles.length > 1 ? (
              <SelectField
                name="role"
                label="Partei"
                value={current}
                onValueChange={setRole}
              >
                {roles.map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </SelectField>
            ) : (
              <input type="hidden" name="role" value={current} />
            )}
            <TextField
              name="signerName"
              label="Vollständiger Name"
              defaultValue={me.name}
              required
            />
            <p className="-mt-2 text-xs text-muted-foreground">
              Unterschrieben mit {me.email}
            </p>
            {askedFields(fields, current).map((f) =>
              f.type === "location" ? (
                <LocationField
                  key={f.id}
                  name={`value.${f.key || f.id}`}
                  label={f.label}
                  portal={false}
                  required={f.required}
                />
              ) : (
                <TextField
                  key={f.id}
                  name={`value.${f.key || f.id}`}
                  label={f.label}
                  maxLength={500}
                  required={f.required}
                />
              )
            )}
          </ActionForm>
        )}
      </DialogContent>
    </Dialog>
  )
}

function PreferencesDialog({
  open,
  onClose,
  documentId,
  roles,
  preferences,
}: {
  open: boolean
  onClose: () => void
  documentId: string
  roles: string[]
  preferences: SigningPreferences
}) {
  const recipient = (role: string) =>
    preferences.recipients.find((r) => r.role === role)
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Voreinstellungen</DialogTitle>
          <DialogDescription>
            Gelten für jeden Versand dieses Dokuments und lassen sich beim
            Senden anpassen.
          </DialogDescription>
        </DialogHeader>
        {open && (
          <ActionForm
            action={saveSigningPreferences.bind(null, documentId)}
            submit="Speichern"
            onSuccess={onClose}
            className="flex flex-col gap-4"
            footer={
              <div className="[&>button]:w-full [&>button]:justify-center">
                <SubmitButton>Speichern</SubmitButton>
              </div>
            }
          >
            <Tabs defaultValue="allgemein">
              <TabsList className="w-full">
                <TabsTrigger value="allgemein" className="flex-1">
                  Allgemein
                </TabsTrigger>
                <TabsTrigger value="empfaenger" className="flex-1">
                  Empfänger
                </TabsTrigger>
              </TabsList>
              <TabsContent
                value="allgemein"
                keepMounted
                className="flex flex-col gap-4 pt-3"
              >
                <TextField
                  name="redirectUrl"
                  label="URL zur Weiterleitung nach Abschluss"
                  hint="Öffnet sich nach der Unterschrift über den persönlichen Link."
                  placeholder="https://"
                  defaultValue={preferences.redirectUrl}
                  maxLength={500}
                />
                <label className="flex flex-col gap-1.5 text-sm font-medium">
                  Abschlussnachricht
                  <Textarea
                    name="completionMessage"
                    rows={3}
                    maxLength={1000}
                    defaultValue={preferences.completionMessage}
                    placeholder="z. B. Vielen Dank, wir melden uns in Kürze."
                  />
                </label>
                <label className="flex cursor-pointer items-center justify-between gap-3 text-sm">
                  Reihenfolge beibehalten
                  <Switch name="ordered" defaultChecked={preferences.ordered} />
                </label>
              </TabsContent>
              <TabsContent
                value="empfaenger"
                keepMounted
                className="flex flex-col gap-3 pt-3"
              >
                <p className="text-sm text-muted-foreground">
                  Vorgemerkte Empfänger je Partei; der Senden-Dialog füllt sie
                  vor.
                </p>
                {roles.map((role) => (
                  <fieldset key={role} className="flex flex-col gap-1.5">
                    <legend className="mb-1.5 text-sm font-medium">
                      {role}
                    </legend>
                    <input type="hidden" name="recipientRole" value={role} />
                    <div className="grid gap-2 sm:grid-cols-2">
                      <Input
                        name="recipientName"
                        aria-label={`Name ${role}`}
                        placeholder="Name"
                        maxLength={150}
                        defaultValue={recipient(role)?.name}
                      />
                      <Input
                        name="recipientEmail"
                        type="email"
                        aria-label={`E-Mail ${role}`}
                        placeholder="E-Mail"
                        defaultValue={recipient(role)?.email}
                      />
                    </div>
                  </fieldset>
                ))}
              </TabsContent>
            </Tabs>
          </ActionForm>
        )}
      </DialogContent>
    </Dialog>
  )
}
