"use client"

import {
  ArrowDownLeftIcon,
  ArrowLeftRightIcon,
  ArrowUpRightIcon,
  PencilIcon,
  PlusIcon,
  WarehouseIcon,
} from "lucide-react"
import * as React from "react"

import {
  createWarehouse,
  recordInventoryMovement,
  updateWarehouse,
} from "./article-actions"
import { ActionForm } from "@/components/action-form"
import { CheckboxField, SelectField, TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import type { Article, Warehouse } from "@/lib/api"
import { formatQuantity } from "@/lib/money"

export function WarehouseDialog({
  warehouse,
  suggestedCode,
  open: controlledOpen,
  onOpenChange: controlledOnOpenChange,
  hideTrigger = false,
}: {
  warehouse?: Warehouse
  suggestedCode?: string
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(false)
  const open = controlledOpen ?? uncontrolledOpen
  const setOpen = controlledOnOpenChange ?? setUncontrolledOpen
  const isEdit = Boolean(warehouse)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      {!hideTrigger && (
        <DialogTrigger
          render={
            isEdit ? (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Lager bearbeiten"
              />
            ) : (
              <Button type="button" size="sm" variant="outline" />
            )
          }
        >
          {isEdit ? (
            <PencilIcon />
          ) : (
            <>
              <PlusIcon />
              Lager anlegen
            </>
          )}
        </DialogTrigger>
      )}
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <WarehouseIcon className="size-4 text-muted-foreground" />
            {isEdit ? "Lager bearbeiten" : "Neuer Lager-Standort"}
          </DialogTitle>
          <DialogDescription>
            {isEdit
              ? "Name, Kürzel oder Standort dieses Lagers aktualisieren."
              : "Lege ein Lager, Regal, Büro oder Servicefahrzeug als Standort an."}
          </DialogDescription>
        </DialogHeader>
        <ActionForm
          key={
            warehouse ? warehouse.id : `new-warehouse-${suggestedCode ?? ""}`
          }
          action={
            warehouse
              ? updateWarehouse.bind(null, warehouse.id)
              : createWarehouse
          }
          submit={isEdit ? "Speichern" : "Lager anlegen"}
          onSuccess={() => setOpen(false)}
        >
          <TextField
            name="name"
            label="Lagername"
            placeholder="z. B. Hauptlager, Büro Berlin, Servicefahrzeug 1"
            defaultValue={warehouse?.name}
            maxLength={120}
            required
          />
          <div className="grid grid-cols-2 gap-3">
            <TextField
              name="code"
              label="Kürzel (optional)"
              placeholder="z. B. LG-01"
              defaultValue={warehouse ? warehouse.code : (suggestedCode ?? "")}
              maxLength={40}
            />
            <TextField
              name="location"
              label="Standort / Adresse (optional)"
              placeholder="z. B. Halle A, Regal 2"
              defaultValue={warehouse?.location}
              maxLength={240}
            />
          </div>
          <TextField
            name="description"
            label="Beschreibung (optional)"
            placeholder="Wofür wird dieser Standort genutzt?"
            defaultValue={warehouse?.description}
            maxLength={500}
          />
          <CheckboxField
            name="isDefault"
            label="Als Standard-Lager verwenden"
            defaultChecked={warehouse?.isDefault ?? false}
          />
        </ActionForm>
      </DialogContent>
    </Dialog>
  )
}

export type MovementKind = "in" | "out" | "transfer" | "adjustment"

const KIND_META: Record<
  MovementKind,
  { label: string; title: string; submit: string; hint: string }
> = {
  in: {
    label: "Wareneingang",
    title: "Wareneingang buchen",
    submit: "Wareneingang buchen",
    hint: "Erhöht den Bestand im gewählten Lager (z. B. nach einer Lieferung).",
  },
  out: {
    label: "Warenausgang",
    title: "Warenausgang buchen",
    submit: "Warenausgang buchen",
    hint: "Reduziert den Bestand im gewählten Lager (z. B. Versand, Verkauf oder Verbrauch im Projekt).",
  },
  transfer: {
    label: "Umlagerung",
    title: "Bestand umlagern",
    submit: "Umlagerung buchen",
    hint: "Verschiebt Bestand von einem Lager-Standort direkt in einen anderen.",
  },
  adjustment: {
    label: "Bestandskorrektur",
    title: "Bestandskorrektur (Inventur)",
    submit: "Korrektur buchen",
    hint: "Korrigiert den Bestand nach oben (+) oder unten (-), z. B. nach einer Zählung.",
  },
}

export function InventoryMovementDialog({
  articles,
  warehouses,
  initialKind = "in",
  initialArticleId,
  initialWarehouseId,
  triggerLabel,
  triggerVariant = "outline",
  compactIcon = false,
  open: controlledOpen,
  onOpenChange: controlledOnOpenChange,
  hideTrigger = false,
}: {
  articles: Article[]
  warehouses: Warehouse[]
  initialKind?: MovementKind
  initialArticleId?: string
  initialWarehouseId?: string
  triggerLabel?: string
  triggerVariant?: "default" | "outline" | "ghost"
  compactIcon?: boolean
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(false)
  const open = controlledOpen ?? uncontrolledOpen
  const setOpen = controlledOnOpenChange ?? setUncontrolledOpen

  const activeArticles = articles.filter((a) => !a.archivedAt)
  const activeWarehouses = warehouses.filter((w) => !w.archivedAt)
  const defaultWarehouse =
    activeWarehouses.find((w) => w.id === initialWarehouseId) ??
    activeWarehouses.find((w) => w.isDefault) ??
    activeWarehouses[0]

  const [kind, setKind] = React.useState<MovementKind>(initialKind)
  const [articleId, setArticleId] = React.useState(
    initialArticleId ?? activeArticles[0]?.id ?? ""
  )
  const [warehouseId, setWarehouseId] = React.useState(
    defaultWarehouse?.id ?? ""
  )
  const [targetWarehouseId, setTargetWarehouseId] = React.useState(
    activeWarehouses.find((w) => w.id !== (defaultWarehouse?.id ?? ""))?.id ??
      ""
  )

  const selectedArticle = activeArticles.find((a) => a.id === articleId)
  const meta = KIND_META[kind]

  const Icon =
    initialKind === "in"
      ? ArrowDownLeftIcon
      : initialKind === "out"
        ? ArrowUpRightIcon
        : ArrowLeftRightIcon

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      {!hideTrigger && (
        <DialogTrigger
          render={
            compactIcon ? (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={triggerLabel ?? meta.title}
                title={triggerLabel ?? meta.title}
                disabled={
                  activeWarehouses.length === 0 || activeArticles.length === 0
                }
              />
            ) : (
              <Button
                type="button"
                size="sm"
                variant={triggerVariant}
                disabled={
                  activeWarehouses.length === 0 || activeArticles.length === 0
                }
              />
            )
          }
        >
          <Icon className="size-4" />
          {!compactIcon && (triggerLabel ?? meta.label)}
        </DialogTrigger>
      )}
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{meta.title}</DialogTitle>
          <DialogDescription>{meta.hint}</DialogDescription>
        </DialogHeader>
        {activeWarehouses.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Bitte lege zuerst mindestens einen Lager-Standort unter „Inventar →
            Lager“ an.
          </p>
        ) : activeArticles.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Bitte lege zuerst mindestens einen aktiven Artikel an.
          </p>
        ) : (
          <ActionForm
            action={recordInventoryMovement}
            submit={meta.submit}
            onSuccess={() => setOpen(false)}
          >
            <SelectField
              name="kind"
              label="Vorgang"
              value={kind}
              onValueChange={(value) => setKind(value as MovementKind)}
              required
            >
              <option value="in">Wareneingang (+)</option>
              <option value="out">Warenausgang (−)</option>
              {activeWarehouses.length >= 2 && (
                <option value="transfer">Umlagerung (Lager → Lager)</option>
              )}
              <option value="adjustment">Bestandskorrektur (+/−)</option>
            </SelectField>

            <SelectField
              name="articleId"
              label="Artikel"
              value={articleId}
              onValueChange={(value) => setArticleId(value)}
              required
            >
              {activeArticles.map((art) => (
                <option key={art.id} value={art.id}>
                  {art.number} · {art.name} (Gesamt:{" "}
                  {formatQuantity(art.totalStockMilli)} {art.unit || "Stk"})
                </option>
              ))}
            </SelectField>

            <div
              className={
                kind === "transfer" ? "grid grid-cols-2 gap-3" : undefined
              }
            >
              <SelectField
                name="warehouseId"
                label={kind === "transfer" ? "Von Lager" : "Lager-Standort"}
                value={warehouseId}
                onValueChange={(value) => setWarehouseId(value)}
                required
              >
                {activeWarehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                    {w.code ? ` (${w.code})` : ""}
                  </option>
                ))}
              </SelectField>

              {kind === "transfer" && (
                <SelectField
                  name="targetWarehouseId"
                  label="In Ziellager"
                  value={targetWarehouseId}
                  onValueChange={(value) => setTargetWarehouseId(value)}
                  required
                >
                  {activeWarehouses.map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.name}
                      {w.code ? ` (${w.code})` : ""}
                    </option>
                  ))}
                </SelectField>
              )}
            </div>

            <div className="grid grid-cols-2 gap-3">
              <TextField
                name="quantity"
                label={`Menge${selectedArticle?.unit ? ` (${selectedArticle.unit})` : ""}`}
                placeholder={
                  kind === "adjustment" ? "z. B. 5 oder -2" : "z. B. 10"
                }
                inputMode="decimal"
                required
              />
              <TextField
                name="reference"
                label="Beleg / Referenz (optional)"
                placeholder="z. B. LS-2026-01, PR-004"
                maxLength={120}
              />
            </div>

            <TextField
              name="note"
              label="Notiz (optional)"
              placeholder="z. B. Lieferung von Großhändler oder Einbau beim Kunden"
              maxLength={500}
            />
          </ActionForm>
        )}
      </DialogContent>
    </Dialog>
  )
}
