"use client"

import { CheckIcon, CopyIcon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupTextarea,
} from "@/components/ui/input-group"

/** Read-only value (token, key, certificate) with a copy button. */
export function SecretValue({
  value,
  label,
}: {
  value: string
  label?: string
}) {
  const [copied, setCopied] = React.useState(false)
  const timer = React.useRef<ReturnType<typeof setTimeout>>(undefined)
  const lines = value.split("\n").length
  return (
    <InputGroup className="w-full min-w-0">
      <InputGroupTextarea
        readOnly
        value={value}
        aria-label={label ?? "Wert"}
        rows={Math.min(Math.max(lines, 1), 12)}
        className="font-mono text-xs break-all"
        onFocus={(event) => event.currentTarget.select()}
      />
      <InputGroupAddon align="block-end" className="justify-end">
        <InputGroupButton
          size="sm"
          variant="secondary"
          onClick={() => {
            void navigator.clipboard.writeText(value).then(() => {
              setCopied(true)
              toast.success("Kopiert.")
              clearTimeout(timer.current)
              timer.current = setTimeout(() => setCopied(false), 2000)
            })
          }}
        >
          {copied ? <CheckIcon /> : <CopyIcon />}
          Kopieren
        </InputGroupButton>
      </InputGroupAddon>
    </InputGroup>
  )
}
