import "server-only"
import Markdown from "react-markdown"
import { NewTabHint } from "@/components/new-tab-hint"

export function LegalMarkdown({ text }: { text: string }) {
  return (
    <div className="mt-3 space-y-2 wrap-anywhere text-muted-foreground [&_a]:underline [&_a]:underline-offset-2 [&_h1]:font-semibold [&_h2]:font-semibold [&_h3]:font-semibold [&_h4]:font-semibold [&_h5]:font-semibold [&_h6]:font-semibold [&_ol]:list-decimal [&_ol]:pl-5 [&_p]:whitespace-pre-line [&_pre]:overflow-x-auto [&_ul]:list-disc [&_ul]:pl-5">
      <Markdown
        skipHtml
        disallowedElements={["img"]}
        components={{
          a: ({ href, children }) =>
            href ? (
              <a href={href} target="_blank" rel="noreferrer">
                {children}
                <NewTabHint />
              </a>
            ) : (
              children
            ),
        }}
      >
        {text}
      </Markdown>
    </div>
  )
}
