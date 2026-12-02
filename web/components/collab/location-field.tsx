"use client"

import { LocateFixedIcon } from "lucide-react"
import { useCallback, useEffect, useState } from "react"

import { placeName } from "./docuseal-actions"
import { TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

type Status = "idle" | "locating" | "found" | "failed"

/** Ortsfeld beim Signieren: schlägt den Ortsnamen per GPS vor, bleibt aber frei änderbar. */
export function LocationField({
  name,
  label,
  portal,
  required,
}: {
  name: string
  label: string
  portal: boolean
  required?: boolean
}) {
  const [value, setValue] = useState("")
  // Der Dialog rendert nur im Browser; ohne GPS bleibt es beim Eintippen.
  const [status, setStatus] = useState<Status>(() =>
    typeof navigator !== "undefined" && "geolocation" in navigator
      ? "locating"
      : "idle"
  )

  const request = useCallback(() => {
    navigator.geolocation.getCurrentPosition(
      async ({ coords }) => {
        const place = await placeName(portal, coords.latitude, coords.longitude)
        if (!place) return setStatus("failed")
        setValue((current) => current || place)
        setStatus("found")
      },
      () => setStatus("failed"),
      { enableHighAccuracy: false, timeout: 10_000, maximumAge: 300_000 }
    )
  }, [portal])

  function locate() {
    if (!("geolocation" in navigator)) return setStatus("failed")
    setStatus("locating")
    request()
  }

  // Beim Öffnen einmal versuchen; ohne Freigabe tippt man den Ort selbst.
  useEffect(() => {
    if ("geolocation" in navigator) request()
  }, [request])

  return (
    <div className="flex flex-col gap-1.5">
      <TextField
        name={name}
        label={label}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        placeholder="z. B. Gunzenhausen"
        maxLength={100}
        required={required}
      />
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>
          {status === "locating"
            ? "Standort wird ermittelt …"
            : status === "found"
              ? "Ort über den Standort ermittelt."
              : status === "failed"
                ? "Standort nicht verfügbar. Bitte Ort eintragen."
                : "Nur der Ortsname wird gespeichert."}
        </span>
        <Button
          type="button"
          variant="ghost"
          size="xs"
          onClick={locate}
          disabled={status === "locating"}
        >
          {status === "locating" ? <Spinner /> : <LocateFixedIcon />}
          Standort verwenden
        </Button>
      </div>
    </div>
  )
}
