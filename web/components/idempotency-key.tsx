"use client"

import * as React from "react"

/** Wird erst im geöffneten Dialog gerendert: jedes Öffnen erhält einen neuen Schlüssel. */
export function IdempotencyKey() {
  const [key] = React.useState(() => crypto.randomUUID())
  return <input type="hidden" name="idempotencyKey" value={key} />
}
