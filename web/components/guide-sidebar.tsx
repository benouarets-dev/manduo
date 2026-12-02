"use client"

import { Code2Icon, PanelRightIcon, XIcon } from "lucide-react"
import { useId, useRef, useState } from "react"

import { Button } from "@/components/ui/button"
import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockTitle,
} from "@/components/ui/code-block"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"

export function GuideSidebar({
  title,
  description,
  code,
  defaultOpen = false,
}: {
  title: string
  description: string
  code: string
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  const trigger = useRef<HTMLButtonElement>(null)
  const titleId = useId()
  const label = open ? "Anleitung ausblenden" : "Anleitung anzeigen"

  function close() {
    setOpen(false)
    trigger.current?.focus()
  }

  return (
    <Collapsible className="contents" open={open} onOpenChange={setOpen}>
      <CollapsibleTrigger
        ref={trigger}
        aria-label={label}
        title={label}
        render={
          <Button
            type="button"
            variant={open ? "secondary" : "outline"}
            size="icon"
          />
        }
      >
        <PanelRightIcon aria-hidden />
      </CollapsibleTrigger>
      <CollapsibleContent
        data-slot="guide-sidebar"
        render={<aside aria-labelledby={titleId} />}
        className="no-print fixed inset-y-0 top-12 right-0 z-30 w-full max-w-96 overflow-y-auto overscroll-contain bg-background shadow-lg transition-transform duration-200 data-ending-style:translate-x-full data-starting-style:translate-x-full motion-reduce:transition-none sm:border-l xl:shadow-none"
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.stopPropagation()
            close()
          }
        }}
      >
        <div className="sticky top-0 z-10 flex items-center justify-between gap-3 border-b bg-background px-4 py-3">
          <h2 id={titleId} className="text-sm font-semibold">
            {title}
          </h2>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Anleitung schließen"
            onClick={close}
          >
            <XIcon aria-hidden />
          </Button>
        </div>
        <div className="space-y-4 p-4">
          <p className="text-sm text-muted-foreground">{description}</p>
          <CodeBlock size="sm">
            <CodeBlockHeader>
              <CodeBlockTitle>
                <Code2Icon aria-hidden /> TypeScript
              </CodeBlockTitle>
              <CodeBlockActions>
                <CodeBlockCopyButton value={code} aria-label="Code kopieren" />
              </CodeBlockActions>
            </CodeBlockHeader>
            <CodeBlockContent wrap>{code}</CodeBlockContent>
          </CodeBlock>
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}
