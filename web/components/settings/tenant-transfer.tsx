"use client"

import { DownloadIcon, TriangleAlertIcon, UploadIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import { Progress } from "@/components/ui/progress"
import { Spinner } from "@/components/ui/spinner"

const route = "/settings/tenant-transfer"

const messages: Record<string, string> = {
  tenant_not_empty:
    "Dieser Mandant enthält schon Kunden, Rechnungen oder andere Geschäftsdaten. Übernehmen geht nur in einen leeren Mandanten.",
  transfer_schema_newer:
    "Das Archiv stammt aus einer neueren Manduo-Version. Diese Instanz muss zuerst aktualisiert werden.",
  tenant_exists:
    "Ein Mandant aus dem Archiv gibt es hier schon, etwa durch einen früheren Umzug.",
  transfer_invalid:
    "Die Datei ist kein Manduo-Umzugsarchiv oder sie ist beschädigt.",
  transfer_unavailable:
    "Der Umzug ist auf diesem Server nicht eingerichtet: Es fehlt der Eigentümerzugang zur Datenbank.",
  forbidden: "Nur Inhaber können Daten umziehen.",
  sandbox_unavailable: "Im Testbereich ist kein Umzug möglich.",
  body_too_large: "Das Archiv ist größer als 2 GB.",
}

function message(code: unknown) {
  return (
    (typeof code === "string" && messages[code]) ||
    "Der Umzug hat nicht geklappt. Bitte versuche es noch einmal."
  )
}

/** Lädt das Umzugsarchiv; Fehler erscheinen als Hinweis statt als heruntergeladene Datei. */
export function TenantTransferDownload() {
  const [busy, setBusy] = React.useState(false)
  async function download() {
    setBusy(true)
    try {
      const response = await fetch(route)
      if (!response.ok) {
        const body = await response.json().catch(() => null)
        toast.error(message(body?.code))
        return
      }
      const name =
        /filename="?([^";]+)"?/.exec(
          response.headers.get("Content-Disposition") ?? ""
        )?.[1] ?? "manduo-umzug.tar.gz"
      const url = URL.createObjectURL(await response.blob())
      const link = document.createElement("a")
      link.href = url
      link.download = name
      link.click()
      URL.revokeObjectURL(url)
    } catch {
      toast.error(message(null))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={busy}
      onClick={download}
    >
      {busy ? <Spinner /> : <DownloadIcon aria-hidden />}
      {busy ? "Wird erstellt …" : "Herunterladen"}
    </Button>
  )
}

type Phase = "idle" | "upload" | "import"

/** Spielt ein Umzugsarchiv in diesen, noch leeren Mandanten ein. */
export function TenantTransferImport() {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [file, setFile] = React.useState<File | null>(null)
  const [confirmed, setConfirmed] = React.useState(false)
  const [phase, setPhase] = React.useState<Phase>("idle")
  const [progress, setProgress] = React.useState(0)
  const [error, setError] = React.useState("")

  function reset(next: boolean) {
    if (phase !== "idle") return
    setOpen(next)
    if (!next) {
      setFile(null)
      setConfirmed(false)
      setError("")
    }
  }

  function start() {
    if (!file) return
    setError("")
    setProgress(0)
    setPhase("upload")
    // XMLHttpRequest statt fetch, weil nur hier der Upload-Fortschritt sichtbar ist.
    const xhr = new XMLHttpRequest()
    xhr.open("POST", route)
    xhr.setRequestHeader("Content-Type", "application/gzip")
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) setProgress((e.loaded / e.total) * 100)
    }
    xhr.upload.onload = () => setPhase("import")
    xhr.onerror = () => {
      setPhase("idle")
      setError(message(null))
    }
    xhr.onload = () => {
      let body: { code?: string; tenant?: string; rows?: number } | null = null
      try {
        body = JSON.parse(xhr.responseText)
      } catch {}
      if (xhr.status !== 200) {
        setPhase("idle")
        setError(message(body?.code))
        return
      }
      toast.success(
        `„${body?.tenant ?? "Mandant"}“ übernommen (${(body?.rows ?? 0).toLocaleString("de-DE")} Datensätze).`
      )
      // Der Mandant hat jetzt die IDs aus dem Archiv; alles frisch vom Server holen.
      router.replace("/")
      router.refresh()
    }
    xhr.send(file)
  }

  const running = phase !== "idle"
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => reset(true)}
      >
        <UploadIcon aria-hidden />
        Übernehmen
      </Button>
      <Dialog open={open} onOpenChange={reset}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Daten aus Umzugsarchiv übernehmen</DialogTitle>
            <DialogDescription>
              Überträgt die Daten eines anderen Mandanten in diesen neuen, etwa
              aus der Entwicklung.
            </DialogDescription>
          </DialogHeader>
          <Alert variant="destructive">
            <TriangleAlertIcon aria-hidden />
            <AlertTitle>Ersetzt diesen Mandanten vollständig</AlertTitle>
            <AlertDescription>
              Übernommen wird alles außer den Nutzern: Kunden, Rechnungen,
              Belege, Einstellungen, Testbereich und Protokoll. Was einem Nutzer
              aus dem Archiv gehört, geht an das Mitglied mit derselben
              E-Mail-Adresse, sonst bleibt es ohne Person oder geht an dich. Das
              geht nur, solange es hier noch keine Kunden, Rechnungen oder
              anderen Geschäftsdaten gibt. Anmeldung, Adresse und Mitglieder
              bleiben, du wirst Inhaber.
            </AlertDescription>
          </Alert>
          <div className="grid gap-1.5">
            <Label htmlFor="tenant-transfer-file">Umzugsarchiv (.tar.gz)</Label>
            <Input
              id="tenant-transfer-file"
              type="file"
              accept=".gz,.tar.gz,application/gzip"
              disabled={running}
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
          </div>
          <Label className="flex items-start gap-2 font-normal">
            <Checkbox
              checked={confirmed}
              disabled={running}
              onCheckedChange={(checked) => setConfirmed(checked === true)}
              className="mt-0.5"
            />
            Ich habe verstanden, dass die bisherigen Einstellungen dieses
            Mandanten verloren gehen.
          </Label>
          {running && (
            <div className="grid gap-1.5 text-sm text-muted-foreground">
              <Progress value={phase === "upload" ? progress : 100} />
              {phase === "upload"
                ? `Archiv wird hochgeladen … ${Math.round(progress)} %`
                : "Daten werden eingespielt. Das dauert bei vielen Belegen einige Minuten, bitte das Fenster offen lassen."}
            </div>
          )}
          {error && <p className="text-sm text-destructive">{error}</p>}
          <DialogFooter>
            <Button
              type="button"
              variant="destructive"
              disabled={!file || !confirmed || running}
              onClick={start}
            >
              {running && <Spinner />}
              Mandant ersetzen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
