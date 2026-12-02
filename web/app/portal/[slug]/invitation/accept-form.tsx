"use client"

import * as React from "react"

import { Button } from "@/components/ui/button"

function subscribe(onChange: () => void) {
  window.addEventListener("hashchange", onChange)
  return () => window.removeEventListener("hashchange", onChange)
}

export function useInvitationToken() {
  return React.useSyncExternalStore(
    subscribe,
    () => window.location.hash.slice(1),
    () => ""
  )
}

export function AcceptForm({
  organizationRequired,
}: {
  organizationRequired: boolean
}) {
  const token = useInvitationToken()
  return (
    <form action="/auth/login" method="post" className="flex flex-col gap-3">
      <input type="hidden" name="token" value={token} />
      {token ? (
        <>
          {organizationRequired ? (
            <p className="text-sm">
              Nimm zuerst die Einladung zur Organisation in opngw an.
            </p>
          ) : (
            <Button type="submit" name="mode" value="register">
              Konto erstellen
            </Button>
          )}
          <Button
            type="submit"
            name="mode"
            value="login"
            variant={organizationRequired ? "default" : "outline"}
          >
            Anmelden
          </Button>
        </>
      ) : (
        <p className="text-sm">
          Öffne den vollständigen Link aus deiner Einladung.
        </p>
      )}
    </form>
  )
}
