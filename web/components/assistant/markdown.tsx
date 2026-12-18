import Link from "next/link"
import Markdown from "react-markdown"
import { NewTabHint } from "@/components/new-tab-hint"

/** Antworten des Assistenten: Absätze, Listen, Hervorhebungen, Code und interne Links. */
export function AssistantMarkdown({ text }: { text: string }) {
  return (
    <div className="space-y-2 text-sm leading-relaxed wrap-anywhere [&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-[12px] [&_h1]:text-sm [&_h1]:font-semibold [&_h2]:text-sm [&_h2]:font-semibold [&_h3]:text-sm [&_h3]:font-semibold [&_li]:pl-0.5 [&_ol]:list-decimal [&_ol]:space-y-1 [&_ol]:pl-5 [&_pre]:overflow-x-auto [&_pre]:rounded-lg [&_pre]:bg-muted [&_pre]:p-3 [&_strong]:font-semibold [&_ul]:list-disc [&_ul]:space-y-1 [&_ul]:pl-5 [&_ul]:marker:text-muted-foreground">
      <Markdown
        skipHtml
        disallowedElements={["img"]}
        components={{
          a: ({ href, children }) =>
            href?.startsWith("/") ? (
              <Link
                href={href}
                className="font-medium underline underline-offset-4"
              >
                {children}
              </Link>
            ) : href ? (
              <a
                href={href}
                target="_blank"
                rel="noreferrer"
                className="font-medium underline underline-offset-4"
              >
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
