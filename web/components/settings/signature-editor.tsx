"use client"

import {
  BoldIcon,
  BracesIcon,
  ImageIcon,
  ItalicIcon,
  LinkIcon,
  ListIcon,
  PenLineIcon,
  RemoveFormattingIcon,
  ScaleIcon,
  SendIcon,
  UnderlineIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  saveMailSignature,
  sendMailTest,
  type MailSignatureTarget,
} from "./outlook-actions"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"

const placeholders = [
  ["{{name}}", "Name"],
  ["{{position}}", "Position"],
  ["{{email}}", "E-Mail"],
  ["{{telefon}}", "Telefon"],
  ["{{firma}}", "Firma"],
] as const

// Die Editorfläche ist immer weiß wie eine E-Mail; die Werkzeuge bleiben auch im Dark Mode dunkel.
const paperButton =
  "text-neutral-700 hover:bg-neutral-200 hover:text-neutral-950 dark:text-neutral-700 dark:hover:bg-neutral-200 dark:hover:text-neutral-950"

/** Fragt eine Adresse ab, ohne die Textauswahl im Editor zu verlieren. */
function UrlTool({
  label,
  icon,
  prompt,
  onInsert,
}: {
  label: string
  icon: React.ReactNode
  prompt: string
  onInsert: (url: string, range?: Range) => void
}) {
  const [open, setOpen] = React.useState(false)
  const [url, setUrl] = React.useState("")
  const range = React.useRef<Range | undefined>(undefined)
  const id = React.useId()
  const valid = /^(https?:\/\/|mailto:|tel:)\S+$/i.test(url.trim())

  function insert() {
    if (!valid) return
    setOpen(false)
    onInsert(url.trim(), range.current)
    setUrl("")
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (next) {
          const selection = window.getSelection()
          range.current =
            selection && selection.rangeCount > 0
              ? selection.getRangeAt(0).cloneRange()
              : undefined
        }
        setOpen(next)
      }}
    >
      <PopoverTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className={paperButton}
            aria-label={label}
            title={label}
            onMouseDown={(e) => e.preventDefault()}
          />
        }
      >
        {icon}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-80">
        <Label htmlFor={id}>{prompt}</Label>
        <div className="flex gap-2">
          <Input
            id={id}
            type="url"
            inputMode="url"
            autoComplete="url"
            placeholder="https://…"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault()
                insert()
              }
            }}
          />
          <Button type="button" disabled={!valid} onClick={insert}>
            Einfügen
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  )
}

/** Werkzeugleiste des visuellen Editors; nutzt die Bearbeitungsbefehle des Browsers. */
function Toolbar({
  onCommand,
  withPlaceholders,
}: {
  onCommand: (command: string, value?: string, range?: Range) => void
  withPlaceholders: boolean
}) {
  const tool = (label: string, icon: React.ReactNode, run: () => void) => (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className={paperButton}
      aria-label={label}
      title={label}
      // Die Auswahl im Editor darf beim Klick nicht verloren gehen.
      onMouseDown={(e) => e.preventDefault()}
      onClick={run}
    >
      {icon}
    </Button>
  )
  return (
    <div className="flex flex-wrap items-center gap-0.5 border-b border-neutral-200 bg-neutral-50 px-1.5 py-1">
      {tool("Fett", <BoldIcon />, () => onCommand("bold"))}
      {tool("Kursiv", <ItalicIcon />, () => onCommand("italic"))}
      {tool("Unterstrichen", <UnderlineIcon />, () => onCommand("underline"))}
      {tool("Liste", <ListIcon />, () => onCommand("insertUnorderedList"))}
      <UrlTool
        label="Link"
        icon={<LinkIcon />}
        prompt="Adresse des Links"
        onInsert={(url, range) => onCommand("createLink", url, range)}
      />
      <UrlTool
        label="Bild"
        icon={<ImageIcon />}
        prompt="Adresse des Bilds, etwa des Logos"
        onInsert={(url, range) => onCommand("insertImage", url, range)}
      />
      <label
        className="relative flex size-7 cursor-pointer items-center justify-center rounded-md hover:bg-neutral-100 has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
        title="Textfarbe"
      >
        <span className="size-3.5 rounded-sm border bg-gradient-to-br from-primary to-rose-500" />
        <input
          type="color"
          aria-label="Textfarbe"
          className="absolute inset-0 cursor-pointer opacity-0"
          onChange={(e) => onCommand("foreColor", e.target.value)}
        />
      </label>
      {tool("Formatierung entfernen", <RemoveFormattingIcon />, () =>
        onCommand("removeFormat")
      )}
      {withPlaceholders && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className={`ml-auto gap-1.5 ${paperButton}`}
                onMouseDown={(e) => e.preventDefault()}
              />
            }
          >
            <BracesIcon aria-hidden /> Platzhalter
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {placeholders.map(([value, label]) => (
              <DropdownMenuItem
                key={value}
                onClick={() => onCommand("insertText", value)}
              >
                {label}
                <code className="ml-auto pl-4 font-mono text-xs text-muted-foreground">
                  {value}
                </code>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  )
}

/**
 * Signatur eines Postfachs: visuell oder als HTML bearbeiten, speichern und per Testmail prüfen.
 * Manduo hängt sie unter jede E-Mail aus diesem Postfach. Mit `legalFooter` dasselbe für die
 * rechtliche Fußzeile, die unter jeder E-Mail an Kunden steht.
 */
export function SignatureEditor({
  target,
  title,
  initial,
  variant = "ghost",
  open: controlledOpen,
  onOpenChange,
}: {
  target: MailSignatureTarget
  title: string
  initial: string
  variant?: React.ComponentProps<typeof Button>["variant"]
  /** Von außen gesteuert, etwa aus einem Menü; dann ohne eigenen Knopf. */
  open?: boolean
  onOpenChange?: (open: boolean) => void
}) {
  const router = useRouter()
  const [ownOpen, setOwnOpen] = React.useState(false)
  const open = controlledOpen ?? ownOpen
  const setOpen = onOpenChange ?? setOwnOpen
  const [mode, setMode] = React.useState<"visual" | "html">("visual")
  const [html, setHtml] = React.useState(initial)
  const [to, setTo] = React.useState("")
  const [busy, setBusy] = React.useState<"" | "save" | "test">("")
  const editor = React.useRef<HTMLDivElement>(null)
  const legal = "legalFooter" in target
  const noun = legal ? "Fußzeile" : "Signatur"

  // Der visuelle Editor bekommt den Stand beim Öffnen und beim Wechsel aus dem HTML-Modus.
  const attach = React.useCallback(
    (node: HTMLDivElement | null) => {
      editor.current = node
      if (node && node.innerHTML !== html) node.innerHTML = html
    },
    // Nur beim Einhängen setzen, sonst springt der Cursor beim Tippen.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [mode, open]
  )

  const command = (name: string, value?: string, range?: Range) => {
    editor.current?.focus()
    if (range) {
      const selection = window.getSelection()
      selection?.removeAllRanges()
      selection?.addRange(range)
    }
    document.execCommand(name, false, value)
    setHtml(editor.current?.innerHTML ?? "")
  }

  async function save() {
    setBusy("save")
    const state = await saveMailSignature(target, html)
    setBusy("")
    if (state.error || state.errors) {
      toast.error(
        state.error ??
          Object.values(state.errors ?? {})[0] ??
          `${noun} konnte nicht gespeichert werden.`
      )
      return false
    }
    toast.success(`${noun} gespeichert.`)
    router.refresh()
    return true
  }

  async function test() {
    if (!(await save())) return
    setBusy("test")
    const state = await sendMailTest(target, to)
    setBusy("")
    if (state.error || state.errors) {
      toast.error(
        state.error ??
          Object.values(state.errors ?? {})[0] ??
          "Testmail konnte nicht gesendet werden."
      )
      return
    }
    toast.success(`Testmail an ${to.trim() || "dich"} gesendet.`)
  }

  return (
    <>
      {controlledOpen === undefined && (
        <Button
          type="button"
          size="sm"
          variant={variant}
          onClick={() => {
            setHtml(initial)
            setOpen(true)
          }}
        >
          {legal ? <ScaleIcon aria-hidden /> : <PenLineIcon aria-hidden />}
          {legal ? "Fußzeile bearbeiten" : "Signatur"}
        </Button>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>
              {legal
                ? "Steht klein unter jeder E-Mail an Kunden, unter der Signatur: etwa Inhaber, Impressum, Datenschutz und Vertraulichkeitshinweis. Benachrichtigungen an Mitarbeiter bekommen sie nicht."
                : "Steht unter jeder E-Mail aus diesem Postfach. Platzhalter füllt Manduo mit den Angaben der Person, die sendet."}
            </DialogDescription>
          </DialogHeader>
          <Tabs
            value={mode}
            onValueChange={(value) => setMode(value as "visual" | "html")}
          >
            <TabsList>
              <TabsTrigger value="visual">Visuell</TabsTrigger>
              <TabsTrigger value="html">HTML</TabsTrigger>
            </TabsList>
          </Tabs>
          {mode === "visual" ? (
            <div className="overflow-hidden rounded-lg border bg-white text-neutral-900">
              <Toolbar onCommand={command} withPlaceholders={!legal} />
              <div
                ref={attach}
                contentEditable
                suppressContentEditableWarning
                role="textbox"
                aria-multiline
                aria-label={noun}
                className="max-h-96 min-h-48 overflow-y-auto p-4 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&_a]:text-blue-700 [&_a]:underline [&_img]:inline-block [&_img]:max-w-full [&_ul]:list-disc [&_ul]:pl-5"
                onInput={(e) => setHtml(e.currentTarget.innerHTML)}
              />
            </div>
          ) : (
            <Textarea
              aria-label={`${noun} als HTML`}
              value={html}
              onChange={(e) => setHtml(e.target.value)}
              className="min-h-64 font-mono text-xs"
              spellCheck={false}
            />
          )}
          <p className="text-xs text-muted-foreground">
            Bilder am besten als Link (https://…) einbinden, eingebettete Bilder
            vergrößern jede E-Mail. Skripte und Formulare entfernt Manduo beim
            Speichern.
          </p>
          <div className="flex flex-wrap items-end gap-2 rounded-lg border bg-muted/30 p-3">
            <div className="grid min-w-56 flex-1 gap-1.5">
              <Label htmlFor="signature-test-to">Testmail an</Label>
              <Input
                id="signature-test-to"
                type="email"
                placeholder="Leer lassen für deine eigene Adresse"
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </div>
            <Button
              type="button"
              variant="outline"
              disabled={busy !== ""}
              onClick={test}
            >
              {busy === "test" ? <Spinner /> : <SendIcon aria-hidden />}
              Speichern und Testmail senden
            </Button>
          </div>
          <DialogFooter>
            <Button
              type="button"
              disabled={busy !== ""}
              onClick={async () => {
                if (await save()) setOpen(false)
              }}
            >
              {busy === "save" && <Spinner />}
              Speichern
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
