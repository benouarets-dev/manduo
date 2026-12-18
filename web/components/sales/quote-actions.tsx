"use client"

import {
  ChevronDownIcon,
  ClipboardCheckIcon,
  CopyIcon,
  DownloadIcon,
  EllipsisIcon,
  EyeIcon,
  PencilIcon,
  SendIcon,
  Trash2Icon,
  Undo2Icon,
} from "lucide-react"
import Link from "next/link"
import { startTransition, useActionState, useRef, useState } from "react"
import { toast } from "sonner"

import { ActionForm } from "@/components/action-form"
import { DeliveryMenu } from "@/components/delivery-menu"
import {
  copyQuote,
  deleteQuoteDraft,
  quoteAction,
  recordQuoteAcceptance,
} from "@/components/sales/actions"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Checkbox } from "@/components/ui/checkbox"
import { DateInput } from "@/components/ui/date-input"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Spinner } from "@/components/ui/spinner"
import type { Offer } from "@/lib/api"
import type { FormState } from "@/lib/form"

const confirmation = {
  send: {
    label: "Angebot absenden",
    description:
      "Die Angebotsfassung wird festgesetzt. Sie erhält eine Angebotsnummer, wird im Kundenportal sichtbar und der Kunde wird dort benachrichtigt.",
  },
  revise: {
    label: "Überarbeiten",
    description:
      "Es entsteht eine neue Version als Entwurf. Bis zum erneuten Versand sieht der Kunde das Angebot nicht, erteilte Freigaben werden ungültig.",
  },
  withdraw: {
    label: "Zurückziehen",
    description: "Der Kunde kann das Angebot nicht mehr annehmen.",
  },
  delete: {
    label: "Entwurf löschen",
    description: "Dieser Angebotsentwurf wird endgültig gelöscht.",
  },
}

type ConfirmAction = keyof typeof confirmation

export function QuoteActions({
  id,
  version,
  status,
  number,
  revision,
  pdfUrl,
  acceptance,
  tableRow,
  delivery,
}: {
  id: string
  version: number
  status: Offer["status"]
  number: Offer["number"]
  revision: number
  pdfUrl: string
  tableRow?: { href: string; editHref?: string; canWrite: boolean }
  acceptance?: {
    expired: boolean
    options: { index: number; label: string; selected: boolean }[]
  }
  /** Absenden per E-Mail, Post oder manuell; ein Entwurf wird dabei abgesendet. */
  delivery?: Omit<
    React.ComponentProps<typeof DeliveryMenu>,
    "kind" | "id" | "extraItems" | "draft" | "pdfUrl"
  >
}) {
  const row = Boolean(tableRow)
  const draft = status === "draft"
  const canDelete =
    (tableRow?.canWrite ?? true) && draft && number === null && revision === 1
  const canRevise = !draft && status !== "accepted"
  const canWithdraw = status === "sent"
  // Ohne Absenden-Menü bleibt „Angebot absenden“ der Hauptknopf.
  const mainShown = draft && !delivery
  const menuTrigger = useRef<HTMLButtonElement>(null)
  const mainButton = useRef<HTMLButtonElement>(null)
  const copyKey = useRef<string | null>(null)
  const [selected, setSelected] = useState<ConfirmAction>("send")
  const [acceptanceOpen, setAcceptanceOpen] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const confirm = (action: ConfirmAction) => {
    setSelected(action)
    setConfirmOpen(true)
  }
  const [state, submit, pending] = useActionState(
    async (previous: FormState, action: ConfirmAction | "copy") => {
      let result: FormState
      if (action === "copy") {
        const data = new FormData()
        copyKey.current ??= crypto.randomUUID()
        data.set("idempotencyKey", copyKey.current)
        result = await copyQuote(id, previous, data)
      } else if (action === "delete") {
        result = await deleteQuoteDraft(id, version, !row)
      } else {
        result = await quoteAction(id, action)
      }
      if (result.ok) {
        toast.success(
          action === "send"
            ? "Angebot versendet."
            : action === "delete"
              ? "Entwurf gelöscht."
              : "Gespeichert."
        )
      } else if (row && result.error) {
        toast.error(result.error)
      }
      return result
    },
    {}
  )

  return (
    <div className={row ? "flex justify-end" : "grid gap-2"}>
      {tableRow ? (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                ref={menuTrigger}
                variant="ghost"
                size="icon-sm"
                aria-label={`Aktionen für ${number ?? "Angebotsentwurf"}`}
                aria-busy={pending}
                disabled={pending}
              />
            }
          >
            {pending ? <Spinner /> : <EllipsisIcon aria-hidden />}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-56">
            <DropdownMenuLinkItem render={<Link href={tableRow.href} />}>
              <EyeIcon aria-hidden /> Details öffnen
            </DropdownMenuLinkItem>
            {tableRow.editHref && (
              <DropdownMenuLinkItem render={<Link href={tableRow.editHref} />}>
                <PencilIcon aria-hidden /> Entwurf bearbeiten
              </DropdownMenuLinkItem>
            )}
            <DropdownMenuLinkItem render={<a href={pdfUrl} download />}>
              <DownloadIcon aria-hidden /> PDF herunterladen
            </DropdownMenuLinkItem>
            {tableRow.canWrite && draft && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => confirm("send")}>
                  <SendIcon aria-hidden /> Angebot absenden
                </DropdownMenuItem>
                {canDelete && (
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => confirm("delete")}
                  >
                    <Trash2Icon aria-hidden /> Entwurf löschen
                  </DropdownMenuItem>
                )}
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <ButtonGroup aria-label="Angebotsaktionen" aria-busy={pending}>
            {draft && !delivery && (
              <Button
                ref={mainButton}
                type="button"
                className="px-2.5"
                disabled={pending}
                onClick={() => confirm("send")}
              >
                {pending ? <Spinner /> : <SendIcon aria-hidden />}
                Angebot absenden
              </Button>
            )}
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    ref={menuTrigger}
                    type="button"
                    variant={mainShown ? "default" : "outline"}
                    size={mainShown ? "icon" : "default"}
                    aria-label={
                      mainShown ? "Weitere Angebotsaktionen" : undefined
                    }
                    className={
                      mainShown
                        ? "w-8 border-l! border-primary-foreground/20"
                        : "px-2.5"
                    }
                    disabled={pending}
                  />
                }
              >
                {!mainShown && "Angebotsaktionen"}
                {pending && !mainShown ? (
                  <Spinner />
                ) : (
                  <ChevronDownIcon aria-hidden />
                )}
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="end"
                className="w-auto min-w-64 rounded-xl p-2 sm:min-w-72"
              >
                <DropdownMenuGroup>
                  <DropdownMenuLinkItem render={<a href={pdfUrl} download />}>
                    <DownloadIcon aria-hidden className="size-4" />
                    PDF herunterladen
                  </DropdownMenuLinkItem>
                  <DropdownMenuItem
                    onClick={() => startTransition(() => submit("copy"))}
                  >
                    <CopyIcon aria-hidden />
                    Als neues Angebot kopieren
                  </DropdownMenuItem>
                  {canWithdraw && acceptance && (
                    <DropdownMenuItem onClick={() => setAcceptanceOpen(true)}>
                      <ClipboardCheckIcon aria-hidden />
                      Als „Erhalten“ markieren
                    </DropdownMenuItem>
                  )}
                  {canRevise && (
                    <DropdownMenuItem onClick={() => confirm("revise")}>
                      <PencilIcon aria-hidden />
                      Überarbeiten
                    </DropdownMenuItem>
                  )}
                </DropdownMenuGroup>
                {(canDelete || canWithdraw) && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuGroup>
                      {canDelete && (
                        <DropdownMenuItem
                          variant="destructive"
                          onClick={() => confirm("delete")}
                        >
                          <Trash2Icon aria-hidden />
                          Entwurf löschen
                        </DropdownMenuItem>
                      )}
                      {canWithdraw && (
                        <DropdownMenuItem
                          variant="destructive"
                          onClick={() => confirm("withdraw")}
                        >
                          <Undo2Icon aria-hidden />
                          Zurückziehen
                        </DropdownMenuItem>
                      )}
                    </DropdownMenuGroup>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </ButtonGroup>
          {delivery && (draft || status === "sent") && (
            <DeliveryMenu
              kind="quote"
              id={id}
              draft={draft}
              pdfUrl={pdfUrl}
              {...delivery}
              extraItems={
                draft && (
                  <DropdownMenuItem onClick={() => confirm("send")}>
                    <SendIcon aria-hidden /> Nur im Portal absenden
                  </DropdownMenuItem>
                )
              }
            />
          )}
        </div>
      )}
      {acceptance && canWithdraw && (
        <Dialog open={acceptanceOpen} onOpenChange={setAcceptanceOpen}>
          <DialogContent finalFocus={menuTrigger}>
            <DialogHeader>
              <DialogTitle>Erhaltene Annahme erfassen</DialogTitle>
              <DialogDescription>
                Erfasse die Annahme, die du außerhalb des Kundenportals erhalten
                hast. Manduo legt daraus einen Auftrag an.
              </DialogDescription>
            </DialogHeader>
            <ActionForm
              action={recordQuoteAcceptance.bind(null, id, revision)}
              submit="Als „Erhalten“ markieren"
              onSuccess={() => {
                setAcceptanceOpen(false)
                toast.success("Annahme erfasst.")
              }}
            >
              <div className="space-y-2">
                <Label htmlFor="quote-accepted-on">
                  Annahmedatum{acceptance.expired ? "" : " (optional)"}
                </Label>
                <DateInput
                  id="quote-accepted-on"
                  name="acceptedOn"
                  required={acceptance.expired}
                />
                {acceptance.expired && (
                  <p className="text-xs text-muted-foreground">
                    Bei einem abgelaufenen Angebot ist das Annahmedatum
                    erforderlich.
                  </p>
                )}
              </div>
              {acceptance.options.length > 0 && (
                <fieldset className="space-y-2">
                  <legend className="mb-2 text-sm font-medium">
                    Beauftragte optionale Positionen
                  </legend>
                  {acceptance.options.map(({ index, label, selected }) => (
                    <label
                      key={index}
                      className="flex items-start gap-2 text-sm"
                    >
                      <Checkbox
                        name="selection"
                        value={String(index)}
                        defaultChecked={selected}
                      />
                      <span>{label}</span>
                    </label>
                  ))}
                </fieldset>
              )}
            </ActionForm>
          </DialogContent>
        </Dialog>
      )}
      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent
          finalFocus={!row && selected === "send" ? mainButton : menuTrigger}
        >
          <AlertDialogHeader>
            <AlertDialogTitle>{confirmation[selected].label}</AlertDialogTitle>
            <AlertDialogDescription>
              {confirmation[selected].description}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Abbrechen</AlertDialogCancel>
            <AlertDialogAction
              type="button"
              variant={
                selected === "delete" || selected === "withdraw"
                  ? "destructive"
                  : "default"
              }
              onClick={() => {
                setConfirmOpen(false)
                startTransition(() => submit(selected))
              }}
            >
              {confirmation[selected].label}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      {!row && state.error && (
        <p role="alert" className="max-w-xs text-sm text-destructive">
          {state.error}
        </p>
      )}
    </div>
  )
}
