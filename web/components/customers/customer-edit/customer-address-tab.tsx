"use client"

import { PlusIcon, Trash2Icon } from "lucide-react"
import type * as React from "react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { TabsContent } from "@/components/ui/tabs"
import type { CRMAddress } from "@/lib/api"

import { ADDRESS_KINDS } from "./customer-edit-options"

/** Tab 1: Adressen mit Art der Anschrift (Rechnung, Lieferung, …). */
export function CustomerAddressTab({
  addresses,
  setAddresses,
}: {
  addresses: CRMAddress[]
  setAddresses: React.Dispatch<React.SetStateAction<CRMAddress[]>>
}) {
  return (
    <TabsContent value="adresse" className="space-y-3">
      {addresses.map((addr, idx) => (
        <div
          key={idx}
          className="space-y-2.5 rounded-xl border bg-muted/20 p-3.5"
        >
          <div className="flex items-center gap-2">
            <Input
              value={addr.street}
              onChange={(e) =>
                setAddresses((prev) =>
                  prev.map((a, i) =>
                    i === idx ? { ...a, street: e.target.value } : a
                  )
                )
              }
              placeholder="Straße & Hausnummer"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              disabled={addresses.length <= 1}
              aria-label="Adresse entfernen"
              onClick={() =>
                setAddresses((prev) => prev.filter((_, i) => i !== idx))
              }
            >
              <Trash2Icon className="size-4 text-muted-foreground" />
            </Button>
          </div>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-[120px_1fr_90px_190px]">
            <Input
              value={addr.postalCode}
              onChange={(e) =>
                setAddresses((prev) =>
                  prev.map((a, i) =>
                    i === idx ? { ...a, postalCode: e.target.value } : a
                  )
                )
              }
              placeholder="PLZ"
            />
            <Input
              value={addr.city}
              onChange={(e) =>
                setAddresses((prev) =>
                  prev.map((a, i) =>
                    i === idx ? { ...a, city: e.target.value } : a
                  )
                )
              }
              placeholder="Stadt"
            />
            <Input
              maxLength={2}
              value={addr.country}
              onChange={(e) =>
                setAddresses((prev) =>
                  prev.map((a, i) =>
                    i === idx
                      ? { ...a, country: e.target.value.toUpperCase() }
                      : a
                  )
                )
              }
              placeholder="DE"
            />
            <Select
              value={addr.kind}
              onValueChange={(v) => {
                if (!v) return
                setAddresses((prev) =>
                  prev.map((a, i) =>
                    i === idx ? { ...a, kind: v as CRMAddress["kind"] } : a
                  )
                )
              }}
            >
              <SelectTrigger aria-label="Art der Anschrift" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {ADDRESS_KINDS.map((k) => (
                  <SelectItem key={k.value} value={k.value}>
                    {k.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
      ))}

      <Button
        type="button"
        variant="outline"
        onClick={() =>
          setAddresses((prev) => [
            ...prev,
            {
              kind: "shipping",
              street: "",
              postalCode: "",
              city: "",
              country: "DE",
            },
          ])
        }
      >
        <PlusIcon className="size-4" />
        Adresse hinzufügen
      </Button>
    </TabsContent>
  )
}
