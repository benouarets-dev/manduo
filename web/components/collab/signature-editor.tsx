"use client"

import * as React from "react"
import { toast } from "sonner"

import { saveSignatureFields } from "./actions"
import type { SignatureField } from "@/lib/api"

type Editor = {
  documentId: string
  fields: SignatureField[]
  setFields: React.Dispatch<React.SetStateAction<SignatureField[]>>
  dirty: boolean
  setDirty: (dirty: boolean) => void
}

const EditorContext = React.createContext<Editor | null>(null)

export function useEditor() {
  const editor = React.useContext(EditorContext)
  if (!editor) throw new Error("SignatureEditorProvider fehlt")
  return editor
}

/** Hält die Felder, damit Builder und Speichern-Knopf im Seitenkopf denselben Stand teilen. */
export function SignatureEditorProvider({
  documentId,
  initialFields,
  children,
}: {
  documentId: string
  initialFields: SignatureField[]
  children: React.ReactNode
}) {
  const [fields, setFields] = React.useState(initialFields)
  const [dirty, setDirty] = React.useState(false)
  return (
    <EditorContext.Provider
      value={{ documentId, fields, setFields, dirty, setDirty }}
    >
      {children}
    </EditorContext.Provider>
  )
}

/** Speichern der Felder für Knöpfe außerhalb des Builders (Seitenkopf, Senden-Dialog). */
export function useSignatureFields() {
  const { documentId, fields, dirty, setDirty } = useEditor()
  const [saving, setSaving] = React.useState(false)

  async function save() {
    setSaving(true)
    const res = await saveSignatureFields(documentId, fields)
    setSaving(false)
    if (res.error) {
      toast.error(res.error)
      return false
    }
    setDirty(false)
    toast.success("Felder gespeichert.")
    return true
  }

  return { fields, dirty, saving, save }
}
