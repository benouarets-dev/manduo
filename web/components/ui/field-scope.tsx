"use client"

import * as React from "react"

const FieldIdContext = React.createContext<string | undefined>(undefined)

/**
 * Verbindet eine Beschriftung mit genau einem Eingabefeld, ohne IDs von Hand zu vergeben:
 * `Label` bekommt `htmlFor`, das Feld (Input, Textarea, Select, Switch, Checkbox) die passende `id`.
 * Nur um ein einziges Feld legen; ausdrücklich gesetzte `id`/`htmlFor` haben Vorrang.
 */
function FieldScope(props: React.ComponentProps<"div">) {
  const id = React.useId()
  return (
    <FieldIdContext.Provider value={id}>
      <div {...props} />
    </FieldIdContext.Provider>
  )
}

/** ID aus dem umgebenden `FieldScope`, falls keine eigene gesetzt ist. */
function useFieldId(own?: string) {
  const scoped = React.useContext(FieldIdContext)
  return own ?? scoped
}

export { FieldScope, useFieldId }
