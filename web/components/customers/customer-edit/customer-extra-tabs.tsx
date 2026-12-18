"use client"

import { PlusIcon, Trash2Icon } from "lucide-react"
import type * as React from "react"

import { Button } from "@/components/ui/button"
import { FieldScope } from "@/components/ui/field-scope"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { TabsContent } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import type { CRMCustomField } from "@/lib/api"

/** Tab 5: Eigene Felder als frei benennbare Schlüssel-Wert-Paare. */
export function CustomerCustomFieldsTab({
  customFields,
  setCustomFields,
}: {
  customFields: CRMCustomField[]
  setCustomFields: React.Dispatch<React.SetStateAction<CRMCustomField[]>>
}) {
  return (
    <TabsContent value="fields" className="space-y-3">
      {customFields.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Noch keine eigenen Felder angelegt (z. B. Branche, Vertrags-ID,
          Ansprechpartner-Code).
        </p>
      ) : (
        customFields.map((field, idx) => (
          <div key={idx} className="grid grid-cols-[1fr_1fr_auto] gap-2.5">
            <Input
              value={field.key}
              onChange={(e) =>
                setCustomFields((prev) =>
                  prev.map((f, i) =>
                    i === idx ? { ...f, key: e.target.value } : f
                  )
                )
              }
              placeholder="Feldname (z. B. Branche)"
            />
            <Input
              value={field.value}
              onChange={(e) =>
                setCustomFields((prev) =>
                  prev.map((f, i) =>
                    i === idx ? { ...f, value: e.target.value } : f
                  )
                )
              }
              placeholder="Wert"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={() =>
                setCustomFields((prev) => prev.filter((_, i) => i !== idx))
              }
            >
              <Trash2Icon className="size-4 text-muted-foreground" />
            </Button>
          </div>
        ))
      )}
      <Button
        type="button"
        variant="outline"
        onClick={() =>
          setCustomFields((prev) => [...prev, { key: "", value: "" }])
        }
      >
        <PlusIcon className="size-4" />
        Eigenes Feld hinzufügen
      </Button>
    </TabsContent>
  )
}

/** Tab 6: Weiteres – Tags und interne Beschreibung. */
export function CustomerMoreTab({
  tagsText,
  onTagsTextChange,
  description,
  onDescriptionChange,
}: {
  tagsText: string
  onTagsTextChange: (value: string) => void
  description: string
  onDescriptionChange: (value: string) => void
}) {
  return (
    <TabsContent value="weiteres" className="space-y-4">
      <FieldScope className="space-y-1.5">
        <Label>Tags (kommagetrennt)</Label>
        <Input
          value={tagsText}
          onChange={(e) => onTagsTextChange(e.target.value)}
          placeholder="z. B. VIP, Wartung, Stammkunde"
        />
      </FieldScope>
      <FieldScope className="space-y-1.5">
        <Label>Beschreibung</Label>
        <Textarea
          rows={4}
          value={description}
          onChange={(e) => onDescriptionChange(e.target.value)}
          placeholder="Interne Informationen oder Besonderheiten zu diesem Kunden…"
        />
      </FieldScope>
    </TabsContent>
  )
}
